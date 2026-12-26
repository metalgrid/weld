package sdl3

import (
	"errors"
	"fmt"
	"image"

	"github.com/jupiterrider/purego-sdl3/sdl"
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
// result. On Wayland with SDL's OpenGL renderer, capture uses a texture to
// avoid reading a stale window backbuffer after resize. This does not change
// when the window buffer resizes or cover Screenshot's direct readback.
// Call this on the thread that owns the window.
func (p *Platform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (FrameResult, error) {
	if p.window != nil && p.session.gpuError != nil {
		return FrameResult{}, p.session.gpuError
	}
	if p.gpu != nil {
		return p.gpu.drawFrame(clear, commands, capture)
	}
	var screenshot *image.RGBA
	var err error
	if capture && p.renderer != nil && sdl.GetCurrentVideoDriver() == "wayland" &&
		sdl.GetRendererName(p.renderer) == "opengl" && sdl.GetRenderTarget(p.renderer) == nil {
		screenshot, err = p.captureOffscreenFrame(clear, commands)
	} else {
		err = p.paintRendererFrame(clear, commands)
		if err == nil && capture {
			screenshot, err = p.captureScreenshot()
		}
	}
	if err != nil {
		return FrameResult{}, err
	}
	if err := p.Present(); err != nil {
		return FrameResult{}, err
	}
	return FrameResult{Presented: true, Screenshot: screenshot}, nil
}

func (p *Platform) paintRendererFrame(clear ui.Color, commands []ui.PaintCommand) error {
	if err := p.Clear(clear.R, clear.G, clear.B, clear.A); err != nil {
		return err
	}
	return p.Render(commands)
}

// captureOffscreenFrame paints with the usual logical coordinates and reads
// the same logical rectangle as the direct path. The texture must match the
// renderer's pixel output for a one-to-one copy back to the window.
func (p *Platform) captureOffscreenFrame(clear ui.Color, commands []ui.PaintCommand) (*image.RGBA, error) {
	var width, height int32
	if !sdl.GetRenderOutputSize(p.renderer, &width, &height) {
		return nil, fmt.Errorf("sdl3: get capture output size: %w", errors.New(sdl.GetError()))
	}
	target := sdl.CreateTexture(p.renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessTarget, width, height)
	if target == nil {
		return nil, fmt.Errorf("sdl3: create capture target: %w", errors.New(sdl.GetError()))
	}
	defer sdl.DestroyTexture(target)
	if !sdl.SetTextureBlendMode(target, sdl.BlendModeNone) {
		return nil, fmt.Errorf("sdl3: set capture target blend mode: %w", errors.New(sdl.GetError()))
	}
	screenshot, err := p.paintCaptureTarget(target, clear, commands)
	if err != nil {
		return nil, err
	}
	if !sdl.RenderTexture(p.renderer, target, nil, nil) {
		return nil, fmt.Errorf("sdl3: copy capture target to window: %w", errors.New(sdl.GetError()))
	}
	// Finish the copy before destroying its source. DrawFrame presents once.
	if !sdl.FlushRenderer(p.renderer) {
		return nil, fmt.Errorf("sdl3: flush capture copy: %w", errors.New(sdl.GetError()))
	}
	return screenshot, nil
}

func (p *Platform) paintCaptureTarget(target *sdl.Texture, clear ui.Color, commands []ui.PaintCommand) (_ *image.RGBA, err error) {
	// SDL can change the current target before reporting a bind error, so
	// restore it even when selecting the capture texture fails.
	defer func() {
		if !sdl.SetRenderTarget(p.renderer, nil) {
			err = errors.Join(err, fmt.Errorf("sdl3: restore window render target: %w", errors.New(sdl.GetError())))
		}
	}()
	if !sdl.SetRenderTarget(p.renderer, target) {
		return nil, fmt.Errorf("sdl3: select capture target: %w", errors.New(sdl.GetError()))
	}
	if err := p.paintRendererFrame(clear, commands); err != nil {
		return nil, err
	}
	return p.captureScreenshot()
}
