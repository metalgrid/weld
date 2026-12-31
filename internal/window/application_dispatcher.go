package window

import (
	"fmt"
	"time"

	"github.com/metalgrid/weld/internal/runloop"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/tray"
	"github.com/metalgrid/weld/ui"
)

const (
	applicationEventBatch = 64
	applicationRetryDelay = 16 * time.Millisecond
)

// A target is the platform pointer returned by the opener, not a reusable
// native ID. Quit and shared wakes need no target; closes always do.
type applicationEvent struct {
	target      applicationPlatform
	result      sdl3.EventResult
	quit, close bool
}

// The source is owned by the caller and used only on the locked UI thread.
// A false poll means an empty queue, not merely an ignored native event.
type applicationEventSource interface {
	poll() (applicationEvent, bool)
	wait() (applicationEvent, error)
	waitTimeout(time.Duration) (applicationEvent, bool, error)
}

type applicationDispatcher struct {
	app    *application
	source applicationEventSource
	now    func() time.Time
}

// newApplicationDispatcher binds an application to one source. The raw wake
// hook must be goroutine-safe and deliver a shared wake to that same source.
func newApplicationDispatcher(source applicationEventSource, open func(applicationWindowOptions) (applicationPlatform, error), wake func() error, onThread func() bool) *applicationDispatcher {
	shared := &applicationWake{signal: wake}
	a := newApplication(open, shared.notify, onThread)
	a.sharedWake = shared
	a.notificationQueue = &applicationMailbox{wake: shared}
	a.targets = make(map[applicationPlatform]*applicationWindow)
	d := &applicationDispatcher{app: a, source: source, now: time.Now}
	a.trayLastID = tray.QuitID
	a.startTray = a.serveTray
	a.trayNow = func() time.Time { return d.now() }
	return d
}

// run gives setup, native routing, callbacks, frames, and cleanup the same
// locked UI thread. The caller must keep the source and wake alive until return.
func (d *applicationDispatcher) run(setup func() error) error {
	return d.app.run(setup, d.loop)
}

func (d *applicationDispatcher) loop() error {
	var first applicationEvent
	var hasFirst, moreEvents, wakeReady bool
	var round []*applicationWindow
	for d.app.running() {
		var err error
		if s := d.app.tray; s != nil && !s.deadline.IsZero() && !d.now().Before(s.deadline) {
			if err := d.app.reap(); err != nil {
				return err
			}
			if !d.app.running() {
				return nil
			}
		}
		// Finish the consumed wake in bounded window rounds before reading
		// later native input or advancing to the next wake generation.
		if !wakeReady {
			var quit bool
			moreEvents, quit, err = d.drainEvents(first, hasFirst)
			if quit || err != nil {
				return err
			}
			first, hasFirst = applicationEvent{}, false
		}

		if q := d.app.notificationQueue; q.ready() {
			if err := d.app.turn(func() error { _, err := q.Drain(); return err }); err != nil {
				return err
			}
			if !d.app.running() {
				return nil
			}
		}
		// Close and open can mutate the live list from any turn. Visit the
		// windows that were live at the start of this round at most once.
		round = append(round[:0], d.app.live...)
		for _, entry := range round {
			if err := d.service(entry); err != nil {
				return err
			}
			if !d.app.running() {
				return nil
			}
		}
		clear(round)
		if !d.app.running() {
			return nil
		}
		var frameReady bool
		var deadline time.Time
		wakeReady, frameReady, deadline = d.nextWork()
		if moreEvents || wakeReady || frameReady {
			continue
		}
		if deadline.IsZero() {
			first, err = d.source.wait()
			if err != nil {
				return fmt.Errorf("window: wait for application event: %w", err)
			}
			hasFirst = true
		} else if remaining := deadline.Sub(d.now()); remaining > 0 {
			first, hasFirst, err = d.source.waitTimeout(runloop.BoundedWait(remaining))
			if err != nil {
				return fmt.Errorf("window: wait for application deadline: %w", err)
			}
		}
	}
	return nil
}

