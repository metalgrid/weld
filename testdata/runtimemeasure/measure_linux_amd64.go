package runtimemeasure

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

const (
	phaseLength           = 5 * time.Second
	frequency             = 60
	activeSlots           = 5 * frequency
	warmSlots             = frequency / 2
	minWakeDrivenPresents = 285
	settle                = 500 * time.Millisecond
)

// Platform forwards native operations unchanged. Only the SDL thread writes
// the observation data. The driver publishes two immutable start times.
type Platform struct {
	*sdl3.Platform
	options                     ChildOptions
	ready, loopDone             chan struct{}
	beforeIdle, afterActive     chan struct{}
	result                      chan driveResult
	waiting                     atomic.Bool
	waitSignal                  atomic.Pointer[chan struct{}]
	idleStart, activeStart      atomic.Pointer[time.Time]
	idleAt, activeAt            time.Time
	idle, active                observations
	initialPresent, pendingWake bool
	drawTimes                   [activeSlots]time.Duration
}

type observations struct {
	polls, external, wakes                     int
	waits, retryWaits                          int
	blocked, longestWait                       time.Duration
	draws, presents, skips, failures, overruns int
	drivenPresents, samples                    int
}

// New allocates the observer and sample storage before any timed work.
func New(native *sdl3.Platform, options ChildOptions) *Platform {
	return &Platform{
		Platform: native, options: options, ready: make(chan struct{}), loopDone: make(chan struct{}),
		beforeIdle: make(chan struct{}, 1), afterActive: make(chan struct{}, 1), result: make(chan driveResult, 1),
	}
}

// WithScopedLayoutText opts into the native layout scope without observing text.
func (p *Platform) WithScopedLayoutText(layout func(ui.TextMeasurer, ui.TextShaper) error) error {
	return sdl3.WithLayoutText(p.Platform, layout)
}

func (p *Platform) phase(at time.Time) *observations {
	if start := p.activeStart.Load(); inPhase(at, start) {
		return &p.active
	}
	if start := p.idleStart.Load(); inPhase(at, start) {
		return &p.idle
	}
	return nil
}

func inPhase(at time.Time, start *time.Time) bool {
	return start != nil && !at.Before(*start) && at.Sub(*start) < phaseLength
}

func (p *Platform) event(result sdl3.EventResult, counts *observations) {
	if counts == nil {
		return
	}
	if result.Wake {
		counts.wakes++
		if counts == &p.active {
			p.pendingWake = true
		}
	} else {
		// SDL can consume native events that map to a zero EventResult.
		counts.external++
	}
}

func (p *Platform) PollEventResult() (sdl3.EventResult, bool) {
	result, ok := p.Platform.PollEventResult()
	counts := p.phase(time.Now())
	if counts != nil {
		counts.polls++
		if ok {
			p.event(result, counts)
		}
	}
	return result, ok
}

func (p *Platform) WaitEvent() (sdl3.EventResult, error) {
	if p.initialPresent && p.ready != nil {
		close(p.ready)
		p.ready = nil
	}
	p.waiting.Store(true)
	if signal := p.waitSignal.Load(); signal != nil {
		select {
		case *signal <- struct{}{}:
		default:
		}
	}
	start := time.Now()
	result, err := p.Platform.WaitEvent()
	end := time.Now()
	p.waiting.Store(false)
	p.wait(start, end, false)
	if err == nil {
		p.event(result, p.phase(end))
	}
	return result, err
}

func (p *Platform) WaitEventTimeout(timeout time.Duration) (sdl3.EventResult, bool, error) {
	start := time.Now()
	result, ok, err := p.Platform.WaitEventTimeout(timeout)
	end := time.Now()
	p.wait(start, end, true)
	if err == nil && ok {
		p.event(result, p.phase(end))
	}
	return result, ok, err
}

func (p *Platform) wait(start, end time.Time, retry bool) {
	p.idle.wait(start, end, p.idleStart.Load(), retry)
	p.active.wait(start, end, p.activeStart.Load(), retry)
}

func (o *observations) wait(start, end time.Time, phaseStart *time.Time, retry bool) {
	if phaseStart == nil {
		return
	}
	start = later(start, *phaseStart)
	phaseEnd := phaseStart.Add(phaseLength)
	if end.After(phaseEnd) {
		end = phaseEnd
	}
	if elapsed := end.Sub(start); elapsed > 0 {
		if retry {
			o.retryWaits++
		} else {
			o.waits++
			o.blocked += elapsed
			o.longestWait = max(o.longestWait, elapsed)
		}
	}
}

func later(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}

func (p *Platform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	start := time.Now()
	result, err := p.Platform.DrawFrame(clear, commands, capture)
	end := time.Now()
	if err == nil && result.Presented && len(commands) != 0 {
		p.initialPresent = true
	}
	if counts := p.phase(start); counts != nil {
		counts.draws++
		if p.phase(end) != counts {
			counts.overruns++
		}
		switch {
		case err != nil:
			counts.failures++
		case !result.Presented:
			counts.skips++
		default:
			counts.presents++
			if counts == &p.active && p.pendingWake {
				p.pendingWake = false
				if len(commands) != 0 && p.phase(end) == counts {
					counts.drivenPresents++
					if counts.samples < len(p.drawTimes) {
						p.drawTimes[counts.samples] = end.Sub(start)
						counts.samples++
					}
				}
			}
		}
	}
	return result, err
}

