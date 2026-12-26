package runloop

import (
	"slices"
	"time"
)

// A busy window yields to the event loop after this many timed callbacks.
const deadlineBatch = 32

// Deadlines holds one pending callback per key for one window. The zero value
// is ready to use. It belongs to the UI thread and must not be copied after
// use. Callers supply times from the same clock, preserving monotonic readings.
type Deadlines struct {
	pending   []deadline
	turnEnd   int // End of the prefix still eligible in the current turn.
	running   bool
	suspended bool
	closed    bool
}

type deadline struct {
	key string
	at  time.Time
	run func(time.Time) error
}

// Schedule replaces the key's pending callback and moves it to the end of the
// queue. A zero deadline, nil callback, or closed set rejects the request.
func (d *Deadlines) Schedule(key string, at time.Time, run func(time.Time) error) bool {
	if d.closed || at.IsZero() || run == nil {
		return false
	}
	d.Cancel(key)
	d.pending = append(d.pending, deadline{key: key, at: at, run: run})
	return true
}

// Cancel removes pending work for key, if any.
func (d *Deadlines) Cancel(key string) {
	i := slices.IndexFunc(d.pending, func(work deadline) bool { return work.key == key })
	if i >= 0 {
		d.remove(i)
	}
}

func (d *Deadlines) remove(i int) {
	d.pending = slices.Delete(d.pending, i, i+1)
	if i < d.turnEnd {
		d.turnEnd--
	}
}

// Next returns the earliest eligible wake, or zero when no wait is needed
// for this set. It may return a past deadline after resume or a full turn.
func (d *Deadlines) Next() time.Time {
	var at time.Time
	if !d.suspended {
		for _, work := range d.pending {
			if at.IsZero() || work.at.Before(at) {
				at = work.at
			}
		}
	}
	return at
}

// RunDue runs at most one batch, in queue order among work due at now. Work
// added or replaced during a callback waits for the next turn. Each callback
// receives the same turn time and may claim its caller's lifecycle state
// before doing user work. The first error ends the batch and is returned as is.
func (d *Deadlines) RunDue(now time.Time) error {
	if d.running || d.suspended || len(d.pending) == 0 {
		return nil
	}
	d.running = true
	d.turnEnd = len(d.pending)
	defer func() {
		d.running = false
		d.turnEnd = 0
	}()

	for range deadlineBatch {
		if d.suspended {
			break
		}
		// Look at the current queue: a callback can cancel or replace any
		// entry, but newly added work always sits after the turn boundary.
		i := slices.IndexFunc(d.pending[:d.turnEnd], func(work deadline) bool { return !work.at.After(now) })
		if i < 0 {
			break
		}
		run := d.pending[i].run
		d.remove(i)
		if err := run(now); err != nil {
			return err
		}
	}
	return nil
}

// SetSuspended suppresses waits and callbacks without changing deadlines.
func (d *Deadlines) SetSuspended(suspended bool) {
	d.suspended = suspended
}

// Close drops unstarted work and permanently rejects new schedules. Call it
// on the UI thread; concurrent close requests belong to the owning window.
func (d *Deadlines) Close() {
	d.closed = true
	d.pending = nil
	d.turnEnd = 0
}
