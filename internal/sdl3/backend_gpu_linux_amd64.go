package sdl3

import (
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

type platformGPUBackend struct {
	gpu       *hardwareGPU
	presenter *gpuPresenter
}

func (p *Platform) startGPU(title string, width, height int32) (err error) {
	if video := sdl.GetCurrentVideoDriver(); video != "wayland" {
		return fmt.Errorf("sdl3 gpu: hardware presentation requires Wayland, got video driver %q", video)
	}
	if !sdl.IsMainThread() {
		return errors.New("sdl3 gpu: startup requires the SDL main thread")
	}
	gpu, _, err := newHardwareGPU()
	if err != nil {
		return err
	}
	b := &platformGPUBackend{gpu: gpu}
	window := sdl.CreateWindow(title, width, height, sdl.WindowResizable|sdl.WindowVulkan|sdl.WindowHighPixelDensity)
	defer func() {
		if err != nil {
			err = errors.Join(err, b.close())
			if window != nil {
				sdl.DestroyWindow(window)
			}
		}
	}()
	if window == nil {
		return gpuFailure("create presentation window", sdl.GetError())
	}
	id := sdl.GetWindowID(window)
	if id == 0 {
		return gpuFailure("get presentation window ID", sdl.GetError())
	}
	// The first frame sizes the source from the current drawable, not the
	// requested window dimensions, which the compositor can change.
	b.presenter, err = newGPUPresenter(gpu.abi, gpu.device, window, 1, 1, p.session)
	if err != nil {
		return err
	}
	p.window, p.windowID, p.gpu = window, id, b
	return nil
}

func (b *platformGPUBackend) drawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (FrameResult, error) {
	if b.presenter == nil {
		return FrameResult{}, errors.New("sdl3 gpu: backend is closed")
	}
	frame, err := b.presenter.presentResponsive(clear, commands, capture)
	if err != nil {
		if b.presenter.paint == nil || errors.Is(err, ErrGPUDeviceFailed) {
			err = errors.Join(err, b.close())
		}
		return FrameResult{}, err
	}
	return FrameResult{Presented: frame.width != 0, Screenshot: frame.source}, nil
}

func (b *platformGPUBackend) measureText(text, fontPath string, fontSize float32) (ui.Size, error) {
	if b.presenter == nil {
		return ui.Size{}, errors.New("sdl3 gpu: backend is closed")
	}
	return b.presenter.measureLogicalText(text, fontPath, fontSize)
}

func (b *platformGPUBackend) shapeText(text, fontPath string, fontSize float32) (ui.TextGeometry, error) {
	if b.presenter == nil {
		return ui.TextGeometry{}, errors.New("sdl3 gpu: backend is closed")
	}
	return b.presenter.shapeLogicalText(text, fontPath, fontSize)
}

func (b *platformGPUBackend) close() error {
	if b.presenter != nil {
		b.presenter.close()
		b.presenter = nil
	}
	return b.gpu.close()
}
