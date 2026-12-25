// Package runloop batches SDL events and schedules frames on demand. Callers
// retain ownership of the window thread, routing, and frame preparation.
package runloop

import (
	"fmt"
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
// clear native state without painting.
type Frame struct {
	Dirty *bool
	Size  func() (ui.Size, error)
	Draw  func(ui.Size) (presented bool, err error)
}

// Loop routes events and schedules frames synchronously on the calling thread.
type Loop struct {
	source EventSource
	route  func(sdl3.EventResult) error
}

// New connects a window's event source to its native event router.
func New(source EventSource, route func(sdl3.EventResult) error) Loop {
	return Loop{source: source, route: route}
}

// Run processes events until quit or error. Name prefixes wait errors; routing
// and frame errors are returned unchanged.
func (l Loop) Run(name string, frame Frame) error {
	var first *sdl3.EventResult
	var retryAt time.Time
	for {
		full, quit, err := l.Drain(first)
		if quit || err != nil {
			return err
		}
		first = nil
		if *frame.Dirty {
			size, err := frame.Size()
			if err != nil {
				return err
			}
			// Check visibility even during a retry. A missing drawable
			// suspends frame attempts until a new event invalidates it.
			if size == (ui.Size{}) || !time.Now().Before(retryAt) {
				presented, err := frame.Draw(size)
				if err != nil {
					return err
				}
				*frame.Dirty = size != (ui.Size{}) && !presented
				retryAt = time.Time{}
				if *frame.Dirty {
					retryAt = time.Now().Add(retryDelay)
				}
			}
		}
		if full {
			continue
		}
		if retryAt.IsZero() {
			result, err := l.source.WaitEvent()
			if err != nil {
				return fmt.Errorf("%s: wait for event: %w", name, err)
			}
			first = &result
		} else if remaining := time.Until(retryAt); remaining > 0 {
			result, ok, err := l.source.WaitEventTimeout(remaining)
			if err != nil {
				return fmt.Errorf("%s: wait to retry frame: %w", name, err)
			}
			if ok {
				first = &result
			} else {
				retryAt = time.Time{}
			}
		}
	}
}

// Drain routes one bounded batch without waiting. An event already read by a
// wait counts toward the bound. Quit stops the batch without being routed.
func (l Loop) Drain(first *sdl3.EventResult) (full, quit bool, err error) {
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
			return false, true, nil
		}
		if err := l.route(result); err != nil {
			return false, false, err
		}
	}
	return true, false, nil
}
