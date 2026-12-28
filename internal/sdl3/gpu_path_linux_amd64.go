package sdl3

import (
	_ "embed"
	"fmt"
	"math/bits"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

//go:embed shaders/path.frag.spv
var gpuPathFragment []byte

const (
	gpuPathMaxVec4    = 1 << 20
	gpuPathBandHeight = 8
	gpuPathVec4Bytes  = int(unsafe.Sizeof([4]float32{}))
)

// gpuPathUniform matches the fragment shader's std140 block.
type gpuPathUniform struct {
	premul  [4]float32
	base    uint32
	clipY   int32
	evenOdd uint32
	_       uint32
}

func newGPUPathUniform(clipY int32, color ui.Color, base uint32, evenOdd bool) gpuPathUniform {
	u := gpuPathUniform{premul: gpuStraightRGBA(color), base: base, clipY: clipY}
	for i := range 3 {
		u.premul[i] *= u.premul[3]
	}
	if evenOdd {
		u.evenOdd = 1
	}
	return u
}

// gpuPathPipeline owns one reusable storage/transfer pair and a staging slice.
// The caller must fence each submitted frame before reusing the pair.
type gpuPathPipeline struct {
	device    *sdl.GPUDevice
	pipeline  *sdl.GPUGraphicsPipeline
	api       gpuPathBufferAPI
	data      [][4]float32
	storage   *sdl.GPUBuffer
	transfer  *sdl.GPUTransferBuffer
	capacity  int // vec4 records in each GPU buffer
	uploadCmd *sdl.GPUCommandBuffer
}

type gpuPathBufferAPI struct {
	createBuffer    func(*sdl.GPUDevice, *sdl.GPUBufferCreateInfo) *sdl.GPUBuffer
	createTransfer  func(*sdl.GPUDevice, *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer
	releaseBuffer   func(*sdl.GPUDevice, *sdl.GPUBuffer)
	releaseTransfer func(*sdl.GPUDevice, *sdl.GPUTransferBuffer)
	mapTransfer     func(*sdl.GPUDevice, *sdl.GPUTransferBuffer, bool) unsafe.Pointer
	unmapTransfer   func(*sdl.GPUDevice, *sdl.GPUTransferBuffer)
	begin           func(*sdl.GPUCommandBuffer) *sdl.GPUCopyPass
	copy            func(*sdl.GPUCopyPass, *sdl.GPUTransferBufferLocation, *sdl.GPUBufferRegion, bool)
	end             func(*sdl.GPUCopyPass)
	lastError       func() string
}

func newGPUPathPipeline(device *sdl.GPUDevice) (*gpuPathPipeline, error) {
	vertex, err := newOffscreenShader(device, probeVertex, sdl.GPUShaderStageVertex, "offscreen vertex", 0, 0)
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, vertex)

	code := gpuPathFragment
	if len(code) < 20 || len(code)%4 != 0 {
		return nil, fmt.Errorf("sdl3 gpu: invalid embedded path fragment SPIR-V length: %d bytes", len(code))
	}
	// The shared shader helper cannot declare storage buffers. Align the
	// embedded code to words here as it does for the other SPIR-V modules.
	words := make([]uint32, len(code)/4)
	aligned := (*byte)(unsafe.Pointer(&words[0]))
	copy(unsafe.Slice(aligned, len(code)), code)
	info := sdl.GPUShaderCreateInfo{
		CodeSize:          uint64(len(code)),
		Code:              aligned,
		Format:            sdl.GPUShaderFormatSPIRV,
		Stage:             sdl.GPUShaderStageFragment,
		NumStorageBuffers: 1,
		NumUniformBuffers: 1,
	}
	info.SetEntryPoint("main")
	fragment := sdl.CreateGPUShader(device, &info)
	if fragment == nil {
		return nil, gpuFailure("create path fragment SPIR-V shader", sdl.GetError())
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
		return nil, gpuFailure("create path graphics pipeline", sdl.GetError())
	}
	return &gpuPathPipeline{device: device, pipeline: pipeline, api: gpuPathBufferAPI{
		createBuffer:    sdl.CreateGPUBuffer,
		createTransfer:  sdl.CreateGPUTransferBuffer,
		releaseBuffer:   sdl.ReleaseGPUBuffer,
		releaseTransfer: sdl.ReleaseGPUTransferBuffer,
		mapTransfer:     sdl.MapGPUTransferBuffer,
		unmapTransfer:   sdl.UnmapGPUTransferBuffer,
		begin:           sdl.BeginGPUCopyPass,
		copy:            sdl.UploadToGPUBuffer,
		end:             sdl.EndGPUCopyPass,
		lastError:       sdl.GetError,
	}}, nil
}

func (p *gpuPathPipeline) close() {
	if p == nil {
		return
	}
	p.releaseBuffers()
	p.data = nil
	p.uploadCmd = nil
	if p.pipeline != nil {
		sdl.ReleaseGPUGraphicsPipeline(p.device, p.pipeline)
		p.pipeline = nil
	}
}

func (p *gpuPathPipeline) releaseBuffers() {
	if p.transfer != nil {
		p.api.releaseTransfer(p.device, p.transfer)
		p.transfer = nil
	}
	if p.storage != nil {
		p.api.releaseBuffer(p.device, p.storage)
		p.storage = nil
	}
	p.capacity = 0
}

// stage replaces the frame data with a copy. No SDL calls or allocations are
// needed when the existing staging capacity is sufficient.
func (p *gpuPathPipeline) stage(data [][4]float32) error {
	p.uploadCmd = nil
	n := len(data)
	if n > gpuPathMaxVec4 {
		p.data = p.data[:0]
		return fmt.Errorf("sdl3 gpu: path data has %d vec4 records; limit is %d", n, gpuPathMaxVec4)
	}
	if n > cap(p.data) {
		p.data = make([][4]float32, n, 1<<bits.Len(uint(n-1)))
	} else {
		p.data = p.data[:n]
	}
	copy(p.data, data)
	return nil
}

func (p *gpuPathPipeline) growBuffers(capacity int) error {
	size := uint32(capacity * gpuPathVec4Bytes)
	storage := p.api.createBuffer(p.device, new(sdl.GPUBufferCreateInfo{Usage: sdl.GPUBufferUsageGraphicsStorageRead, Size: size}))
	if storage == nil {
		return gpuFailure("create path storage buffer", p.api.lastError())
	}
	transfer := p.api.createTransfer(p.device, new(sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPUTransferBufferUsageUpload, Size: size}))
	if transfer == nil {
		err := gpuFailure("create path transfer buffer", p.api.lastError())
		p.api.releaseBuffer(p.device, storage)
		return err
	}
	p.releaseBuffers()
	p.storage, p.transfer, p.capacity = storage, transfer, capacity
	return nil
}