// Start warms, settles and drives the real loop from a producer goroutine.
// invalidate and stop may only use operations safe off the SDL thread.
func (p *Platform) Start(invalidate, stop func() error) {
	ready := p.ready
	go func() {
		result := p.drive(ready, invalidate)
		select {
		case <-p.loopDone:
			if result.err == nil {
				result.err = errEarlyExit
			}
		default:
			result.err = errors.Join(result.err, stop())
		}
		p.result <- result
	}()
}

type driveResult struct {
	start, middle, end    snapshot
	activeBaseline        *snapshot
	heapBefore, heapAfter uint64
	issued                int
	activeDeadlineMissed  bool
	err                   error
}

var errEarlyExit = errors.New("runtime measurement: loop exited before measurement completed")

func (p *Platform) drive(ready <-chan struct{}, invalidate func() error) (result driveResult) {
	select {
	case <-ready:
	case <-p.loopDone:
		result.err = errEarlyExit
		return
	}
	timer := time.NewTimer(0)
	timer.Stop()
	defer timer.Stop()
	warmStart := time.Now()
	if _, result.err = p.pace(timer, warmStart, warmSlots, invalidate); result.err != nil {
		return
	}
	if result.err = p.waitUntil(timer, warmStart.Add(time.Second/2+settle)); result.err != nil {
		return
	}
	if result.err = p.awaitWait(&p.beforeIdle); result.err != nil {
		return
	}
	runtime.GC()
	if result.err = result.start.read(); result.err != nil {
		return
	}
	result.heapBefore = result.start.mem.HeapAlloc
	p.idleAt = result.start.at
	p.idleStart.Store(&p.idleAt)
	if result.err = p.waitUntil(timer, result.start.at.Add(phaseLength)); result.err != nil {
		return
	}
	if result.err = result.middle.read(); result.err != nil {
		return
	}
	profile := &p.options.profile
	p.activeAt = result.middle.at
	if profile.mode != "" {
		defer func() {
			if err := profile.stopCPU(); err != nil {
				result.err = errors.Join(result.err, err)
			}
		}()
		if result.err = profile.start(); result.err != nil {
			return
		}
		// Keep the pre-active profile work out of both resource intervals.
		result.activeBaseline = new(snapshot)
		if result.err = result.activeBaseline.read(); result.err != nil {
			return
		}
		p.activeAt = result.activeBaseline.at
	}
	p.activeStart.Store(&p.activeAt)
	if result.issued, result.err = p.pace(timer, p.activeAt, activeSlots, invalidate); result.err != nil {
		return
	}
	activeDeadline := p.activeAt.Add(phaseLength)
	// The final invalidate can start on time but return after the active
	// interval. Keep its issue count and let Finish report the run before rejecting it.
	result.activeDeadlineMissed = p.options.qualify && !time.Now().Before(activeDeadline)
	if result.err = p.waitUntil(timer, activeDeadline); result.err != nil {
		return
	}
	if result.err = result.end.read(); result.err != nil {
		return
	}
	if result.err = profile.stopCPU(); result.err != nil {
		return
	}
	// An in-flight frame can cross the deadline. Observe the loop reaching
	// its untimed wait before collecting the still-live window and fixture.
	if result.err = p.awaitWait(&p.afterActive); result.err != nil {
		return
	}
	if result.err = profile.finishAlloc(); result.err != nil {
		return
	}
	runtime.GC()
	var postGC runtime.MemStats
	runtime.ReadMemStats(&postGC)
	result.heapAfter = postGC.HeapAlloc
	return
}

// awaitWait observes the live loop reaching an untimed wait without adding a
// control wake, which would itself invalidate Prism.
func (p *Platform) awaitWait(signal *chan struct{}) error {
	p.waitSignal.Store(signal)
	defer p.waitSignal.Store(nil)
	if p.waiting.Load() {
		return nil
	}
	select {
	case <-*signal:
		return nil
	case <-p.loopDone:
		return errEarlyExit
	}
}

func (p *Platform) pace(timer *time.Timer, start time.Time, slots int, invalidate func() error) (int, error) {
	issued := 0
	for slot := range slots {
		if err := p.waitUntil(timer, start.Add(time.Duration(slot)*time.Second/frequency)); err != nil {
			return issued, err
		}
		// Do not replay missed deadlines as a burst on a preempted process.
		if !time.Now().Before(start.Add(time.Duration(slot+1) * time.Second / frequency)) {
			continue
		}
		if err := invalidate(); err != nil {
			return issued, fmt.Errorf("runtime measurement: invalidate: %w", err)
		}
		issued++
	}
	return issued, nil
}

func (p *Platform) waitUntil(timer *time.Timer, until time.Time) error {
	timer.Reset(time.Until(until))
	select {
	case <-timer.C:
		return nil
	case <-p.loopDone:
		timer.Stop()
		return errEarlyExit
	}
}