func (d *applicationDispatcher) drainEvents(first applicationEvent, hasFirst bool) (more, quit bool, err error) {
	for range applicationEventBatch {
		if !d.app.running() {
			return false, true, nil
		}
		if !hasFirst {
			var ok bool
			first, ok = d.source.poll()
			if !ok {
				return false, false, nil
			}
		}
		hasFirst = false
		if first.quit {
			if err := d.app.nativeQuit(); err != nil {
				return false, false, err
			}
			continue
		}
		if first.result.Wake {
			if generation := d.app.sharedWake.consume(); generation != 0 {
				for _, entry := range d.app.live {
					entry.captureAccessibility(generation)
				}
			}
			if err := d.app.dispatchTray(); err != nil {
				return false, false, err
			}
			// A control-only wake still settles requested closes. Yield to
			// window work before consuming another wake generation.
			return true, false, d.app.turn(func() error { return nil })
		}
		if entry := d.app.targets[first.target]; entry != nil {
			if first.close {
				err = d.app.nativeClose(entry.handle)
			} else if first.result != (sdl3.EventResult{}) {
				entry.probeFrame = entry.probeFrame || first.result.GeometryChanged || first.result.CancelPointer || first.result.Redraw
				err = d.app.dispatchWindow(entry.handle, func(w *window) error { return w.routeNative(first.result) })
			}
			if err != nil {
				return false, false, err
			}
		}
	}
	return true, false, nil
}

func (d *applicationDispatcher) service(entry *applicationWindow) error {
	if entry.queue.ready() {
		if err := d.app.dispatchWindow(entry.handle, (*window).serviceApplicationCallbacks); err != nil {
			return err
		}
	}
	if entry.readyAccessibility() {
		if err := entry.dispatchAccessibility(); err != nil {
			return err
		}
	}
	w := entry.core
	now := d.now()
	retrying := now.Before(entry.retryAt)
	at := w.deadlines.Next()
	timerDue := !at.IsZero() && !at.After(now)
	if !entry.probeFrame && !timerDue && (!w.dirty || retrying) {
		return nil
	}
	return d.app.dispatchWindow(entry.handle, func(w *window) error {
		entry.probeFrame = false
		size, err := w.frameSize()
		if err != nil {
			return err
		}
		w.deadlines.SetSuspended(size == (ui.Size{}))
		if size == (ui.Size{}) {
			// A zero-size draw clears native input and accessibility state
			// without painting. A later visibility event will probe again.
			entry.retryAt = time.Time{}
			_, err := w.draw(size)
			w.dirty = false
			return err
		}
		// Earlier batches of this window's consumed wake retain priority.
		// Callbacks awaiting a future wake cannot borrow this timer turn.
		if !entry.queue.ready() {
			if err := w.deadlines.RunDue(now); err != nil {
				return err
			}
		}
		// Timed work may dirty the frame or close the window. It does not
		// shorten the presentation retry delay.
		if !w.dirty || retrying || !entry.queue.Claim() {
			return nil
		}
		presented, err := w.draw(size)
		if err != nil {
			return err
		}
		entry.retryAt = time.Time{}
		w.dirty = !presented
		if w.dirty {
			entry.retryAt = d.now().Add(applicationRetryDelay)
		}
		return nil
	})
}

func (d *applicationDispatcher) nextWork() (wakeReady, frameReady bool, deadline time.Time) {
	if s := d.app.tray; s != nil {
		deadline = s.deadline
	}
	if d.app.notificationQueue.ready() {
		return true, false, time.Time{}
	}
	// Use the current live set, not the snapshot. A turn may have closed a
	// retrying window or opened one that has not had a first frame yet.
	for _, entry := range d.app.live {
		if entry.queue.ready() || entry.readyAccessibility() {
			// No wait is needed, regardless of which frames are ready.
			return true, false, time.Time{}
		}
		// Timers are not wake work: even when overdue they must yield to
		// the next bounded native event batch, not skip event polling.
		if at := entry.core.deadlines.Next(); !at.IsZero() && (deadline.IsZero() || at.Before(deadline)) {
			deadline = at
		}
		if !entry.core.dirty {
			continue
		}
		if entry.retryAt.IsZero() {
			frameReady = true
		} else if deadline.IsZero() || entry.retryAt.Before(deadline) {
			deadline = entry.retryAt
		}
	}
	return false, frameReady, deadline
}
