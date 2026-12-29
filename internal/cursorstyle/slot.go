// Package cursorstyle connects element-owned cursor styles to hit testing without
// depending on the widget or UI packages.
package cursorstyle

// Slot holds the current cursor binding. Its zero value has no binding.
type Slot[C ~uint8] struct {
	resolve func(element any, focused, active bool) C
}

func (s *Slot[C]) cursorStyleSlot() *Slot[C] { return s }

// SlotFor finds the embedded slot through its sealed method.
func SlotFor[C ~uint8](element any) (slot *Slot[C]) {
	host, ok := element.(interface{ cursorStyleSlot() *Slot[C] })
	if !ok {
		return nil
	}
	// The sealed accessor cannot run caller code, but promotion through a
	// nil embedded pointer can panic before reaching it.
	defer func() {
		if recover() != nil {
			slot = nil
		}
	}()
	return host.cursorStyleSlot()
}

// Bind replaces a slot's resolver after successful theme validation. The
// resolver must not retain the element that owns the slot.
func Bind[C ~uint8](slot *Slot[C], resolve func(element any, focused, active bool) C) {
	slot.resolve = resolve
}

// Lookup resolves the palette cursor for a hit, which is treated as hovered
// even before any motion event. Zero leaves the automatic cursor in place.
func Lookup[C ~uint8](element any, focused, active bool) C {
	if slot := SlotFor[C](element); slot != nil && slot.resolve != nil {
		return slot.resolve(element, focused, active)
	}
	return 0
}
