package sdl3

import (
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// gpuFrameAPI lets readback lifetime and failure paths be tested without a
// GPU. Its native implementation is used only on the probe's locked thread.
type gpuFrameAPI struct {
	createTexture   func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture
	releaseTexture  func(*sdl.GPUDevice, *sdl.GPUTexture)
	createTransfer  func(*sdl.GPUDevice, *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer
	releaseTransfer func(*sdl.GPUDevice, *sdl.GPUTransferBuffer)
	acquire         func(*sdl.GPUDevice) *sdl.GPUCommandBuffer
	cancel          func(*sdl.GPUCommandBuffer) bool
	submit          func(*sdl.GPUCommandBuffer) *sdl.GPUFence
	wait            func(*sdl.GPUDevice, bool, **sdl.GPUFence, uint32) bool
	releaseFence    func(*sdl.GPUDevice, *sdl.GPUFence)
	mapTransfer     func(*sdl.GPUDevice, *sdl.GPUTransferBuffer, bool) unsafe.Pointer
	unmapTransfer   func(*sdl.GPUDevice, *sdl.GPUTransferBuffer)
	lastError       func() string
}

func (a *gpuABI) frameAPI() gpuFrameAPI {
	return gpuFrameAPI{
		createTexture: sdl.CreateGPUTexture, releaseTexture: sdl.ReleaseGPUTexture,
		createTransfer: sdl.CreateGPUTransferBuffer, releaseTransfer: sdl.ReleaseGPUTransferBuffer,
		acquire: sdl.AcquireGPUCommandBuffer, cancel: a.cancel,
		submit: a.submit, wait: a.wait, releaseFence: a.releaseFence,
		mapTransfer: sdl.MapGPUTransferBuffer, unmapTransfer: sdl.UnmapGPUTransferBuffer,
		lastError: sdl.GetError,
	}
}

func (a *gpuABI) renderRoundedProbe(device *sdl.GPUDevice, pipeline *sdl.GPUGraphicsPipeline) (*image.RGBA, error) {
	frame, err := a.frameAPI().newFrame(device, probeWidth, probeHeight)
	if err != nil {
		return nil, err
	}
	defer frame.close()
	return frame.render(func(cmd *sdl.GPUCommandBuffer) error {
		return a.recordRoundedCommands(cmd, pipeline, frame)
	})
}

func (a *gpuABI) recordRoundedCommands(cmd *sdl.GPUCommandBuffer, pipeline *sdl.GPUGraphicsPipeline, frame *gpuFrame) error {
	pass := sdl.BeginGPURenderPass(cmd, []sdl.GPUColorTargetInfo{{
		Texture:    frame.target,
		ClearColor: sdl.FColor{R: 12.0 / 255, G: 20.0 / 255, B: 36.0 / 255, A: 1},
		LoadOp:     sdl.GPULoadOpClear,
		StoreOp:    sdl.GPUStoreOpStore,
	}}, nil)
	if pass == nil {
		return gpuFailure("begin offscreen render pass", sdl.GetError())
	}
	sdl.BindGPUGraphicsPipeline(pass, pipeline)
	sdl.DrawGPUPrimitives(pass, 3, 1, 0, 0)
	sdl.EndGPURenderPass(pass)

	return a.recordDownload(cmd, frame)
}

func (a *gpuABI) recordDownload(cmd *sdl.GPUCommandBuffer, frame *gpuFrame) error {
	copyPass := sdl.BeginGPUCopyPass(cmd)
	if copyPass == nil {
		return gpuFailure("begin texture download pass", sdl.GetError())
	}
	a.download(copyPass,
		new(sdl.GPUTextureRegion{Texture: frame.target, W: frame.width, H: frame.height, D: 1}),
		new(sdl.GPUTextureTransferInfo{TransferBuffer: frame.transfer, PixelsPerRow: frame.width, RowsPerLayer: frame.height}),
	)
	sdl.EndGPUCopyPass(copyPass)
	return nil
}

// gpuFrame owns a fixed-size RGBA8 target and an optional download buffer.
type gpuFrame struct {
	api                 gpuFrameAPI
	device              *sdl.GPUDevice
	target              *sdl.GPUTexture
	transfer            *sdl.GPUTransferBuffer
	width, height, size uint32
}

func (api gpuFrameAPI) newFrame(device *sdl.GPUDevice, width, height int) (*gpuFrame, error) {
	frame, err := api.newTarget(device, width, height, sdl.GPUTextureUsageColorTarget)
	if err != nil {
		return nil, err
	}
	if err := frame.ensureTransfer(); err != nil {
		frame.close()
		return nil, err
	}
	return frame, nil
}

func (api gpuFrameAPI) newTarget(device *sdl.GPUDevice, width, height int, usage sdl.GPUTextureUsageFlags) (*gpuFrame, error) {
	// SDL's transfer size is uint32 and scissor coordinates are int32.
	if width <= 0 || height <= 0 || width > math.MaxInt32 || height > math.MaxInt32 ||
		uint64(width)*uint64(height)*4 > math.MaxUint32 {
		return nil, fmt.Errorf("sdl3 gpu: invalid RGBA8 target dimensions %dx%d", width, height)
	}
	frame := &gpuFrame{api: api, device: device, width: uint32(width), height: uint32(height), size: uint32(width * height * 4)}
	frame.target = api.createTexture(device, new(sdl.GPUTextureCreateInfo{
		Type:              sdl.GPUTextureType2D,
		Format:            probeFormat,
		Usage:             usage,
		Width:             frame.width,
		Height:            frame.height,
		LayerCountOrDepth: 1,
		NumLevels:         1,
	}))
	if frame.target == nil {
		return nil, gpuFailure("create offscreen RGBA8 target", api.lastError())
	}
	return frame, nil
}

func (f *gpuFrame) ensureTransfer() error {
	if f.transfer == nil {
		f.transfer = f.api.createTransfer(f.device, new(sdl.GPUTransferBufferCreateInfo{
			Usage: sdl.GPUTransferBufferUsageDownload,
			Size:  f.size,
		}))
		if f.transfer == nil {
			return gpuFailure("create readback transfer buffer", f.api.lastError())
		}
	}
	return nil
}

func (f *gpuFrame) close() {
	if f.transfer != nil {
		f.api.releaseTransfer(f.device, f.transfer)
		f.transfer = nil
	}
	if f.target != nil {
		f.api.releaseTexture(f.device, f.target)
		f.target = nil
	}
}

// renderPaint wraps pass recording in the offscreen-only upload, clear, and
// download sequence. Draw recording itself does not depend on the target.
func (f *gpuFrame) renderPaint(abi *gpuABI, upload func(*sdl.GPUCommandBuffer) error, draw func(*sdl.GPUCommandBuffer, *sdl.GPURenderPass)) (*image.RGBA, error) {
	return f.render(func(cmd *sdl.GPUCommandBuffer) error {
		if err := f.recordPaint(cmd, sdl.FColor{}, upload, draw); err != nil {
			return err
		}
		return abi.recordDownload(cmd, f)
	})
}

func (f *gpuFrame) recordPaint(cmd *sdl.GPUCommandBuffer, clear sdl.FColor, upload func(*sdl.GPUCommandBuffer) error, draw func(*sdl.GPUCommandBuffer, *sdl.GPURenderPass)) error {
	if upload != nil {
		if err := upload(cmd); err != nil {
			return err
		}
	}
	pass := sdl.BeginGPURenderPass(cmd, []sdl.GPUColorTargetInfo{{
		Texture:    f.target,
		ClearColor: clear,
		LoadOp:     sdl.GPULoadOpClear,
		StoreOp:    sdl.GPUStoreOpStore,
	}}, nil)
	if pass == nil {
		return gpuFailure("begin offscreen paint pass", sdl.GetError())
	}
	draw(cmd, pass)
	sdl.EndGPURenderPass(pass)
	return nil
}

func (f *gpuFrame) render(record func(*sdl.GPUCommandBuffer) error) (_ *image.RGBA, err error) {
	api, device := f.api, f.device
	cmd := api.acquire(device)
	if cmd == nil {
		return nil, gpuFailure("acquire offscreen command buffer", api.lastError())
	}
	defer func() {
		if cmd != nil && !api.cancel(cmd) {
			err = errors.Join(err, gpuFailure("cancel offscreen command buffer", api.lastError()))
		}
	}()
	if err := record(cmd); err != nil {
		return nil, err
	}

	fence := api.submit(cmd)
	cmd = nil // SDL consumes the command buffer even if submission fails.
	if fence == nil {
		return nil, gpuFailure("submit offscreen command buffer and acquire fence", api.lastError())
	}
	defer api.releaseFence(device, fence)
	if !api.wait(device, true, &fence, 1) {
		// A failed fence wait leaves the pixels unverified. Return to the
		// device owner for teardown; do not map, wait again or retry.
		return nil, gpuFailure("wait for offscreen readback fence", api.lastError())
	}

	return f.readPixels()
}

// readPixels is only valid after the download has completed.
func (f *gpuFrame) readPixels() (*image.RGBA, error) {
	api, device := f.api, f.device
	pixels := api.mapTransfer(device, f.transfer, false)
	if pixels == nil {
		return nil, gpuFailure("map readback transfer buffer", api.lastError())
	}
	defer api.unmapTransfer(device, f.transfer)
	frame := image.NewRGBA(image.Rect(0, 0, int(f.width), int(f.height)))
	copy(frame.Pix, unsafe.Slice((*byte)(pixels), f.size))
	return frame, nil
}
