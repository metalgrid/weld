// Package viewport carries private focus, hit-testing, and scrolling hooks
// without depending on the UI package or its geometry types.
package viewport

// Slot seals the viewport hooks. Embed it through an unexported alias to
// keep the field and the hooks out of the embedding type's public API.
type Slot[R any] struct {
	reveal     func(childID string, childLocal R) R
	key        func(key string) bool
	hit        any
	autoScroll any
}

func (s *Slot[R]) viewportSlot() *Slot[R] { return s }

// Bind sets the hooks on an embedded slot. Either hook may be nil.
func Bind[R any](s *Slot[R], reveal func(childID string, childLocal R) R, key func(key string) bool) {
	s.reveal, s.key = reveal, key
}

// BindHit shares a container's normal hit test with nested context anchors.
func BindHit[R, E, P any](s *Slot[R], hit func(P) (E, P)) { s.hit = hit }

// Hit returns the front child and its local point, without sending a press.
func Hit[R, E, P any](element E, point P) (E, P) {
	if owner, ok := any(element).(interface{ viewportSlot() *Slot[R] }); ok {
		if s := owner.viewportSlot(); s != nil {
			if hit, ok := s.hit.(func(P) (E, P)); ok {
				return hit(point)
			}
		}
	}
	var zero E
	return zero, point
}

// BindAutoScroll sets or clears a viewport's optional drag autoscroll hook.
func BindAutoScroll[R, P any](s *Slot[R], fn func(P) bool) { s.autoScroll = fn }

// AutoScroll offers one step at an element-local point. It reports whether
// the viewport moved, so callers can try an ancestor if it did not.
func AutoScroll[R, P any](element any, at P) bool {
	if owner, ok := element.(interface{ viewportSlot() *Slot[R] }); ok {
		if s := owner.viewportSlot(); s != nil {
			if step, ok := s.autoScroll.(func(P) bool); ok && step != nil {
				return step(at)
			}
		}
	}
	return false
}

// Reveal asks a parent to reveal a target in a direct child's coordinates.
// A zero local rectangle means the entire child. The result is the target in
// the receiving parent's coordinates after any scroll, or zero if unmapped.
func Reveal[R any](element any, childID string, local R) R {
	if owner, ok := element.(interface{ viewportSlot() *Slot[R] }); ok {
		if s := owner.viewportSlot(); s != nil && s.reveal != nil {
			return s.reveal(childID, local)
		}
	}
	var zero R
	return zero
}

// Key offers an unhandled navigation key to an ancestor. It reports whether
// the ancestor consumed the key; at a scroll limit it can return false.
func Key[R any](element any, key string) bool {
	if owner, ok := element.(interface{ viewportSlot() *Slot[R] }); ok {
		if s := owner.viewportSlot(); s != nil && s.key != nil {
			return s.key(key)
		}
	}
	return false
}
