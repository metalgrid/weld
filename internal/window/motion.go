package window

import (
	"time"

	"github.com/metalgrid/weld/internal/motion"
)

const motionDeadline = "style-motion"

type motionState struct {
	frame   motion.Frame
	reduced bool
	snap    bool // An enable remains effective until a snapped layout presents.
	pending bool // The current layout has not yet been presented.
	now     func() time.Time
}

func (m *motionState) time() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *motionState) begin() {
	m.frame.Begin(m.time(), m.reduced || m.snap)
	m.pending = false
}

func (w *window) setReducedMotion(on bool) {
	if w.motion.reduced == on {
		return
	}
	w.motion.reduced = on
	if on {
		w.freezeImages()
		w.motion.snap = true
		w.deadlines.Cancel(motionDeadline)
	}
	w.invalidate()
}

func (w *window) commitMotion() {
	m := &w.motion
	if !m.pending {
		return
	}
	at := m.frame.CommitAt(m.time)
	m.pending, m.snap = false, false
	if m.frame.Reduced || at.IsZero() {
		w.deadlines.Cancel(motionDeadline)
	} else if w.mailbox.Claim() {
		w.deadlines.Schedule(motionDeadline, at, w.resampleMotion)
	}
}

func (w *window) resampleMotion(time.Time) error {
	if w.mailbox.Claim() {
		w.invalidate()
	}
	return nil
}

func (w *window) clearMotion() { w.motion = motionState{} }
