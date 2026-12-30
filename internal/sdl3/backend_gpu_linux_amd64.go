package sdl3

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

type platformGPUBackend struct {
	session   *Session
	presenter *gpuPresenter // Holds a lease until the presenter is closed.
}

func (p *Platform) startGPU(options PlatformOptions) error {
	if video := sdl.GetCurrentVideoDriver(); video != "wayland" {
		return fmt.Errorf("sdl3 gpu: hardware presentation requires Wayland, got video driver %q", video)
	}
	if !sdl.IsMainThread() {
		return errors.New("sdl3 gpu: startup requires the SDL main thread")
	}
	return p.startGPUWindow(options, newHardwareGPU, sdl.CreateWindow, func(gpu *hardwareGPU, window *sdl.Window) (*gpuPresenter, error) {
		// The first frame sizes the source from the current drawable, not the
		// requested window dimensions, which the compositor can change.
		return newGPUPresenter(gpu.abi, gpu.device, window, 1, 1, p.session)
	})
}

// startGPUWindow owns rollback until both the window and its presenter are ready.
func (p *Platform) startGPUWindow(
	options PlatformOptions,
	open func() (*hardwareGPU, gpuDeviceInfo, error),
	create func(string, int32, int32, sdl.WindowFlags) *sdl.Window,
	present func(*hardwareGPU, *sdl.Window) (*gpuPresenter, error),
) (err error) {
	gpu, err := p.session.gpuDevice.acquire(open)
	if err != nil {
		return err
	}
	flags := options.Style.creationFlags() | sdl.WindowVulkan | sdl.WindowHighPixelDensity
	window := create(options.Title, options.Width, options.Height, flags)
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
	// Show bounded windows after applying limits but before claiming the swapchain.
	if err := options.Style.showBoundedWindow(window); err != nil {
		return err
	}
	presenter, err := present(gpu, window)
	if err != nil {
		return err
	}
	presenter.paint.imageCacheBytes = p.imageCacheBytes
	presenter.paint.preparation.fonts = p.fonts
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

// gpuLayoutText shares a drawable scale only until the layout callback ends.
type gpuLayoutText struct {
	platform *Platform
	backend  atomic.Pointer[platformGPUBackend] // Nil after the callback returns or panics.
	scale    gpuPaintScale                      // Used only on the SDL main thread.
}

func (p *Platform) withLayoutText(layout func(ui.TextMeasurer, ui.TextShaper) error) (bool, error) {
	b, ok := p.gpu.(*platformGPUBackend)
	if !ok {
		return false, nil
	}
	text := &gpuLayoutText{platform: p}
	text.backend.Store(b)
	defer text.backend.Store(nil)
	return true, layout(text.measure, text.shape)
}

func (s *gpuLayoutText) activeBackend() *platformGPUBackend {
	b := s.backend.Load()
	if b == nil || s.platform.gpu != b || s.platform.window == nil {
		return nil
	}
	return b
}

func (s *gpuLayoutText) measure(text, fontPath string, fontSize float32) (ui.Size, error) {
	if b := s.activeBackend(); b != nil {
		return b.measureTextWithScale(text, fontPath, fontSize, &s.scale)
	}
	return s.platform.MeasureText(text, fontPath, fontSize)
}

func (s *gpuLayoutText) shape(text, fontPath string, fontSize float32) (ui.TextGeometry, error) {
	if b := s.activeBackend(); b != nil {
		if err := validateShapeText(text); err != nil {
			return ui.TextGeometry{}, err
		}
		return b.shapeTextWithScale(text, fontPath, fontSize, &s.scale)
	}
	return s.platform.ShapeText(text, fontPath, fontSize)
}

func (b *platformGPUBackend) measureText(text, fontPath string, fontSize float32) (ui.Size, error) {
	return b.measureTextWithScale(text, fontPath, fontSize, nil)
}

func (b *platformGPUBackend) measureTextWithScale(text, fontPath string, fontSize float32, scale *gpuPaintScale) (ui.Size, error) {
	if err := b.ready(); err != nil {
		return ui.Size{}, err
	}
	size, err := b.presenter.measureLogicalText(text, fontPath, fontSize, scale)
	return size, b.finish(err)
}

func (b *platformGPUBackend) shapeText(text, fontPath string, fontSize float32) (ui.TextGeometry, error) {
	return b.shapeTextWithScale(text, fontPath, fontSize, nil)
}

func (b *platformGPUBackend) shapeTextWithScale(text, fontPath string, fontSize float32, scale *gpuPaintScale) (ui.TextGeometry, error) {
	if err := b.ready(); err != nil {
		return ui.TextGeometry{}, err
	}
	layout, err := b.presenter.shapeLogicalText(text, fontPath, fontSize, scale)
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
