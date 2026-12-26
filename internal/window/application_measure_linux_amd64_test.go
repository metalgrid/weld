package window

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/testdata/runtimemeasure"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func TestMultiwindowMeasure(t *testing.T) {
	t.Setenv("WELD_RUNTIME_MEASURE_TARGET", "multiwindow")
	runtimemeasure.Supervise(t)
}

func TestMultiwindowSettledBaseline(t *testing.T) {
	before := measureSnapshot{waitStart: time.Now(), events: measureEventCounts{waits: 1}}
	before.windows[0] = measureWindowStats{live: true, handle: &Handle{}}
	for _, tc := range []struct {
		name   string
		change func(*measureSnapshot)
		stable bool
	}{
		{"continues the same wait", func(*measureSnapshot) {}, true},
		{"returns from the wait", func(s *measureSnapshot) { s.waitStart = time.Time{} }, false},
		{"starts a new wait", func(s *measureSnapshot) { s.events.waits++ }, false},
		{"replaces a live window", func(s *measureSnapshot) { s.windows[0].handle = &Handle{} }, false},
		{"closes a live window", func(s *measureSnapshot) { s.windows[0].live = false }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			after := before
			tc.change(&after)
			if got := before.sameWaitAndLiveSet(after); got != tc.stable {
				t.Fatalf("stable baseline = %t, want %t", got, tc.stable)
			}
		})
	}
}

const (
	measureQuiet = 500 * time.Millisecond
	measureIdle  = time.Second
	measureHz    = 60
	measureSlots = 5 * measureHz
	// One primary, the original sibling, two extra windows, two replacements.
	measureLifetimes = 6
)

type measureEventCounts struct {
	polls, waits, retryWaits                int
	wakes, native, ignored, redraws, closes int
}

type measureWindowStats struct {
	live                                           bool
	handle                                         *Handle
	nativeID                                       sdl.WindowID
	width, height                                  int32
	pixelWidth, pixelHeight                        int32
	calls, presents, skips, failures, nativeEvents int
	drivenPresents                                 int
	durations                                      []time.Duration
}

type measureSnapshot struct {
	at, waitStart time.Time
	events        measureEventCounts
	windows       [measureLifetimes]measureWindowStats
}

type multiwindowMeasure struct {
	sdlApplicationSource
	// The UI thread owns routing and performs all native operations except
	// enqueueing a close event. The producer only observes snapshots and posts work.
	targets map[*sdl3.Platform]*measuredApplicationPlatform
	app     *application
	backend sdl3.Backend
	next    int
	update  func() error

	mu    sync.Mutex
	stats measureSnapshot
}

type measuredApplicationPlatform struct {
	*sdl3.Platform
	measure       *multiwindowMeasure
	slot          int
	native        *sdl.Window
	updatePending bool // Only a serviced producer callback sets this.
}

// WithScopedLayoutText keeps the measured window on the native text path.
func (p *measuredApplicationPlatform) WithScopedLayoutText(layout func(ui.TextMeasurer, ui.TextShaper) error) error {
	return sdl3.WithLayoutText(p.Platform, layout)
}

func measureMultiwindow(mode string, _ runtimemeasure.ChildOptions) (err error) {
	if syscall.Gettid() != os.Getpid() {
		return errors.New("multiwindow measurement: child is not on the Linux startup thread")
	}
	var backend sdl3.Backend
	var implementation string
	switch mode {
	case "dummy":
		backend, implementation = sdl3.BackendRenderer, "software"
	case "wayland":
		backend, implementation = sdl3.BackendGPU, "vulkan"
	default:
		return fmt.Errorf("multiwindow measurement: invalid mode %q", mode)
	}
	if os.Getenv("SDL_VIDEODRIVER") != mode || os.Getenv("SDL_VIDEO_DRIVER") != mode ||
		(mode == "dummy" && os.Getenv("SDL_RENDER_DRIVER") != "software") {
		return errors.New("multiwindow measurement: unexpected SDL launch environment")
	}
	session, err := sdl3.OpenSession()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, session.Close()) }()
	if sdl.GetCurrentVideoDriver() != mode || !sdl.IsMainThread() {
		return fmt.Errorf("multiwindow measurement: expected %s on the SDL main thread, got %s", mode, sdl.GetCurrentVideoDriver())
	}
	major, minor, patch := sdl.GetVersion()
	tmaj, tmin, tpatch := ttf.Version()
	fmt.Printf("target=multiwindow video=%s backend=%s implementation=%s requested_window=480x240 SDL=%d.%d.%d SDL_ttf=%d.%d.%d Go=%s GOMAXPROCS=%d\n",
		mode, backend, implementation, major, minor, patch, tmaj, tmin, tpatch, runtime.Version(), runtime.GOMAXPROCS(0))

	m := &multiwindowMeasure{sdlApplicationSource: sdlApplicationSource{session}, backend: backend,
		targets: make(map[*sdl3.Platform]*measuredApplicationPlatform)}
	dispatcher := newApplicationDispatcher(m, m.open, session.Wake, sdl.IsMainThread)
	m.app = dispatcher.app
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	result := make(chan error, 1)
	started := false
	before := m.snapshot()
	err = dispatcher.run(func() error {
		head, err := m.openWindow(true)
		if err != nil {
			return err
		}
		started = true
		go func() {
			result <- errors.Join(m.drive(ctx, head, before), m.app.Quit())
		}()
		return nil
	})
	cancel()
	if started {
		err = errors.Join(err, <-result)
	}
	return err
}

