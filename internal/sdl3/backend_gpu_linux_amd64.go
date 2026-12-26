package sdl3

import (
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

type platformGPUBackend struct {
	session   *Session
	presenter *gpuPresenter // Holds a lease until the presenter is closed.
}

func (p *Platform) startGPU(title string, width, height int32) error {
	if video := sdl.GetCurrentVideoDriver(); video != "wayland" {
		return fmt.Errorf("sdl3 gpu: hardware presentation requires Wayland, got video driver %q", video)
	}
	if !sdl.IsMainThread() {
		return errors.New("sdl3 gpu: startup requires the SDL main thread")
	}
	return p.startGPUWindow(newHardwareGPU, func() *sdl.Window {
		return sdl.CreateWindow(title, width, height, sdl.WindowResizable|sdl.WindowVulkan|sdl.WindowHighPixelDensity)
	}, func(gpu *hardwareGPU, window *sdl.Window) (*gpuPresenter, error) {
		// The first frame sizes the source from the current drawable, not the
		// requested window dimensions, which the compositor can change.
		return newGPUPresenter(gpu.abi, gpu.device, window, 1, 1, p.session)
	})
}

// startGPUWindow owns rollback until both the window and its presenter are ready.
func (p *Platform) startGPUWindow(
	open func() (*hardwareGPU, gpuDeviceInfo, error),
	create func() *sdl.Window,
	present func(*hardwareGPU, *sdl.Window) (*gpuPresenter, error),
) (err error) {
	gpu, err := p.session.gpuDevice.acquire(open)
	if err != nil {
		return err
	}
	window := create()
	var windowID sdl.WindowID
	if window != nil {
		windowID = sdl.GetWindowID(window)
	}
	defer func() {
		if err != nil {
			// Failed presenter construction has already released its claim.
			if window != nil {
				sdl.DestroyWindow(window)
			}
			if windowID != 0 {
				p.session.discardWindowEvents(windowID)
			}
			err = errors.Join(err, p.session.gpuDevice.release())
		}
	}()
	if window == nil {
		return gpuFailure("create presentation window", sdl.GetError())
	}
	if windowID == 0 {
		return gpuFailure("get presentation window ID", sdl.GetError())
	}
	presenter, err := present(gpu, window)
	if err != nil {
		return err
	}
	p.window, p.windowID = window, windowID
	p.gpu = &platformGPUBackend{session: p.session, presenter: presenter}
	return nil
}

func (b *platformGPUBackend) drawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (FrameResult, error) {
	if err := b.ready(); err != nil {
		return FrameResult{}, err
	}
	frame, err := b.presenter.presentResponsive(clear, commands, capture)
	if err != nil {
		return FrameResult{}, b.finish(err)
	}
	return FrameResult{Presented: frame.width != 0, Screenshot: frame.source}, nil
}

func (b *platformGPUBackend) measureText(text, fontPath string, fontSize float32) (ui.Size, error) {
	if err := b.ready(); err != nil {
		return ui.Size{}, err
	}
	size, err := b.presenter.measureLogicalText(text, fontPath, fontSize)
	return size, b.finish(err)
}

func (b *platformGPUBackend) shapeText(text, fontPath string, fontSize float32) (ui.TextGeometry, error) {
	if err := b.ready(); err != nil {
		return ui.TextGeometry{}, err
	}
	layout, err := b.presenter.shapeLogicalText(text, fontPath, fontSize)
	return layout, b.finish(err)
}

func (b *platformGPUBackend) ready() error {
	if b.session.gpuError != nil {
		return b.session.gpuError
	}
	if b.presenter == nil {
		return errors.New("sdl3 gpu: backend is closed")
	}
	return nil
}

func (b *platformGPUBackend) finish(err error) error {
	if err != nil && (b.presenter.paint == nil || errors.Is(err, ErrGPUDeviceFailed)) {
		// Mark all siblings unusable before closing this presenter. Their
		// claims must still be released before tearing down the device and ABI.
		return errors.Join(b.session.failGPU(err), b.close())
	}
	return err
}

func (b *platformGPUBackend) close() error {
	if b.presenter == nil {
		return nil
	}
	b.presenter.close()
	b.presenter = nil
	return b.session.gpuDevice.release()
}
