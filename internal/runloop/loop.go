// Package runloop batches SDL events and schedules frames on demand. Callers
// retain ownership of the window thread, routing, and frame preparation.
package runloop

import (
	"fmt"
	"math"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

const (
	maxEventBatch = 256
	retryDelay    = 16 * time.Millisecond
)

// EventSource supplies native events on the caller's window thread.
type EventSource interface {
	PollEventResult() (sdl3.EventResult, bool)
	WaitEvent() (sdl3.EventResult, error)
	WaitEventTimeout(time.Duration) (sdl3.EventResult, bool, error)
}

// Frame connects the scheduler to the caller's rendering state. The caller
// sets Dirty to request a frame, including the initial frame. Draw reports
// whether it presented; it is also called for a zero size so the caller can
// clear native state without painting. The optional Deadlines set belongs to
// the UI thread and closes when Run exits. Its callbacks must set Dirty if
// they need a redraw.
type Frame struct {
	Dirty     *bool
	Size      func() (ui.Size, error)
	Draw      func(ui.Size) (presented bool, err error)
	Deadlines *Deadlines

	// OnQuit handles quit events instead of stopping the loop automatically.
	// Native global quits pass true; window close requests pass false.
	// A nil return continues the loop; a non-nil error stops it unchanged.
	OnQuit func(nativeQuit bool) error
}

// Loop routes events and schedules frames synchronously on the calling thread.
type Loop struct {
	source EventSource
	route  func(sdl3.EventResult) error
	now    func() time.Time
}

// New connects a window's event source to its native event router.
func New(source EventSource, route func(sdl3.EventResult) error) Loop {
	return Loop{source: source, route: route, now: time.Now}
}

// BoundedWait caps a positive wait to SDL's signed 32-bit millisecond limit.
// Keep the original deadline and recheck the clock after the wait.
func BoundedWait(remaining time.Duration) time.Duration {
	return min(remaining, math.MaxInt32*time.Millisecond)
}

// Run processes events until quit or error. Each turn drains native events,
// runs one due callback batch, then attempts a frame if needed. Name prefixes
// wait errors; routing, quit handler, callback, and frame errors are returned unchanged.
func (l Loop) Run(name string, frame Frame) error {
	if frame.Deadlines != nil {
		defer frame.Deadlines.Close()
	}
	var first *sdl3.EventResult
	var retryAt time.Time
	for {
		full, quit, err := l.drain(first, frame.OnQuit)
		if quit || err != nil {
			return err
		}
		first = nil

		var deadlineAt time.Time
		if frame.Deadlines != nil {
			deadlineAt = frame.Deadlines.Next()
		}
		if *frame.Dirty || !deadlineAt.IsZero() && !l.now().Before(deadlineAt) {
			retryAt, err = l.runFrame(frame, retryAt)
			if err != nil {
				return err
			}
			if frame.Deadlines != nil {
				deadlineAt = frame.Deadlines.Next()
			}
		}
		if full {
			continue
		}

		wakeAt, waitFor := retryAt, "wait to retry frame"
		if !deadlineAt.IsZero() && (wakeAt.IsZero() || deadlineAt.Before(wakeAt)) {
			wakeAt, waitFor = deadlineAt, "wait for deadline"
		}
		if wakeAt.IsZero() {
			result, err := l.source.WaitEvent()
			if err != nil {
				return fmt.Errorf("%s: wait for event: %w", name, err)
			}
			first = new(result)
		} else if remaining := wakeAt.Sub(l.now()); remaining > 0 {
			result, ok, err := l.source.WaitEventTimeout(BoundedWait(remaining))
			if err != nil {
				return fmt.Errorf("%s: %s: %w", name, waitFor, err)
			}
			if ok {
				first = new(result)
			}
			// A timeout alone does not establish that either deadline elapsed.
		}
	}
}

func (l Loop) runFrame(frame Frame, retryAt time.Time) (time.Time, error) {
	size, err := frame.Size()
	if err != nil {
		return time.Time{}, err
	}
	// Probe visibility before callbacks or a retry. Without a drawable,
	// only native cleanup runs; the next invalidation probes again.
	visible := size != (ui.Size{})
	if frame.Deadlines != nil {
		frame.Deadlines.SetSuspended(!visible)
		if visible {
			if err := frame.Deadlines.RunDue(l.now()); err != nil {
				return time.Time{}, err
			}
		}
	}
	if visible {
		if !*frame.Dirty {
			return time.Time{}, nil
		}
		if !retryAt.IsZero() && l.now().Before(retryAt) {
			return retryAt, nil
		}
	}
	presented, err := frame.Draw(size)
	if err != nil {
		return time.Time{}, err
	}
	*frame.Dirty = visible && !presented
	if *frame.Dirty {
		return l.now().Add(retryDelay), nil
	}
	return time.Time{}, nil
}

// Drain routes one bounded batch without waiting. An event already read by a
// wait counts toward the bound. Quit stops the batch without being routed.
func (l Loop) Drain(first *sdl3.EventResult) (full, quit bool, err error) {
	return l.drain(first, nil)
}

func (l Loop) drain(first *sdl3.EventResult, onQuit func(bool) error) (full, quit bool, err error) {
	for range maxEventBatch {
		var result sdl3.EventResult
		if first != nil {
			result, first = *first, nil
		} else {
			var ok bool
			result, ok = l.source.PollEventResult()
			if !ok {
				return false, false, nil
			}
		}
		if result.Event.Type == ui.EventQuit {
			if onQuit == nil {
				return false, true, nil
			}
			if err := onQuit(result.NativeQuit); err != nil {
				return false, false, err
			}
			continue
		}
		if err := l.route(result); err != nil {
			return false, false, err
		}
	}
	return true, false, nil
}