func (m *multiwindowMeasure) open(options applicationWindowOptions) (applicationPlatform, error) {
	if m.next >= measureLifetimes {
		return nil, errors.New("multiwindow measurement: unexpected extra window lifetime")
	}
	p, err := m.session.NewPlatform(options.title, options.width, options.height, options.backend)
	if err != nil {
		return nil, err
	}
	var native *sdl.Window
	for _, w := range sdl.GetWindows() {
		if sdl.GetWindowTitle(w) == options.title {
			native = w
			break
		}
	}
	if native == nil || p.Backend() != m.backend || p.FallbackReason() != nil {
		return nil, errors.Join(fmt.Errorf("multiwindow measurement: could not verify %s on %s", options.title, m.backend), p.Close())
	}
	if m.backend == sdl3.BackendRenderer {
		r := sdl.GetRenderer(native)
		if r == nil || sdl.GetRendererName(r) != "software" {
			return nil, errors.Join(errors.New("multiwindow measurement: expected SDL software renderer"), p.Close())
		}
	}
	wrapped := &measuredApplicationPlatform{Platform: p, measure: m, slot: m.next, native: native}
	m.next++
	m.targets[p] = wrapped
	m.mu.Lock()
	m.stats.windows[wrapped.slot] = measureWindowStats{live: true, nativeID: sdl.GetWindowID(native), durations: make([]time.Duration, 0, measureSlots)}
	m.mu.Unlock()
	return wrapped, nil
}

func (m *multiwindowMeasure) openWindow(primary bool) (*Handle, error) {
	return m.app.newWindow(applicationWindowOptions{title: fmt.Sprintf("Weld measurement %d", m.next+1), primary: primary,
		width: 480, height: 240, backend: m.backend, background: ui.Color{A: 255}}, func(h *Handle) (ui.Element, error) {
		style := widget.DefaultStyle()
		label := widget.NewLabel("status", "Frame A", style)
		alternate := false
		update := func() {
			alternate = !alternate
			if alternate {
				label.SetText("Frame B")
			} else {
				label.SetText("Frame A")
			}
		}
		platform := h.core.Load().platform.(*measuredApplicationPlatform)
		if primary {
			m.update = func() error {
				update()
				platform.updatePending = true
				return nil
			}
		}
		m.mu.Lock()
		m.stats.windows[platform.slot].handle = h
		m.mu.Unlock()
		return ui.NewColumn("root", label, widget.NewButton("toggle", "Change status", style, update)), nil
	})
}

func (m *multiwindowMeasure) snapshot() measureSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Duration slices are append-only. A snapshot can safely read its prefix.
	s := m.stats
	s.at = time.Now()
	return s
}

func (m *multiwindowMeasure) event(e applicationEvent) applicationEvent {
	if e.result.Wake {
		m.stats.events.wakes++
		return e
	}
	// A consumed zero event is still a real dequeued SDL event.
	m.stats.events.native++
	if e == (applicationEvent{}) {
		m.stats.events.ignored++
	}
	if e.result.Redraw || e.result.GeometryChanged || e.result.CancelPointer {
		m.stats.events.redraws++
	}
	if e.close {
		m.stats.events.closes++
	}
	if native, ok := e.target.(*sdl3.Platform); ok {
		// Use the original platform pointer for translation, never an SDL ID.
		target := m.targets[native]
		if target == nil {
			panic("multiwindow measurement: SDL routed an event to an unknown platform")
		}
		e.target = target
		m.stats.windows[target.slot].nativeEvents++
	}
	return e
}

