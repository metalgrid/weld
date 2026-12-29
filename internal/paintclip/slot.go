// Package paintclip lets internal widgets seal a paint context's effective clip.
package paintclip

// Slot is embedded in the paint context through a private alias. Child contexts
// copy it so sealing a child does not change the parent's boundary.
type Slot[T any] struct {
	current *T
	limit   *T
}

func (s *Slot[T]) paintClipSlot() *Slot[T] { return s }

type context[T any] interface{ paintClipSlot() *Slot[T] }

// Track records the effective clip after SetClip has translated and intersected it.
func Track[T any](ctx context[T], clip *T) {
	ctx.paintClipSlot().current = clip
}

// Limit returns the immutable sealed clip, or nil if no ancestor sealed one.
func Limit[T any](ctx context[T]) *T {
	return ctx.paintClipSlot().limit
}

// Seal makes the current effective clip a hard boundary for subsequent paint.
// Call it after SetClip on the viewport context, before creating descendants.
func Seal[T any](ctx context[T]) {
	s := ctx.paintClipSlot()
	if s.current != nil {
		// The limit must not alias the clip exposed on recorded paint commands.
		s.limit = new(*s.current)
	}
}
