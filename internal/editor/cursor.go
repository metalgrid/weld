package editor

// CaptureCursor holds the press-time cursor during a captured gesture.
// The router embeds it privately. Zero means no capture.
type CaptureCursor uint8

func (c CaptureCursor) captureCursor() CaptureCursor { return c }

// CapturedCursor returns the native shape requested by the capture owner.
func CapturedCursor(r interface{ captureCursor() CaptureCursor }) CaptureCursor {
	return r.captureCursor()
}
