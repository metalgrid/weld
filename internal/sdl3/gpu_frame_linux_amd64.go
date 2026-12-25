package sdl3

import (
	"errors"
	"image"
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
	record          func(*sdl.GPUCommandBuffer, *sdl.GPUGraphicsPipeline, *sdl.GPUTexture, *sdl.GPUTransferBuffer) error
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
		acquire: sdl.AcquireGPUCommandBuffer, record: a.recordRoundedCommands, cancel: a.cancel,
		submit: a.submit, wait: a.wait, releaseFence: a.releaseFence,
		mapTransfer: sdl.MapGPUTransferBuffer, unmapTransfer: sdl.UnmapGPUTransferBuffer,
		lastError: sdl.GetError,
	}
}

func (a *gpuABI) recordRoundedCommands(cmd *sdl.GPUCommandBuffer, pipeline *sdl.GPUGraphicsPipeline, target *sdl.GPUTexture, transfer *sdl.GPUTransferBuffer) error {
	pass := sdl.BeginGPURenderPass(cmd, []sdl.GPUColorTargetInfo{{
		Texture:    target,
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

	copyPass := sdl.BeginGPUCopyPass(cmd)
	if copyPass == nil {
		return gpuFailure("begin texture download pass", sdl.GetError())
	}
	a.download(copyPass,
		new(sdl.GPUTextureRegion{Texture: target, W: probeWidth, H: probeHeight, D: 1}),
		new(sdl.GPUTextureTransferInfo{TransferBuffer: transfer, PixelsPerRow: probeWidth, RowsPerLayer: probeHeight}),
	)
	sdl.EndGPUCopyPass(copyPass)
	return nil
}

func (api gpuFrameAPI) render(device *sdl.GPUDevice, pipeline *sdl.GPUGraphicsPipeline) (_ *image.RGBA, err error) {
	target := api.createTexture(device, new(sdl.GPUTextureCreateInfo{
		Type:              sdl.GPUTextureType2D,
		Format:            probeFormat,
		Usage:             sdl.GPUTextureUsageColorTarget,
		Width:             probeWidth,
		Height:            probeHeight,
		LayerCountOrDepth: 1,
		NumLevels:         1,
	}))
	if target == nil {
		return nil, gpuFailure("create offscreen RGBA8 target", api.lastError())
	}
	defer api.releaseTexture(device, target)

	transfer := api.createTransfer(device, new(sdl.GPUTransferBufferCreateInfo{
		Usage: sdl.GPUTransferBufferUsageDownload,
		Size:  probeBytes,
	}))
	if transfer == nil {
		return nil, gpuFailure("create readback transfer buffer", api.lastError())
	}
	defer api.releaseTransfer(device, transfer)

	cmd := api.acquire(device)
	if cmd == nil {
		return nil, gpuFailure("acquire offscreen command buffer", api.lastError())
	}
	defer func() {
		if cmd != nil && !api.cancel(cmd) {
			err = errors.Join(err, gpuFailure("cancel offscreen command buffer", api.lastError()))
		}
	}()
	if err := api.record(cmd, pipeline, target, transfer); err != nil {
		return nil, err
	}

	fence := api.submit(cmd)
	cmd = nil // SDL consumes the command buffer even if submission fails.
	if fence == nil {
		return nil, gpuFailure("submit offscreen command buffer and acquire fence", api.lastError())
	}
	defer api.releaseFence(device, fence)
	if !api.wait(device, true, &fence, 1) {
		// With no successful fence wait, no pixels are valid. Return to
		// the device owner for teardown; do not map, wait again or retry.
		return nil, gpuFailure("wait for offscreen readback fence", api.lastError())
	}

	pixels := api.mapTransfer(device, transfer, false)
	if pixels == nil {
		return nil, gpuFailure("map readback transfer buffer", api.lastError())
	}
	defer api.unmapTransfer(device, transfer)
	frame := image.NewRGBA(image.Rect(0, 0, probeWidth, probeHeight))
	copy(frame.Pix, unsafe.Slice((*byte)(pixels), probeBytes))
	return frame, nil
}
