package window

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/testdata/runtimemeasure"
	"github.com/metalgrid/weld/ui"
)

func TestTimingMeasure(t *testing.T) {
	t.Setenv("WELD_RUNTIME_MEASURE_TARGET", "timing")
	runtimemeasure.Supervise(t)
}

const (
	timingActive = 1200 * time.Millisecond
	timingIdle   = time.Second
)

type timedTile struct {
	id           ui.ID
	cadence      time.Duration
	activeTicks  int
	next, tailAt time.Time
	ticks        int
	size         ui.Size
}

func (t *timedTile) ID() ui.ID                                   { return t.id }
func (t *timedTile) HandleEvent(*ui.EventContext, ui.Event) bool { return false }

func (t *timedTile) Layout(_ *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	t.size = (ui.Size{Width: 96, Height: 96}).Constrain(constraints)
	return t.size, nil
}

func (t *timedTile) Paint(p *ui.PaintContext) {
	p.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: t.size.Width, Height: t.size.Height}, Color: t.color()})
}

func (t *timedTile) color() ui.Color {
	level := uint8(90 + 150*(t.ticks%2))
	if t.id == "amber" {
		return ui.Color{R: level, G: level / 2, A: 255}
	}
	return ui.Color{B: level, G: level / 2, A: 255}
}

func (t *timedTile) schedule(w *window, at time.Time) error {
	if !w.schedule(string(t.id), at, func(now time.Time) error {
		if t.next != at || now.Before(at) {
			return fmt.Errorf("timing measurement: %s callback was early or no longer armed", t.id)
		}
		if at == t.tailAt {
			return fmt.Errorf("timing measurement: %s tail callback was not cancelled", t.id)
		}
		t.ticks++
		w.dirty = true
		// Use a fresh deadline instead of replaying missed ticks. The final
		// pulse arms the fixed tail deadline that this proof will cancel.
		if t.ticks < t.activeTicks {
			return t.schedule(w, now.Add(t.cadence))
		}
		return t.schedule(w, t.tailAt)
	}) {
		return fmt.Errorf("timing measurement: could not schedule %s", t.id)
	}
	t.next = at
	return nil
}

type timingCounters struct {
	polls, emptyPolls, wakes, native, untimed, timed, expired int
	draws, presents, skips, failures                          int
	drawWall, maxDrawWall                                     time.Duration
}

func (c timingCounters) report(phase string, elapsed time.Duration) {
	fmt.Printf("phase=%s elapsed=%s poll_calls=%d empty_polls=%d wake_events=%d external_events=%d untimed_wait_entries=%d timed_wait_entries=%d timed_wait_expirations=%d draw_calls=%d presents=%d skips=%d draw_errors=%d native_draw_wall=%s max_native_draw_wall=%s\n",
		phase, elapsed, c.polls, c.emptyPolls, c.wakes, c.native, c.untimed, c.timed, c.expired, c.draws, c.presents, c.skips, c.failures, c.drawWall, c.maxDrawWall)
}

// The SDL thread owns all observation data. The verifier only receives the
// first post-cancel wait entry and sends a close after the idle interval.
type timingMeasure struct {
	*sdl3.Platform
	tiles                    [2]timedTile
	lastColors               [2]ui.Color
	changes, solo            [2]int
	start, cancelled         time.Time
	cancelledDeadlines       [2]time.Time
	atCancel, atIdle, counts timingCounters
	idleStart, idleEnd       time.Time
	idleWake                 bool
	idleReady                chan time.Time
	loopDone                 chan struct{}
}

func measureTimingWindow(mode string, _ runtimemeasure.ChildOptions) (err error) {
	native, err := runtimemeasure.Open("timing", mode, 480, 240)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, native.Close()) }()

	m := &timingMeasure{
		Platform: native,
		// Both pulse trains nominally finish within 700ms, leaving room
		// for initial presentation and ordinary frame delays before cutoff.
		tiles: [2]timedTile{
			{id: "amber", cadence: 79 * time.Millisecond, activeTicks: 8},
			{id: "blue", cadence: 137 * time.Millisecond, activeTicks: 5},
		},
		idleReady: make(chan time.Time, 1), loopDone: make(chan struct{}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var result chan timingVerification
	err = runWindow(m, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
		if err := m.arm(h.core.Load()); err != nil {
			return nil, err
		}
		result = make(chan timingVerification, 1)
		go func(out chan<- timingVerification) { out <- m.observe(ctx, h) }(result)
		return ui.NewRow("timed-tiles", &m.tiles[0], &m.tiles[1]), nil
	})
	close(m.loopDone)
	cancel()
	if result != nil {
		v := <-result
		err = errors.Join(err, v.err, m.finish(v.checkedAt))
	}
	return err
}

