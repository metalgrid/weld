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

	previous map[any]any
	staged   map[any]any
	deadline time.Time
}

// Begin starts another layout pass, discarding unpresented samples and wakes.
func (f *Frame) Begin(now time.Time, reduced bool) {
	f.Now, f.Reduced = now, reduced
	clear(f.staged)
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
}

// Wake requests a resample at an absolute time. Only the earliest wake wins.
func (f *Frame) Wake(at time.Time) {
	if !at.IsZero() && (f.deadline.IsZero() || at.Before(f.deadline)) {
		f.deadline = at
	}
}

// Deadline returns the earliest wake requested during the current pass.
func (f *Frame) Deadline() time.Time { return f.deadline }

// Commit promotes the presented pass, forgetting unvisited keys. Only call
// it when presentation succeeds and the painted frame used a new layout pass.
func (f *Frame) Commit() {
	f.previous, f.staged = f.staged, f.previous
	clear(f.staged)
	f.deadline = time.Time{}
}
