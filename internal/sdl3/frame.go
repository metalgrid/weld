package sdl3

import (
	"image"

	"github.com/metalgrid/weld/ui"
)

// FrameResult reports whether a frame was presented or skipped. A skipped
// frame has no screenshot. A captured screenshot is copied before presenting.
type FrameResult struct {
	Presented  bool
	Screenshot *image.RGBA
}

// DrawFrame clears, paints, optionally captures, and presents a frame. The SDL
// renderer does not skip frames. A failure returns a zero result and stops the
// remaining steps. Call this on the thread that owns the window and renderer.
func (p *Platform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (FrameResult, error) {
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