func (m *timingMeasure) arm(w *window) error {
	m.start = time.Now()
	cancelAt := m.start.Add(timingActive)
	for i := range m.tiles {
		tile := &m.tiles[i]
		// Leave 400/600ms to enter the blocking wait. Anchor these to the
		// original cutoff, not actual cancellation, so a stall cannot move
		// the deadlines out of the way.
		tile.tailAt = cancelAt.Add(time.Duration(i+2) * 200 * time.Millisecond)
		if err := tile.schedule(w, m.start.Add(tile.cadence)); err != nil {
			return err
		}
	}
	if !w.schedule("cancel-tiles", cancelAt, func(now time.Time) error {
		if now.Before(cancelAt) {
			return errors.New("timing measurement: cancellation callback ran early")
		}
		m.cancelled = now
		m.atCancel = m.counts
		for i := range m.tiles {
			tile := &m.tiles[i]
			if tile.next != tile.tailAt {
				return fmt.Errorf("timing measurement: %s tail deadline was not armed at cancellation (%d/%d active callbacks)", tile.id, tile.ticks, tile.activeTicks)
			}
			m.cancelledDeadlines[i] = tile.next
			w.deadlines.Cancel(string(tile.id))
			tile.next = time.Time{}
		}
		return nil
	}) {
		return errors.New("timing measurement: could not schedule cancellation")
	}
	return nil
}

func (m *timingMeasure) recordEvent(e sdl3.EventResult) {
	if e.Wake {
		m.counts.wakes++
	} else {
		// A consumed native event can map to a zero result.
		m.counts.native++
	}
}

func (m *timingMeasure) PollEventResult() (sdl3.EventResult, bool) {
	m.counts.polls++
	e, ok := m.Platform.PollEventResult()
	if ok {
		m.recordEvent(e)
	} else {
		m.counts.emptyPolls++
	}
	return e, ok
}

func (m *timingMeasure) WaitEvent() (sdl3.EventResult, error) {
	idle := !m.cancelled.IsZero() && m.idleStart.IsZero()
	if idle {
		m.atIdle = m.counts
		m.idleStart = time.Now()
		m.idleReady <- m.idleStart
	}
	m.counts.untimed++
	e, err := m.Platform.WaitEvent()
	if idle {
		m.idleEnd, m.idleWake = time.Now(), err == nil && e.Wake
	}
	if err == nil {
		m.recordEvent(e)
	}
	return e, err
}

func (m *timingMeasure) WaitEventTimeout(timeout time.Duration) (sdl3.EventResult, bool, error) {
	m.counts.timed++
	e, ok, err := m.Platform.WaitEventTimeout(timeout)
	if err == nil && ok {
		m.recordEvent(e)
	} else if err == nil {
		m.counts.expired++
	}
	return e, ok, err
}

func (m *timingMeasure) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	m.counts.draws++
	start := time.Now()
	result, err := m.Platform.DrawFrame(clear, commands, capture)
	elapsed := time.Since(start)
	m.counts.drawWall += elapsed
	m.counts.maxDrawWall = max(m.counts.maxDrawWall, elapsed)
	switch {
	case err != nil:
		m.counts.failures++
	case !result.Presented:
		m.counts.skips++
	default:
		if err := m.recordPresent(commands); err != nil {
			return result, err
		}
		m.counts.presents++
	}
	return result, err
}

func (m *timingMeasure) recordPresent(commands []ui.PaintCommand) error {
	if len(commands) != len(m.tiles) || commands[0].Rect.X+commands[0].Rect.Width > commands[1].Rect.X {
		return errors.New("timing measurement: presented frame did not contain two separate tiles")
	}
	var changed [2]bool
	for i, command := range commands {
		if command.Type != ui.PaintRect || command.Color != m.tiles[i].color() || command.Rect.Width <= 0 || command.Rect.Height <= 0 {
			return fmt.Errorf("timing measurement: presented frame did not contain current %s tile", m.tiles[i].id)
		}
		changed[i] = m.counts.presents > 0 && command.Color != m.lastColors[i]
		m.lastColors[i] = command.Color
	}
	for i, updated := range changed {
		if updated {
			m.changes[i]++
			if !changed[1-i] {
				m.solo[i]++
			}
		}
	}
	return nil
}

type timingVerification struct {
	checkedAt time.Time
	err       error
}