// Finish joins the producer before platform teardown and reports only after
// both the loop and the timed intervals have ended.
func (p *Platform) Finish(loopErr error) error {
	close(p.loopDone)
	result := <-p.result
	if err := errors.Join(loopErr, result.err); err != nil {
		return err
	}
	clean := p.idle.longestWait == phaseLength && p.idle.draws == 0 && p.idle.retryWaits == 0 &&
		p.idle.external == 0 && p.idle.wakes == 0 && p.idle.polls == 0
	status := "contaminated"
	if clean {
		status = "clean-blocking-idle"
	}
	fmt.Printf("idle_status=%s\n", status)
	p.idle.report("idle", &result.start, &result.middle)
	p.active.report("active", cmp.Or(result.activeBaseline, &result.middle), &result.end)
	fmt.Printf("active_schedule_hz=%d slots=%d issued=%d missed_slots=%d wake_driven_presents=%d\n",
		frequency, activeSlots, result.issued, activeSlots-result.issued, p.active.drivenPresents)
	fmt.Printf("post_gc_live_go_heap_before_bytes=%d after_bytes=%d delta_bytes=%+d\n",
		result.heapBefore, result.heapAfter, int64(result.heapAfter)-int64(result.heapBefore))
	if p.idle.waits == 0 || result.issued == 0 || p.active.samples == 0 {
		return errors.New("runtime measurement: missing blocking idle wait or wake-driven active presentation")
	}
	if p.active.samples != p.active.drivenPresents {
		return errors.New("runtime measurement: frame sample capacity exceeded")
	}
	samples := p.drawTimes[:p.active.samples]
	slices.Sort(samples)
	fmt.Printf("active_native_draw_frame_wall_presented_samples=%d p50=%s p95=%s max=%s\n",
		len(samples), percentile(samples, 50), percentile(samples, 95), samples[len(samples)-1])
	if !p.options.qualify {
		return nil
	}
	var qualificationErrors []error
	if !clean {
		qualificationErrors = append(qualificationErrors,
			fmt.Errorf("runtime measurement: qualification requires clean blocking idle, got %s", status))
	}
	if result.issued != activeSlots {
		qualificationErrors = append(qualificationErrors, fmt.Errorf(
			"runtime measurement: qualification requires all %d scheduled slots, issued %d", activeSlots, result.issued))
	}
	if result.activeDeadlineMissed {
		qualificationErrors = append(qualificationErrors,
			errors.New("runtime measurement: qualification requires invalidations to finish before the active deadline"))
	}
	if p.active.drivenPresents < minWakeDrivenPresents {
		qualificationErrors = append(qualificationErrors, fmt.Errorf(
			"runtime measurement: qualification requires %d wake-driven presents per %d scheduled slots, got %d",
			minWakeDrivenPresents, activeSlots, p.active.drivenPresents))
	}
	return errors.Join(qualificationErrors...)
}

func percentile(sorted []time.Duration, percent int) time.Duration {
	return sorted[(len(sorted)*percent+99)/100-1]
}

type snapshot struct {
	at  time.Time
	cpu syscall.Rusage
	mem runtime.MemStats
}

func (s *snapshot) read() error {
	runtime.ReadMemStats(&s.mem)
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &s.cpu); err != nil {
		return fmt.Errorf("runtime measurement: process resource usage: %w", err)
	}
	s.at = time.Now()
	return nil
}

func (o *observations) report(name string, before, after *snapshot) {
	user := time.Duration(after.cpu.Utime.Nano() - before.cpu.Utime.Nano())
	system := time.Duration(after.cpu.Stime.Nano() - before.cpu.Stime.Nano())
	cycles := after.mem.NumGC - before.mem.NumGC
	pauseTotal := time.Duration(after.mem.PauseTotalNs - before.mem.PauseTotalNs)
	fmt.Printf("%s elapsed=%s cpu_user=%s cpu_system=%s go_alloc_bytes=%d go_alloc_count=%d gc_cycles=%d gc_pause_total=%s gc_pause_max_per_cycle=%s\n",
		name, after.at.Sub(before.at), user, system, after.mem.TotalAlloc-before.mem.TotalAlloc,
		after.mem.Mallocs-before.mem.Mallocs, cycles, pauseTotal, maxPause(&after.mem, cycles))
	fmt.Printf("%s draw_calls=%d presents=%d skips=%d draw_errors=%d draw_overruns=%d untimed_waits=%d retry_waits=%d untimed_wait_wall=%s longest_untimed_wait=%s poll_calls=%d wake_events=%d external_events=%d\n",
		name, o.draws, o.presents, o.skips, o.failures, o.overruns, o.waits, o.retryWaits, o.blocked, o.longestWait, o.polls, o.wakes, o.external)
}

func maxPause(after *runtime.MemStats, cycles uint32) string {
	if cycles > uint32(len(after.PauseNs)) {
		return "n/a (GC pause ring overwritten)"
	}
	var longest uint64
	for i := range cycles {
		longest = max(longest, after.PauseNs[(after.NumGC-1-i)%uint32(len(after.PauseNs))])
	}
	return time.Duration(longest).String()
}
