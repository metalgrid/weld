package editor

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
