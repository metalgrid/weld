// Package caret connects an opted-in paint frame to the runtime's caret phase.
// It carries only an owner and revision, not editor contents or timing state.
package caret

// Phase decides whether the matching editor's caret is hidden this frame.
type Phase interface {
	Hidden(owner string, revision uint64) bool
}

// Slot is embedded in the paint context through a private alias. Child contexts
// copy the slot so they share the report and the phase lifetime.
type Slot struct{ frame *frame }

type frame struct {
	owner    string
	phase    Phase
	observed bool
	revision uint64
}

func (s *Slot) caretSlot() *Slot { return s }

type context interface{ caretSlot() *Slot }

// Begin opts in a fresh root paint context before any children are created.
// The caller must call End to disconnect the phase after painting.
func Begin(ctx context, owner string, phase Phase) {
	if owner != "" && phase != nil {
		ctx.caretSlot().frame = &frame{owner: owner, phase: phase}
	}
}

// Hidden observes a painted editor caret and checks its phase. Offsets and
// clipping are determined by the editor before it calls Hidden.
func Hidden(ctx context, owner string, revision uint64) bool {
	f := ctx.caretSlot().frame
	if f == nil || f.phase == nil || f.owner != owner {
		return false
	}
	f.observed, f.revision = true, revision
	return f.phase.Hidden(owner, revision)
}

// End disconnects the phase from the entire context tree and reports a matching
// editor if one was observed. The caller still checks its text input area.
func End(ctx context) (owner string, revision uint64) {
	s := ctx.caretSlot()
	if f := s.frame; f != nil {
		if f.observed {
			owner, revision = f.owner, f.revision
		}
		*f = frame{}
		s.frame = nil
	}
	return owner, revision
}
