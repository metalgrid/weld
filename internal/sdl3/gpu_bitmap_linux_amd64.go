package sdl3

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

//go:embed shaders/bitmap.frag.spv
var gpuBitmapFragment []byte

// gpuBitmapUniform matches the fragment shader's two std140 vec4s.
type gpuBitmapUniform struct {
	bounds gpuRectBounds
	source [4]float32
}

func newGPUBitmapUniform(bounds gpuRectBounds, source image.Rectangle) gpuBitmapUniform {
	return gpuBitmapUniform{
		bounds: bounds,
		source: [4]float32{float32(source.Min.X), float32(source.Min.Y), float32(source.Max.X), float32(source.Max.Y)},
	}
}

// gpuBitmapPipeline owns the draw pipeline and its samplers, not the textures.
type gpuBitmapPipeline struct {
	device          *sdl.GPUDevice
	pipeline        *sdl.GPUGraphicsPipeline
	nearest, linear *sdl.GPUSampler
}

func newGPUBitmapPipeline(device *sdl.GPUDevice) (_ *gpuBitmapPipeline, err error) {
	p := &gpuBitmapPipeline{device: device}
	defer func() {
		if err != nil {
			p.close()
		}
	}()
	p.pipeline, err = newGPUBitmapGraphicsPipeline(device)
	if err != nil {
		return nil, err
	}
	p.nearest = p.newSampler(sdl.GPUFilterNearest)
	if p.nearest == nil {
		return nil, gpuFailure("create nearest bitmap sampler", sdl.GetError())
	}
	p.linear = p.newSampler(sdl.GPUFilterLinear)
	if p.linear == nil {
		return nil, gpuFailure("create linear bitmap sampler", sdl.GetError())
	}
	return p, nil
}

func newGPUBitmapGraphicsPipeline(device *sdl.GPUDevice) (*sdl.GPUGraphicsPipeline, error) {
	vertex, err := newOffscreenShader(device, probeVertex, sdl.GPUShaderStageVertex, "offscreen vertex", 0, 0)
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, vertex)
	fragment, err := newOffscreenShader(device, gpuBitmapFragment, sdl.GPUShaderStageFragment, "bitmap fragment", 1, 1)
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, fragment)
	pipeline := sdl.CreateGPUGraphicsPipeline(device, new(sdl.GPUGraphicsPipelineCreateInfo{
		VertexShader:    vertex,
		FragmentShader:  fragment,
		PrimitiveType:   sdl.GPUPrimitiveTypeTrianglelist,
		RasterizerState: sdl.GPURasterizerState{EnableDepthClip: true},
		TargetInfo: sdl.GPUGraphicsPipelineTargetInfo{
			ColorTargetDescriptions: new(sdl.GPUColorTargetDescription{Format: probeFormat, BlendState: gpuBitmapBlendState()}),
			NumColorTargets:         1,
		},
	}))
	if pipeline == nil {
		return nil, gpuFailure("create bitmap graphics pipeline", sdl.GetError())
	}
	return pipeline, nil
}

func gpuBitmapBlendState() sdl.GPUColorTargetBlendState {
	blend := gpuPaintBlendState()
	blend.SrcColorBlendFactor = sdl.GPUBlendFactorOne
	return blend
}

func (p *gpuBitmapPipeline) newSampler(filter sdl.GPUFilter) *sdl.GPUSampler {
	return sdl.CreateGPUSampler(p.device, new(sdl.GPUSamplerCreateInfo{
		MinFilter:    filter,
		MagFilter:    filter,
		MipmapMode:   sdl.GPUSamplerMipmapModeNearest,
		AddressModeU: sdl.GPUSamplerAddressModeClampToEdge,
		AddressModeV: sdl.GPUSamplerAddressModeClampToEdge,
		AddressModeW: sdl.GPUSamplerAddressModeClampToEdge,
	}))
}

func (p *gpuBitmapPipeline) close() {
	if p == nil {
		return
	}
	if p.linear != nil {
		sdl.ReleaseGPUSampler(p.device, p.linear)
		p.linear = nil
	}
	if p.nearest != nil {
		sdl.ReleaseGPUSampler(p.device, p.nearest)
		p.nearest = nil
	}
	if p.pipeline != nil {
		sdl.ReleaseGPUGraphicsPipeline(p.device, p.pipeline)
		p.pipeline = nil
	}
}

func (p *gpuBitmapPipeline) bind(pass *sdl.GPURenderPass) {
	sdl.BindGPUGraphicsPipeline(pass, p.pipeline)
}

// draw records a prevalidated bitmap draw. Bounds are the original physical
// destination edges; scissor is the visible part and source is a nonempty
// half-open rectangle in root texture coordinates.
func (p *gpuBitmapPipeline) draw(cmd *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass, texture *sdl.GPUTexture, bounds gpuRectBounds, scissor sdl.Rect, source image.Rectangle, nearest bool) {
	if scissor.W <= 0 || scissor.H <= 0 {
		return
	}
	sampler := p.linear
	if nearest {
		sampler = p.nearest
	}
	uniform := newGPUBitmapUniform(bounds, source)
	sdl.SetGPUScissor(pass, &scissor)
	sdl.PushGPUFragmentUniformData(cmd, 0, unsafe.Pointer(&uniform), uint32(unsafe.Sizeof(uniform)))
	sdl.BindGPUFragmentSamplers(pass, 0, new(sdl.GPUTextureSamplerBinding{Texture: texture, Sampler: sampler}), 1)
	sdl.DrawGPUPrimitives(pass, 3, 1, 0, 0)
}