func (m *multiwindowMeasure) poll() (applicationEvent, bool) {
	e, ok := m.sdlApplicationSource.poll()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stats.events.polls++
	if ok {
		e = m.event(e)
	}
	return e, ok
}

func (m *multiwindowMeasure) wait() (applicationEvent, error) {
	m.mu.Lock()
	m.stats.events.waits++
	m.stats.waitStart = time.Now()
	m.mu.Unlock()
	e, err := m.sdlApplicationSource.wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stats.waitStart = time.Time{}
	if err == nil {
		e = m.event(e)
	}
	return e, err
}

func (m *multiwindowMeasure) waitTimeout(timeout time.Duration) (applicationEvent, bool, error) {
	m.mu.Lock()
	m.stats.events.retryWaits++
	m.mu.Unlock()
	e, ok, err := m.sdlApplicationSource.waitTimeout(timeout)
	m.mu.Lock()
	defer m.mu.Unlock()
	if ok && err == nil {
		e = m.event(e)
	}
	return e, ok, err
}

func (p *measuredApplicationPlatform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	m := p.measure
	stats := &m.stats.windows[p.slot]
	m.mu.Lock()
	stats.calls++
	m.mu.Unlock()
	start := time.Now()
	result, err := p.Platform.DrawFrame(clear, commands, capture)
	elapsed := time.Since(start)
	var w, h, pw, ph int32
	if result.Presented && (!sdl.GetWindowSize(p.native, &w, &h) || !sdl.GetWindowSizeInPixels(p.native, &pw, &ph)) {
		return result, errors.Join(err, fmt.Errorf("multiwindow measurement: SDL window dimensions: %s", sdl.GetError()))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	stats.durations = append(stats.durations, elapsed)
	switch {
	case err != nil:
		stats.failures++
	case result.Presented:
		stats.presents++
		if p.updatePending && len(commands) != 0 {
			stats.drivenPresents++
			p.updatePending = false
		}
		stats.width, stats.height, stats.pixelWidth, stats.pixelHeight = w, h, pw, ph
	default:
		stats.skips++
	}
	return result, err
}

func (p *measuredApplicationPlatform) Close() error {
	err := p.Platform.Close()
	delete(p.measure.targets, p.Platform)
	p.measure.mu.Lock()
	p.measure.stats.windows[p.slot].live = false
	p.measure.mu.Unlock()
	return err
}

func (m *multiwindowMeasure) drive(ctx context.Context, head *Handle, before measureSnapshot) error {
	one, err := m.settled(ctx, "one-settled", before, 1)
	if err != nil {
		return err
	}
	open := func(n int) func() error {
		return func() error {
			for range n {
				if _, err := m.openWindow(false); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if err := head.Post(open(1)); err != nil {
		return err
	}
	two, err := m.settled(ctx, "two-settled", one, 2)
	if err != nil {
		return err
	}
	if err := m.idle(ctx, "two-idle-before", two); err != nil {
		return err
	}
	activeStart := m.snapshot()
	activeEnd, err := m.active(ctx, head, activeStart)
	if err != nil {
		return err
	}
	// No more posts: attribute late completions and delayed calls to drain,
	// then use that exact baseline as the start of the second idle interval.
	drained, err := m.settled(ctx, "two-drain-after-active", activeEnd, 2)
	if err != nil {
		return err
	}
	if drained.windows[1].calls != activeStart.windows[1].calls {
		return errors.New("multiwindow measurement: idle sibling redrew during active pair or drain phase (see native-event counts)")
	}
	if activeEnd.windows[0].drivenPresents == activeStart.windows[0].drivenPresents {
		return errors.New("multiwindow measurement: missing driven presentation in active pair phase")
	}
	if err := m.idle(ctx, "two-idle-after", drained); err != nil {
		return err
	}
	before = m.snapshot()
	if err := head.Post(open(2)); err != nil {
		return err
	}
	four, err := m.settled(ctx, "four-settled", before, 4)
	if err != nil {
		return err
	}
	for _, extra := range four.windows[2:4] {
		if err := extra.handle.Close(); err != nil {
			return err
		}
	}
	pair, err := m.settled(ctx, "two-after-four", four, 2)
	if err != nil {
		return err
	}
	for cycle, slot := range []int{1, 4} {
		old := pair.windows[slot]
		if err := old.pushNativeClose(); err != nil {
			return err
		}
		closed, err := m.settled(ctx, fmt.Sprintf("cycle-%d-closed", cycle+1), pair, 1)
		if err != nil {
			return err
		}
		if closed.windows[slot].live || closed.events.closes != pair.events.closes+1 {
			return fmt.Errorf("multiwindow measurement: missing targeted sibling close in cycle %d", cycle+1)
		}
		if err := old.handle.checkMeasurementStale(); err != nil {
			return err
		}
		if err := head.Post(open(1)); err != nil {
			return err
		}
		pair, err = m.settled(ctx, fmt.Sprintf("cycle-%d-reopened", cycle+1), closed, 2)
		if err != nil {
			return err
		}
		if err := old.handle.checkMeasurementStale(); err != nil {
			return err
		}
		fmt.Printf("cycle=%d stale_post=closed stale_close=noop retired_window=%d replacement_window=%d\n", cycle+1, slot+1, cycle+5)
	}
	return nil
}

func (w measureWindowStats) pushNativeClose() error {
	// SDL's error belongs to the calling OS thread, even when pushing an event off the UI thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var raw sdl.Event
	*(*sdl.WindowEvent)(unsafe.Pointer(&raw)) = sdl.WindowEvent{
		Type: sdl.EventWindowCloseRequested, WindowID: w.nativeID,
	}
	if !sdl.PushEvent(&raw) {
		return fmt.Errorf("multiwindow measurement: queue SDL close for %d: %s", w.nativeID, sdl.GetError())
	}
	return nil
}

func (h *Handle) checkMeasurementStale() error {
	if h.core.Load() != nil || !errors.Is(h.Post(func() error {
		return errors.New("multiwindow measurement: stale callback executed")
	}), mailbox.ErrClosed) {
		return errors.New("multiwindow measurement: retired handle was still attached or accepted work")
	}
	return h.Close()
}

func (m *multiwindowMeasure) awaitQuiet(ctx context.Context, live int) (measureSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		s := m.snapshot()
		n, ready := 0, 0
		for _, w := range s.windows {
			if w.live {
				n++
				if w.presents > 0 {
					ready++
				}
			}
		}
		if n == live && ready == live && !s.waitStart.IsZero() && s.at.Sub(s.waitStart) >= measureQuiet {
			return s, nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return s, fmt.Errorf("waiting for quiet with %d live windows (%d live, %d presented): %w", live, n, ready, ctx.Err())
		}
	}
}

func (s measureSnapshot) sameWaitAndLiveSet(after measureSnapshot) bool {
	if s.waitStart.IsZero() || s.waitStart != after.waitStart || s.events.waits != after.events.waits {
		return false
	}
	for i, w := range s.windows {
		next := after.windows[i]
		if w.live != next.live || (w.live && w.handle != next.handle) {
			return false
		}
	}
	return true
}

func (m *multiwindowMeasure) settled(ctx context.Context, name string, before measureSnapshot, live int) (measureSnapshot, error) {
	quiet, err := m.awaitQuiet(ctx, live)
	if err != nil {
		quiet.report(name, before)
		return quiet, fmt.Errorf("multiwindow measurement: %s: %w", name, err)
	}
	reportMultiwindowResources(name)
	after := m.snapshot()
	after.report(name, before)
	if !quiet.sameWaitAndLiveSet(after) {
		fmt.Printf("phase=%s settled_status=contaminated\n", name)
		return after, fmt.Errorf("multiwindow measurement: %s contaminated; untimed wait or live set changed during resource sampling", name)
	}
	return after, nil
}

func (m *multiwindowMeasure) idle(ctx context.Context, name string, before measureSnapshot) error {
	reportMultiwindowResources(name)
	if err := waitMeasureDeadline(ctx, before.at.Add(measureIdle)); err != nil {
		return err
	}
	after := m.snapshot()
	after.report(name, before)
	if !before.sameWaitAndLiveSet(after) || after.events != before.events {
		return fmt.Errorf("multiwindow measurement: %s contaminated; one untimed wait with the same live set did not cover the interval", name)
	}
	for i, w := range after.windows {
		if w.calls != before.windows[i].calls {
			return fmt.Errorf("multiwindow measurement: %s had unexpected draws", name)
		}
	}
	fmt.Printf("phase=%s idle_status=clean-blocking-idle\n", name)
	return nil
}

func (m *multiwindowMeasure) active(ctx context.Context, head *Handle, before measureSnapshot) (measureSnapshot, error) {
	const name = "one-busy-one-idle"
	issued := 0
	for slot := range measureSlots {
		if err := waitMeasureDeadline(ctx, before.at.Add(time.Duration(slot)*time.Second/measureHz)); err != nil {
			return measureSnapshot{}, err
		}
		if slot == measureSlots/2 {
			reportMultiwindowResources(name)
		}
		// Do not replay missed deadlines as a burst.
		if !time.Now().Before(before.at.Add(time.Duration(slot+1) * time.Second / measureHz)) {
			continue
		}
		if err := head.Post(m.update); err != nil {
			return measureSnapshot{}, err
		}
		issued++
	}
	if err := waitMeasureDeadline(ctx, before.at.Add(5*time.Second)); err != nil {
		return measureSnapshot{}, err
	}
	after := m.snapshot()
	after.report(name, before)
	fmt.Printf("phase=%s schedule_hz=%d slots=%d posts=%d missed_slots=%d\n", name, measureHz, measureSlots, issued, measureSlots-issued)
	return after, nil
}

func waitMeasureDeadline(ctx context.Context, until time.Time) error {
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s measureSnapshot) report(name string, before measureSnapshot) {
	a, b := s.events, before.events
	live := 0
	for _, w := range s.windows {
		if w.live {
			live++
		}
	}
	fmt.Printf("phase=%s elapsed=%s live=%d polls=%d untimed_wait_entries=%d retry_waits=%d wakes=%d native_events=%d unmapped_events=%d redraw_or_geometry_events=%d close_events=%d\n",
		name, s.at.Sub(before.at), live, a.polls-b.polls, a.waits-b.waits, a.retryWaits-b.retryWaits,
		a.wakes-b.wakes, a.native-b.native, a.ignored-b.ignored, a.redraws-b.redraws, a.closes-b.closes)
	for i, w := range s.windows {
		old := before.windows[i]
		if !w.live && !old.live {
			continue
		}
		fmt.Printf("phase=%s window=%d native_id=%d live=%t logical=%dx%d drawable=%dx%d draws=%d presents=%d driven_presents=%d skips=%d errors=%d mapped_native_events=%d",
			name, i+1, w.nativeID, w.live, w.width, w.height, w.pixelWidth, w.pixelHeight,
			w.calls-old.calls, w.presents-old.presents, w.drivenPresents-old.drivenPresents,
			w.skips-old.skips, w.failures-old.failures, w.nativeEvents-old.nativeEvents)
		times := w.durations[len(old.durations):]
		if len(times) != 0 {
			sorted := slices.Clone(times)
			slices.Sort(sorted)
			fmt.Printf(" draw_wall_samples=%d p50=%s p95=%s max=%s", len(times), sorted[(len(times)*50+99)/100-1],
				sorted[(len(times)*95+99)/100-1], sorted[len(times)-1])
			if len(old.durations) == 0 {
				fmt.Printf(" first_draw_wall=%s", times[0])
			}
			// The UI thread runs at most one draw at a time. If a call
			// was outstanding, its duration is the first new completion.
			if old.calls > len(old.durations) {
				fmt.Printf(" inflight_draw_wall=%s", times[0])
			}
		}
		fmt.Println()
	}
}

func reportMultiwindowResources(phase string) {
	data, pssErr := os.ReadFile("/proc/self/smaps_rollup")
	if pssErr == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			if value, ok := strings.CutPrefix(line, "Pss:"); ok {
				fmt.Printf("phase=%s process_pss=%q\n", phase, strings.TrimSpace(value))
				break
			}
		}
	} else {
		fmt.Printf("phase=%s process_pss=unavailable error=%q\n", phase, pssErr)
	}
	files, err := os.ReadDir("/proc/self/fdinfo")
	if err != nil {
		fmt.Printf("phase=%s i915_fdinfo=unavailable error=%q\n", phase, err)
		return
	}
	found := false
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join("/proc/self/fdinfo", file.Name()))
		if err != nil {
			continue // File descriptors may close between listing and reading.
		}
		var driver, client string
		var memory []string
		for line := range strings.SplitSeq(string(data), "\n") {
			key, value, _ := strings.Cut(line, ":")
			switch key {
			case "drm-driver":
				driver = strings.TrimSpace(value)
			case "drm-client-id":
				client = strings.TrimSpace(value)
			default:
				if strings.HasPrefix(key, "drm-resident-") || strings.HasPrefix(key, "drm-memory-") || strings.HasPrefix(key, "drm-total-") {
					memory = append(memory, key+":"+strings.TrimSpace(value))
				}
			}
		}
		if driver == "i915" {
			found = true
			fmt.Printf("phase=%s i915_fd=%s client=%q memory_fields=%q\n", phase, file.Name(), client, memory)
		}
	}
	if !found {
		fmt.Printf("phase=%s i915_fdinfo=unavailable reason=no-visible-i915-client\n", phase)
	}
}
