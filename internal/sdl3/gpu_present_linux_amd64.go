package sdl3

import (
	"errors"
	"fmt"
	"image"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

type gpuPresentAPI struct {
	claim        func(*sdl.GPUDevice, *sdl.Window) bool
	release      func(*sdl.GPUDevice, *sdl.Window)
	supportsMode func(*sdl.GPUDevice, *sdl.Window, sdl.GPUPresentMode) bool
	setSwapchain func(*sdl.GPUDevice, *sdl.Window, sdl.GPUSwapchainComposition, sdl.GPUPresentMode) bool
	format       func(*sdl.GPUDevice, *sdl.Window) sdl.GPUTextureFormat
	acquire      func(*sdl.GPUCommandBuffer, *sdl.Window, **sdl.GPUTexture, *uint32, *uint32) bool
	blit         func(*sdl.GPUCommandBuffer, *sdl.GPUBlitInfo)
	idle         func(*sdl.GPUDevice) bool

	mainThread   func() bool
	flags        func(*sdl.Window) sdl.WindowFlags
	logicalSize  func(*sdl.Window, *int32, *int32) bool
	drawableSize func(*sdl.Window, *int32, *int32) bool
}

// gpuPresenter borrows the Wayland window and Vulkan device and owns the
// window claim and mixed source. Call serially on the locked window thread;
// close before destroying either borrowed handle.
type gpuPresenter struct {
	api    gpuPresentAPI
	device *sdl.GPUDevice
	window *sdl.Window
	paint  *gpuPaintRenderer
}

func newGPUPresenter(abi *gpuABI, device *sdl.GPUDevice, window *sdl.Window, sourceWidth, sourceHeight int, session *Session) (*gpuPresenter, error) {
	if abi == nil || device == nil || window == nil {
		return nil, errors.New("sdl3 gpu: presenter requires an adapter, device and window")
	}
	if !sdl.IsMainThread() || sdl.GetCurrentVideoDriver() != "wayland" || sdl.GetGPUDeviceDriver(device) != "vulkan" {
		return nil, errors.New("sdl3 gpu: presenter requires Wayland and Vulkan on the SDL main thread")
	}
	if sdl.GetWindowFlags(window)&sdl.WindowResizable == 0 {
		return nil, errors.New("sdl3 gpu: presenter requires a resizable window")
	}
	p := &gpuPresenter{device: device, api: gpuPresentAPI{
		claim: sdl.ClaimWindowForGPUDevice, release: sdl.ReleaseWindowFromGPUDevice,
		supportsMode: sdl.WindowSupportsGPUPresentMode, setSwapchain: sdl.SetGPUSwapchainParameters,
		format: sdl.GetGPUSwapchainTextureFormat, acquire: sdl.WaitAndAcquireGPUSwapchainTexture,
		blit: abi.blit, idle: abi.waitIdle,
		mainThread: sdl.IsMainThread, flags: sdl.GetWindowFlags,
		logicalSize: sdl.GetWindowSize, drawableSize: sdl.GetWindowSizeInPixels,
	}}
	api := abi.frameAPI()
	if err := p.claimWindow(window, session, api.lastError); err != nil {
		return nil, err
	}
	frame, err := api.newTarget(device, sourceWidth, sourceHeight, sdl.GPUTextureUsageColorTarget|sdl.GPUTextureUsageSampler)
	if err == nil {
		p.paint, err = newGPUPaintRendererForFrame(abi, frame, session)
	}
	if err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func (p *gpuPresenter) claimWindow(window *sdl.Window, session *Session, lastError func() string) error {
	if !p.api.claim(p.device, window) {
		return gpuFailure("claim window for GPU presentation", lastError())
	}
	p.window = window
	// Prefer mailbox on the shared loop, where a stalled acquire delays every window.
	const mode = sdl.GPUPresentModeMailbox
	if session == nil || session.standalone || !p.api.supportsMode(p.device, window, mode) {
		return nil // Keep SDL's default SDR/VSYNC swapchain.
	}
	if !p.api.setSwapchain(p.device, window, sdl.GPUSwapchainCompositionSDR, mode) {
		// SDL may already have changed the swapchain. Capture the error before
		// releasing the claim; do not continue on a potentially broken swapchain.
		err := gpuFailure("configure mailbox swapchain", lastError())
		p.close()
		return err
	}
	return nil
}

func (p *gpuPresenter) close() {
	if p.paint != nil {
		p.paint.close()
		p.paint = nil
	}
	if p.window != nil {
		p.api.release(p.device, p.window)
		p.window = nil
	}
}

// gpuPresentation describes a successful presentation. A zero value without
// error is a skipped frame. Source is optional and is never compositor output.
type gpuPresentation struct {
	width, height uint32
	format        sdl.GPUTextureFormat
	source        *image.RGBA
}

// present paints at 1× into an opaque source, then scales that fixed target to
// the acquired drawable pixels. Only a requested source screenshot downloads
// pixels. Callers must pump events; SDL handles the swapchain on resize.
func (p *gpuPresenter) present(commands []ui.PaintCommand, screenshot bool) (gpuPresentation, error) {
	if p.paint == nil {
		return gpuPresentation{}, errors.New("sdl3 gpu: presenter is closed")
	}
	draws, err := p.paint.prepare(commands)
	if err != nil {
		return gpuPresentation{}, err
	}
	images, err := p.paint.bitmapFrame(draws)
	if err != nil {
		return gpuPresentation{}, err
	}
	return p.presentPrepared(sdl.FColor{A: 1}, draws, images, screenshot, false)
}

// presentResponsive interprets commands in current logical window coordinates
// and paints a drawable-sized source. Use it instead of present on a responsive
// instance. The clear color must be opaque. The caller pumps events and can
// try again after a skipped frame.
func (p *gpuPresenter) presentResponsive(clear ui.Color, commands []ui.PaintCommand, screenshot bool) (gpuPresentation, error) {
	paint := p.paint
	if paint == nil {
		return gpuPresentation{}, errors.New("sdl3 gpu: presenter is closed")
	}
	if clear.A != 255 {
		return gpuPresentation{}, errors.New("sdl3 gpu: clear color must be opaque")
	}
	scale, err := p.windowScale()
	if err != nil || scale.physical == (image.Point{}) {
		return gpuPresentation{}, err
	}

	prep := &paint.preparation
	if prep.inUse || paint.painting {
		return gpuPresentation{}, errors.New("sdl3 gpu: paint is already in use")
	}
	prep.inUse = true
	// Keep the borrowed CPU draws until presentation returns, including
	// resize, recording and the existing submission/fence cleanup path.
	defer prep.reset()
	if err := prep.prepare(commands, uint32(scale.physical.X), uint32(scale.physical.Y), &scale); err != nil {
		return gpuPresentation{}, err
	}
	images, err := paint.bitmapFrame(prep.draws)
	if err != nil {
		return gpuPresentation{}, err
	}
	if err := p.resizeTarget(scale.physical); err != nil {
		return gpuPresentation{}, err
	}
	return p.presentPrepared(sdlColor(clear), prep.draws, images, screenshot, true)
}

// measureLogicalText uses the drawable scale, optionally shared for one layout,
// not the last target's size. It returns unrounded logical dimensions for the
// same rasterized size as responsive paint, without submitting a frame.
func (p *gpuPresenter) measureLogicalText(text, fontPath string, fontSize float32, snapshot *gpuPaintScale) (ui.Size, error) {
	scale, pixels, err := p.logicalTextScale(fontSize, snapshot)
	if err != nil {
		return ui.Size{}, err
	}
	size, err := p.paint.measureText(text, fontPath, pixels)
	if err != nil {
		return ui.Size{}, err
	}
	return scale.toLogicalSize(size), nil
}

func (p *gpuPresenter) shapeLogicalText(text, fontPath string, fontSize float32, snapshot *gpuPaintScale) (ui.TextGeometry, error) {
	scale, pixels, err := p.logicalTextScale(fontSize, snapshot)
	if err != nil {
		return ui.TextGeometry{}, err
	}
	if len(text) > gpuAtlasMaxUTF8 {
		return ui.TextGeometry{}, fmt.Errorf("sdl3 gpu: text layout exceeds %d bytes: %w", gpuAtlasMaxUTF8, ui.ErrTextShapeUnsupported)
	}
	font, err := p.paint.textFont(text, fontPath, pixels)
	if err != nil {
		return ui.TextGeometry{}, err
	}
	layout, err := shapeTextPixels(font, text)
	if err != nil {
		return ui.TextGeometry{}, err
	}
	layout.Size = scale.toLogicalSize(layout.Size)
	toLogicalRect := func(rect ui.Rect) ui.Rect {
		origin := scale.toLogicalSize(ui.Size{Width: rect.X, Height: rect.Y})
		size := scale.toLogicalSize(ui.Size{Width: rect.Width, Height: rect.Height})
		return ui.Rect{X: origin.Width, Y: origin.Height, Width: size.Width, Height: size.Height}
	}
	for i := range layout.Clusters {
		layout.Clusters[i].Bounds = toLogicalRect(layout.Clusters[i].Bounds)
	}
	layout.EndCaret = toLogicalRect(layout.EndCaret)
	return layout, nil
}

func (p *gpuPresenter) logicalTextScale(fontSize float32, snapshot *gpuPaintScale) (gpuPaintScale, float32, error) {
	if p.paint == nil {
		return gpuPaintScale{}, 0, errors.New("sdl3 gpu: presenter is closed")
	}
	scale, err := p.queryWindowScale(snapshot)
	if err != nil {
		return gpuPaintScale{}, 0, err
	}
	if scale.physical == (image.Point{}) {
		return gpuPaintScale{}, 0, errors.New("sdl3 gpu: cannot get text metrics without a drawable viewport")
	}
	pixels, err := scale.fontPixels(fontSize)
	if err != nil {
		return gpuPaintScale{}, 0, fmt.Errorf("sdl3 gpu: %w", err)
	}
	return scale, pixels, nil
}

func (p *gpuPresenter) windowScale() (gpuPaintScale, error) {
	return p.queryWindowScale(nil)
}

// queryWindowScale fills a layout snapshot only after validating a drawable.
// Callers without a snapshot always query the current viewport.
func (p *gpuPresenter) queryWindowScale(snapshot *gpuPaintScale) (gpuPaintScale, error) {
	if !p.api.mainThread() {
		return gpuPaintScale{}, errors.New("sdl3 gpu: responsive presentation requires the SDL main thread")
	}
	if snapshot != nil && snapshot.physical != (image.Point{}) {
		return *snapshot, nil
	}
	if p.api.flags(p.window)&sdl.WindowMinimized != 0 {
		return gpuPaintScale{}, nil
	}
	var w, h, dw, dh int32
	lastError := p.paint.frame.api.lastError
	if !p.api.logicalSize(p.window, &w, &h) {
		return gpuPaintScale{}, gpuFailure("query logical window size", lastError())
	}
	if !p.api.drawableSize(p.window, &dw, &dh) {
		return gpuPaintScale{}, gpuFailure("query window pixel size", lastError())
	}
	if w < 0 || h < 0 || dw < 0 || dh < 0 {
		return gpuPaintScale{}, fmt.Errorf("sdl3 gpu: negative window dimensions: logical %dx%d, drawable %dx%d", w, h, dw, dh)
	}
	if w == 0 || h == 0 || dw == 0 || dh == 0 {
		return gpuPaintScale{}, nil
	}
	if int64(float32(w)) != int64(w) || int64(float32(h)) != int64(h) {
		return gpuPaintScale{}, fmt.Errorf("sdl3 gpu: logical window dimensions %dx%d cannot be represented exactly", w, h)
	}
	scale, err := newGPUPaintScale(ui.Size{Width: float32(w), Height: float32(h)}, image.Pt(int(dw), int(dh)))
	if err == nil && snapshot != nil {
		*snapshot = scale
	}
	return scale, err
}

func (p *gpuPresenter) resizeTarget(size image.Point) error {
	old := p.paint.frame
	if size.X == int(old.width) && size.Y == int(old.height) {
		return nil
	}
	frame, err := old.api.newTarget(old.device, size.X, size.Y, sdl.GPUTextureUsageColorTarget|sdl.GPUTextureUsageSampler)
	if err != nil {
		return err
	}
	// Presentation waits for the previous frame before returning. Replace
	// only the framebuffer and its lazy transfer, not the paint resources.
	p.paint.frame = frame
	old.close()
	return nil
}

func (p *gpuPresenter) presentPrepared(clear sdl.FColor, draws []gpuPaintDraw, images bitmapFrame, screenshot, nativeSize bool) (gpuPresentation, error) {
	result, err := p.presentValidated(clear, draws, images, screenshot, nativeSize)
	if errors.Is(err, errBitmapTexture) || errors.Is(err, errApplicationFont) {
		return gpuPresentation{}, err
	}
	if err != nil {
		// Other errors after pre-validation are terminal, including preparation
		// failures before submission, such as exhausting the expanded atlas
		// vertex budget. The owner invalidates the device for all presenters.
		p.close()
		return gpuPresentation{}, err
	}
	return result, nil
}

func (p *gpuPresenter) presentValidated(clear sdl.FColor, draws []gpuPaintDraw, images bitmapFrame, screenshot, nativeSize bool) (result gpuPresentation, err error) {
	frame := p.paint.frame
	if screenshot {
		if err := frame.ensureTransfer(); err != nil {
			return result, err
		}
	}
	err = p.paint.withPaint(draws, images, clear, func(record func(*sdl.GPUCommandBuffer) error) error {
		var submitErr error
		result, submitErr = p.submitFrame(frame, nativeSize, func(cmd *sdl.GPUCommandBuffer) error {
			if err := record(cmd); err != nil {
				return err
			}
			if screenshot {
				return p.paint.abi.recordDownload(cmd, frame)
			}
			return nil
		})
		return submitErr
	})
	if err == nil && screenshot && result.width != 0 {
		result.source, err = frame.readPixels()
	}
	return result, err
}

func (p *gpuPresenter) submitFrame(frame *gpuFrame, nativeSize bool, record func(*sdl.GPUCommandBuffer) error) (_ gpuPresentation, err error) {
	api := frame.api
	cmd := api.acquire(p.device)
	if cmd == nil {
		return gpuPresentation{}, gpuFailure("acquire presentation command buffer", api.lastError())
	}
	defer func() {
		if cmd != nil && !api.cancel(cmd) {
			err = errors.Join(err, gpuFailure("cancel presentation command buffer", api.lastError()))
		}
	}()
	// Do fallible paint and screenshot recording before acquisition, while
	// cancellation is still legal. Both passes have ended before the blit.
	if err := record(cmd); err != nil {
		return gpuPresentation{}, err
	}
	var texture *sdl.GPUTexture
	var result gpuPresentation
	ok := p.api.acquire(cmd, p.window, &texture, &result.width, &result.height)
	var acquireErr error
	if !ok {
		acquireErr = gpuFailure("acquire swapchain texture", api.lastError())
	}
	if texture == nil {
		return gpuPresentation{}, acquireErr // A successful nil is a skip.
	}

	// Even an inconsistent result with a nonnil texture must be submitted.
	// SDL owns the texture and ties it to this command buffer.
	result.format = p.api.format(p.device, p.window)
	if acquireErr == nil && (result.width == 0 || result.height == 0 || result.format == sdl.GPUTextureFormatInvalid) {
		acquireErr = fmt.Errorf("sdl3 gpu: unusable acquired swapchain: %dx%d, format %d", result.width, result.height, result.format)
	}
	stale := nativeSize && (result.width != frame.width || result.height != frame.height)
	if acquireErr == nil {
		// Fully initialize the acquired texture even if the drawable resized
		// after preparation. In that case the scaled opaque frame is a fallback.
		p.api.blit(cmd, new(sdl.GPUBlitInfo{
			Source:      sdl.GPUBlitRegion{Texture: frame.target, W: frame.width, H: frame.height},
			Destination: sdl.GPUBlitRegion{Texture: texture, W: result.width, H: result.height},
			LoadOp:      sdl.GPULoadOpDontCare,
			Filter:      sdl.GPUFilterNearest,
		}))
	}
	fence := api.submit(cmd) // Acquiring a texture makes submission present it.
	cmd = nil                // Submission consumes the command buffer even on failure.
	if err := p.waitForPaint(api, fence); err != nil || acquireErr != nil {
		return gpuPresentation{}, errors.Join(acquireErr, err)
	}
	if stale {
		// The fallback is not a native-size frame; retry with a fresh query
		// rather than returning success or exposing the source screenshot.
		return gpuPresentation{}, nil
	}
	return result, nil
}

func (p *gpuPresenter) waitForPaint(api gpuFrameAPI, fence *sdl.GPUFence) error {
	var err error
	if fence == nil {
		err = gpuFailure("submit presentation and acquire fence", api.lastError())
	} else {
		defer api.releaseFence(p.device, fence)
		if api.wait(p.device, true, &fence, 1) {
			return nil
		}
		err = gpuFailure("wait for presentation fence", api.lastError())
	}
	// The submission might have reached the GPU. Try to drain it before
	// withPaint destroys the texts. Even if idle succeeds, do not retry or
	// expose a screenshot; if idle fails, only terminal teardown remains.
	if !p.api.idle(p.device) {
		err = errors.Join(err, gpuFailure("drain GPU after presentation failure", api.lastError()))
	}
	return err
}
