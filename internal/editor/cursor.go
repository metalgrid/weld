package editor

// HoverClear is a method expression for clearing a router's hover state.
type HoverClear[R any] func(*R) bool

func (clear HoverClear[R]) hoverClear() HoverClear[R] { return clear }

// ClearHover reports whether the router had hover state to clear.
func ClearHover[R any, P interface {
	*R
	hoverClear() HoverClear[R]
}](r P) bool {
	clear := r.hoverClear()
	return clear != nil && clear(r)
}

// CaptureCursor is the press-time cursor. Zero means no active capture.
type CaptureCursor uint8

// PointerCapture keeps the press-time shape until the gesture expires.
type PointerCapture struct {
	Cursor  CaptureCursor
	Current func() bool
}

func (c PointerCapture) captureCursor() CaptureCursor {
	if c.Current != nil && !c.Current() {
		return 0
	}
	return c.Cursor
}

// CapturedCursor returns the native shape requested by the capture owner.
func CapturedCursor(r interface{ captureCursor() CaptureCursor }) CaptureCursor {
	return r.captureCursor()
}
