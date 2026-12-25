package sdl3

import (
	"image"

	"github.com/metalgrid/weld/ui"
)

// FrameResult reports whether a frame was presented or skipped. A skipped
// frame has no screenshot. Captured pixels are a Go-owned copy of the rendered
// frame, not compositor output.
type FrameResult struct {
	Presented  bool
	Screenshot *image.RGBA
}

// DrawFrame clears, paints, optionally captures, and presents a frame using
// the backend selected at startup. GPU requires an opaque clear color and may
// skip a frame without error; pump events and retry. A failure returns a zero
// result. Call this on the thread that owns the window.
func (p *Platform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (FrameResult, error) {
	if p.gpu != nil {
		return p.gpu.drawFrame(clear, commands, capture)
	}
	if err := p.Clear(clear.R, clear.G, clear.B, clear.A); err != nil {
		return FrameResult{}, err
	}
	if err := p.Render(commands); err != nil {
		return FrameResult{}, err
	}
	var screenshot *image.RGBA
	if capture {
		var err error
		screenshot, err = p.captureScreenshot()
		if err != nil {
			return FrameResult{}, err
		}
	}
	if err := p.Present(); err != nil {
		return FrameResult{}, err
	}
	return FrameResult{Presented: true, Screenshot: screenshot}, nil
}