func (m *timingMeasure) observe(ctx context.Context, h *Handle) (v timingVerification) {
	select {
	case start := <-m.idleReady:
		v.err = waitMeasureDeadline(ctx, start.Add(timingIdle))
		if v.err == nil {
			v.checkedAt = time.Now()
		}
	case <-ctx.Done():
		v.err = fmt.Errorf("timing measurement: waiting for post-cancel blocking wait: %w", ctx.Err())
	}
	v.err = errors.Join(v.err, h.Close())

	// The child supervisor is the hard process limit if native quit cannot
	// reach the UI thread either.
	watchdog := time.NewTimer(2 * time.Second)
	defer watchdog.Stop()
	select {
	case <-m.loopDone:
	case <-watchdog.C:
		v.err = errors.Join(v.err, errors.New("timing measurement: teardown watchdog expired"), runtimemeasure.Quit())
	}
	return v
}

func (m *timingMeasure) finish(checkedAt time.Time) error {
	if m.idleStart.IsZero() {
		m.counts.report("timed-before-idle", time.Since(m.start))
		return errors.New("timing measurement: did not enter post-cancel blocking wait")
	}
	m.atIdle.report("timed", m.idleStart.Sub(m.start))
	for i, tile := range m.tiles {
		fmt.Printf("phase=timed element=%s cadence=%s callbacks=%d presented_changes=%d independent_presented_changes=%d cancelled_deadline_after_idle_start=%s\n",
			tile.id, tile.cadence, tile.ticks, m.changes[i], m.solo[i], m.cancelledDeadlines[i].Sub(m.idleStart))
	}
	if err := errors.Join(m.validateActive(), m.validateIdle(checkedAt)); err != nil {
		return err
	}
	// This wait entered at the idle boundary; its return and close wake
	// belong to teardown, not to the verified interval.
	timingCounters{untimed: 1}.report("post-cancel-idle", checkedAt.Sub(m.idleStart))
	fmt.Printf("phase=post-cancel-idle idle_status=clean-blocking-idle blocking_wait_wall=%s window_idle_through_last_cancelled_deadline=true\n", m.idleEnd.Sub(m.idleStart))
	fmt.Println("phase=teardown wake_events=1")
	return nil
}

func (m *timingMeasure) validateActive() error {
	if m.atIdle.expired == 0 || m.atIdle.wakes != 0 {
		return errors.New("timing measurement: active tiles did not use expiring timed waits without mailbox wakes")
	}
	for i, tile := range m.tiles {
		if tile.ticks < 3 || m.changes[i] < 3 || m.solo[i] == 0 {
			return fmt.Errorf("timing measurement: %s did not independently animate and present", tile.id)
		}
	}
	// Allow the initial drain plus turns attributable to waits, event
	// batches, draws, or due callbacks (including the cancellation). An
	// empty drain in a turn with no such progress must not repeat unchecked.
	c := m.atIdle
	dueCallbacks := 1 + m.tiles[0].ticks + m.tiles[1].ticks
	maxEmpty := 1 + c.timed + c.untimed + c.native + c.wakes + c.draws + dueCallbacks
	if c.emptyPolls > maxEmpty {
		return fmt.Errorf("timing measurement: active busy polling: %d empty polls exceed %d legitimate turns", c.emptyPolls, maxEmpty)
	}
	return nil
}

func (m *timingMeasure) validateIdle(checkedAt time.Time) error {
	// The only allowed return from the same native blocking wait is the
	// verifier's close wake, issued after the full idle interval.
	if checkedAt.IsZero() || checkedAt.Sub(m.idleStart) < timingIdle ||
		m.idleEnd.Before(checkedAt) || !m.idleWake || m.atIdle.timed != m.atCancel.timed ||
		m.counts.untimed != m.atIdle.untimed+1 || m.counts.timed != m.atIdle.timed || m.counts.polls != m.atIdle.polls ||
		m.counts.draws != m.atIdle.draws || m.counts.native != m.atIdle.native || m.counts.wakes != m.atIdle.wakes+1 {
		return fmt.Errorf("timing measurement: contaminated post-cancel idle (first blocking wait=%s, close_wake=%t, timed_waits=%d, draws=%d, polls=%d, wakes=%d)",
			m.idleEnd.Sub(m.idleStart), m.idleWake, m.counts.timed-m.atCancel.timed, m.counts.draws-m.atIdle.draws,
			m.counts.polls-m.atIdle.polls, m.counts.wakes-m.atIdle.wakes)
	}
	for i, deadline := range m.cancelledDeadlines {
		if !m.idleStart.Before(deadline) || !checkedAt.After(deadline) {
			return fmt.Errorf("timing measurement: post-cancel idle did not strictly cover %s deadline (deadline offset=%s, verified idle=%s)",
				m.tiles[i].id, deadline.Sub(m.idleStart), checkedAt.Sub(m.idleStart))
		}
	}
	return nil
}