// upload must run outside any pass, on the same command buffer as the draws.
// The caller owns submission and cancellation, including on failure.
func (p *gpuPathPipeline) upload(cmd *sdl.GPUCommandBuffer) error {
	p.uploadCmd = nil
	n := len(p.data)
	if n == 0 {
		return nil
	}
	if n > p.capacity {
		if err := p.growBuffers(cap(p.data)); err != nil {
			return err
		}
	}
	mapped := p.api.mapTransfer(p.device, p.transfer, false)
	if mapped == nil {
		return gpuFailure("map path transfer buffer", p.api.lastError())
	}
	copy(unsafe.Slice((*[4]float32)(mapped), n), p.data)
	p.api.unmapTransfer(p.device, p.transfer)

	pass := p.api.begin(cmd)
	if pass == nil {
		return gpuFailure("begin path upload pass", p.api.lastError())
	}
	p.api.copy(pass, new(sdl.GPUTransferBufferLocation{TransferBuffer: p.transfer}),
		new(sdl.GPUBufferRegion{Buffer: p.storage, Size: uint32(n * gpuPathVec4Bytes)}), false)
	p.api.end(pass)
	p.uploadCmd = cmd
	return nil
}

// draw records a prevalidated path block. base is the frame-relative vec4
// index of the first band header. Each header holds a block-relative edge
// index, edge count, and absolute half-open X bounds. clip is the physical
// scissor used for binning; band zero starts at clip.Y.
func (p *gpuPathPipeline) draw(cmd *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass, clip sdl.Rect, color ui.Color, base uint32, evenOdd bool) {
	if clip.W <= 0 || clip.H <= 0 || color.A == 0 || p.uploadCmd != cmd || p.uploadCmd == nil {
		return
	}
	bands := (int(clip.H) + gpuPathBandHeight - 1) / gpuPathBandHeight
	if int(base)+bands > len(p.data) {
		return
	}
	u := newGPUPathUniform(clip.Y, color, base, evenOdd)
	sdl.BindGPUGraphicsPipeline(pass, p.pipeline)
	sdl.SetGPUScissor(pass, &clip)
	sdl.PushGPUFragmentUniformData(cmd, 0, unsafe.Pointer(&u), uint32(unsafe.Sizeof(u)))
	sdl.BindGPUFragmentStorageBuffers(pass, 0, &p.storage, 1)
	sdl.DrawGPUPrimitives(pass, 3, 1, 0, 0)
}