// A rejected texture size need not invalidate other windows on the device.
var errBitmapTexture = errors.New("sdl3 gpu: cannot allocate image texture")

// uploadGPUBitmap submits a private copy command and waits for completion.
// The input is tightly packed, premultiplied RGBA8. Call only on cache misses,
// on the device's owning thread. The caller owns a returned texture.
func uploadGPUBitmap(abi *gpuABI, device *sdl.GPUDevice, width, height int, rgba []byte) (*sdl.GPUTexture, error) {
	api := gpuBitmapUploadAPI{
		gpuFrameAPI: abi.frameAPI(),
		begin:       sdl.BeginGPUCopyPass,
		copy:        sdl.UploadToGPUTexture,
		end:         sdl.EndGPUCopyPass,
	}
	return api.upload(device, width, height, rgba)
}

type gpuBitmapUploadAPI struct {
	gpuFrameAPI
	begin func(*sdl.GPUCommandBuffer) *sdl.GPUCopyPass
	copy  func(*sdl.GPUCopyPass, *sdl.GPUTextureTransferInfo, *sdl.GPUTextureRegion, bool)
	end   func(*sdl.GPUCopyPass)
}

func (api gpuBitmapUploadAPI) upload(device *sdl.GPUDevice, width, height int, rgba []byte) (_ *sdl.GPUTexture, err error) {
	if width <= 0 || height <= 0 || width > math.MaxInt32 || height > math.MaxInt32 ||
		uint64(width)*uint64(height)*4 > math.MaxUint32 {
		return nil, fmt.Errorf("sdl3 gpu: invalid RGBA bitmap dimensions %dx%d", width, height)
	}
	size := width * height * 4
	if len(rgba) != size {
		return nil, fmt.Errorf("sdl3 gpu: RGBA bitmap data has %d bytes; expected %d for %dx%d", len(rgba), size, width, height)
	}
	w, h := uint32(width), uint32(height)
	texture := api.createTexture(device, new(sdl.GPUTextureCreateInfo{
		Type:              sdl.GPUTextureType2D,
		Format:            probeFormat,
		Usage:             sdl.GPUTextureUsageSampler,
		Width:             w,
		Height:            h,
		LayerCountOrDepth: 1,
		NumLevels:         1,
	}))
	if texture == nil {
		failure := gpuFailure("create RGBA bitmap texture", api.lastError())
		if errors.Is(failure, ErrGPUDeviceFailed) {
			return nil, failure
		}
		return nil, fmt.Errorf("%w (%dx%d): %w", errBitmapTexture, width, height, failure)
	}
	// SDL defers destruction of textures and transfer buffers until they
	// are no longer in use, including after a submission or wait failure.
	defer func() {
		if err != nil {
			api.releaseTexture(device, texture)
		}
	}()
	transfer := api.createTransfer(device, new(sdl.GPUTransferBufferCreateInfo{
		Usage: sdl.GPUTransferBufferUsageUpload,
		Size:  uint32(size),
	}))
	if transfer == nil {
		return nil, gpuFailure("create bitmap upload buffer", api.lastError())
	}
	defer api.releaseTransfer(device, transfer)
	mapped := api.mapTransfer(device, transfer, false)
	if mapped == nil {
		return nil, gpuFailure("map bitmap upload buffer", api.lastError())
	}
	copy(unsafe.Slice((*byte)(mapped), size), rgba)
	api.unmapTransfer(device, transfer)

	cmd := api.acquire(device)
	if cmd == nil {
		return nil, gpuFailure("acquire bitmap upload command buffer", api.lastError())
	}
	pass := api.begin(cmd)
	if pass == nil {
		err := gpuFailure("begin bitmap upload pass", api.lastError())
		if !api.cancel(cmd) {
			err = errors.Join(err, gpuFailure("cancel bitmap upload command buffer", api.lastError()))
		}
		return nil, err
	}
	api.copy(pass, new(sdl.GPUTextureTransferInfo{TransferBuffer: transfer, PixelsPerRow: w, RowsPerLayer: h}),
		new(sdl.GPUTextureRegion{Texture: texture, W: w, H: h, D: 1}), false)
	api.end(pass)
	fence := api.submit(cmd) // SDL consumes the command buffer even on failure.
	if fence == nil {
		return nil, gpuFailure("submit bitmap upload command buffer and acquire fence", api.lastError())
	}
	defer api.releaseFence(device, fence)
	if !api.wait(device, true, &fence, 1) {
		return nil, gpuFailure("wait for bitmap upload fence", api.lastError())
	}
	return texture, nil
}
