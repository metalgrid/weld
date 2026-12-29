package editor

// CaptureCursor is the press-time cursor. Zero means no active capture.
type CaptureCursor uint8

// PointerCapture is embedded privately by the router. A non-nil capture
// can report zero when its owner has ended the gesture outside pointer routing.
type PointerCapture func() CaptureCursor

func (c PointerCapture) captureCursor() CaptureCursor {
	if c == nil {
		return 0
	}
	return c()
}

// CapturedCursor returns the native shape requested by the capture owner.
func CapturedCursor(r interface{ captureCursor() CaptureCursor }) CaptureCursor {
	return r.captureCursor()
}
