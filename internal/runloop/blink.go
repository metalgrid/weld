package runloop

import "time"

const (
	blinkKey      = "runloop:caret-blink"
	blinkInterval = 500 * time.Millisecond
)

// Blink controls the caret phase for one window on the UI thread. Its zero
// value shows the caret. It must not be copied after use.
type Blink struct {
	owner    string
	revision uint64
	hidden   bool
	pending  *Deadlines
}

// Hidden reports the phase to paint. A new owner or edit starts visible even
// before that frame has been presented.
func (b *Blink) Hidden(owner string, revision uint64) bool {
	return b.hidden && b.owner == owner && b.revision == revision
}

// Sync updates the clock after a successful visible paint. The caller reports
// the eligible editor actually painted; an inactive or empty owner stops the
// clock. An unchanged paint leaves any outstanding deadline in place.
func (b *Blink) Sync(deadlines *Deadlines, dirty *bool, owner string, revision uint64, active bool, now time.Time) {
	if !active || owner == "" || deadlines == nil || dirty == nil || deadlines.closed {
		b.Stop()
		return
	}
	if b.owner != owner || b.revision != revision || b.pending != nil && b.pending != deadlines {
		b.Stop()
		b.owner = owner
		b.revision = revision
	}
	if b.pending != nil {
		return
	}

	// Wait for another successful paint before arming the next half-cycle,
	// so a late turn or a failed presentation cannot replay missed phases.
	if deadlines.Schedule(blinkKey, now.Add(blinkInterval), func(time.Time) error {
		b.pending = nil
		b.hidden = !b.hidden
		*dirty = true
		return nil
	}) {
		b.pending = deadlines
		return
	}
	b.Stop()
}

// Stop cancels the pending tick and resets the phase to visible. Call it when
// the editor loses eligibility or the window is torn down.
func (b *Blink) Stop() {
	if b.pending != nil {
		b.pending.Cancel(blinkKey)
	}
	*b = Blink{}
}
