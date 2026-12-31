// Package motion carries presentation-scoped animation samples through layout.
package motion

import "time"

// Slot seals a frame pointer so a layout context can carry it privately.
type Slot struct {
	frame *Frame
}

func (s *Slot) motionSlot() *Slot { return s }

type layout interface{ motionSlot() *Slot }

// Bind attaches frame to a non-nil layout context. Copies of the context share it.
func Bind(ctx layout, frame *Frame) { ctx.motionSlot().frame = frame }

// From returns the frame, if any, attached to a non-nil layout context.
func From(ctx layout) *Frame { return ctx.motionSlot().frame }

// Frame stages samples for one layout pass. Previous always reads the last
// presented layout, not another visit during this pass. A frame belongs to
// one window thread.
type Frame struct {
	Now     time.Time
	Reduced bool

	previous    map[any]any
	staged      map[any]any
	deadline    time.Time
	activations map[any]activation
}

type activation struct {
	firstWake time.Duration
	present   func(time.Time)
}

// Begin starts another layout pass, discarding unpresented samples and wakes.
func (f *Frame) Begin(now time.Time, reduced bool) {
	f.Now, f.Reduced = now, reduced
	clear(f.staged)
	clear(f.activations)
	f.deadline = time.Time{}
}

// Previous returns the last presented sample for key, or nil if absent.
func (f *Frame) Previous(key any) any { return f.previous[key] }

// Store stages a sample for this pass. The caller must not mutate the sample
// after storing it, including on subsequent visits before presentation.
func (f *Frame) Store(key, value any) {
	if f.staged == nil {
		f.staged = make(map[any]any)
	}
	f.staged[key] = value
	if len(f.activations) != 0 {
		delete(f.activations, key)
	}
}

// StoreActivation stages a sample with a first wake relative to presentation.
// The callback anchors only the candidate's timing after successful
// presentation; the paint already handed to layout must not change.
func (f *Frame) StoreActivation(key, value any, firstWake time.Duration, present func(time.Time)) {
	f.Store(key, value)
	if f.activations == nil {
		f.activations = make(map[any]activation)
	}
	f.activations[key] = activation{firstWake, present}
}

// Wake requests a resample at an absolute time. Only the earliest wake wins.
func (f *Frame) Wake(at time.Time) {
	if !at.IsZero() && (f.deadline.IsZero() || at.Before(f.deadline)) {
		f.deadline = at
	}
}

// AbsoluteDeadline returns the earliest wake independent of presentation time.
func (f *Frame) AbsoluteDeadline() time.Time { return f.deadline }

// Deadline previews the earliest wake if presentation were to happen at Now.
func (f *Frame) Deadline() time.Time {
	at := f.deadline
	for _, a := range f.activations {
		if candidate := f.Now.Add(a.firstWake); at.IsZero() || candidate.Before(at) {
			at = candidate
		}
	}
	return at
}

// Commit promotes a pass presented synchronously at its layout time.
func (f *Frame) Commit() { f.CommitAt(nil) }

// CommitAt promotes the presented pass and returns its earliest wake. It
// reads the presentation clock only when there are new animations to anchor.
func (f *Frame) CommitAt(clock func() time.Time) time.Time {
	if len(f.activations) != 0 {
		at := f.Now
		if clock != nil {
			at = clock()
		}
		for _, a := range f.activations {
			a.present(at)
			f.Wake(at.Add(a.firstWake))
		}
		clear(f.activations)
	}
	wake := f.deadline
	f.previous, f.staged = f.staged, f.previous
	clear(f.staged)
	f.deadline = time.Time{}
	return wake
}
