package sdl3

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"golang.org/x/image/font/gofont/goregular"
)

//go:embed shaders/atlas.vert.spv
var gpuAtlasVertexCode []byte

//go:embed shaders/atlas.frag.spv
var gpuAtlasFragmentCode []byte

const (
	gpuAtlasMaxRuns     = 16
	gpuAtlasMaxUTF8     = 256
	gpuAtlasMaxSequence = 32
	gpuAtlasMaxVertices = 6144 // After expanding triangle indices, per frame.
)

type gpuAtlasFontID uint8

const (
	gpuAtlasRegular gpuAtlasFontID = iota
	gpuAtlasIcons
	gpuAtlasFontCount
)

type gpuAtlasRun struct {
	text   string
	font   gpuAtlasFontID
	origin image.Point // Integer pixels, measured from the top left.
	clip   *image.Rectangle
	tint   color.NRGBA
}

type gpuAtlasVertex struct {
	pos, uv [2]float32
	tint    [4]float32
}

const gpuAtlasVertexSize = uint32(unsafe.Sizeof(gpuAtlasVertex{}))

type gpuAtlasDraw struct {
	texture      *sdl.GPUTexture
	scissor      sdl.Rect
	first, count uint32
}

type gpuAtlasGeometry struct {
	vertices []gpuAtlasVertex
	draws    []gpuAtlasDraw
}

// appendRun reads native arrays only while their TTF_Text is alive and unchanged.
// The only borrowed value stored for recording is the engine-owned texture.
func (g *gpuAtlasGeometry) appendRun(seq *ttf.GPUAtlasDrawSequence, run gpuAtlasRun, clip image.Rectangle, width, height uint32) error {
	scissor := sdl.Rect{X: int32(clip.Min.X), Y: int32(clip.Min.Y), W: int32(clip.Dx()), H: int32(clip.Dy())}
	tint := [4]float32{float32(run.tint.R) / 255, float32(run.tint.G) / 255, float32(run.tint.B) / 255, float32(run.tint.A) / 255}
	for n := 0; seq != nil; n, seq = n+1, seq.Next {
		if n == gpuAtlasMaxSequence {
			return errors.New("sdl3 gpu: atlas sequence limit exceeded")
		}
		if seq.ImageType != ttf.ImageAlpha {
			return fmt.Errorf("sdl3 gpu: unsupported atlas image type %d (only alpha is supported)", seq.ImageType)
		}
		if seq.AtlasTexture == nil || seq.XY == nil || seq.UV == nil || seq.Indices == nil ||
			seq.NumVertices <= 0 || seq.NumVertices > gpuAtlasMaxVertices || seq.NumIndices <= 0 ||
			seq.NumIndices%3 != 0 || int(seq.NumIndices) > gpuAtlasMaxVertices-len(g.vertices) {
			return errors.New("sdl3 gpu: invalid atlas sequence pointers or counts")
		}
		xy := unsafe.Slice(seq.XY, seq.NumVertices)
		uv := unsafe.Slice(seq.UV, seq.NumVertices)
		first := uint32(len(g.vertices))
		for _, idx := range unsafe.Slice(seq.Indices, seq.NumIndices) {
			if idx < 0 || idx >= seq.NumVertices {
				return fmt.Errorf("sdl3 gpu: atlas index %d out of bounds for %d vertices", idx, seq.NumVertices)
			}
			p, t := xy[idx], uv[idx]
			if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) ||
				!(t.X >= 0 && t.X <= 1 && t.Y >= 0 && t.Y <= 1) {
				return errors.New("sdl3 gpu: invalid atlas position or texture coordinate")
			}
			// SDL_ttf's text Y is up. SDL GPU clip space is Y-up, while
			// the run origin and viewport pixels are Y-down.
			x := float32(run.origin.X) + p.X
			y := float32(run.origin.Y) - p.Y
			g.vertices = append(g.vertices, gpuAtlasVertex{
				pos: [2]float32{2*x/float32(width) - 1, 1 - 2*y/float32(height)},
				uv:  [2]float32{t.X, t.Y}, tint: tint,
			})
		}
		g.draws = append(g.draws, gpuAtlasDraw{seq.AtlasTexture, scissor, first, uint32(seq.NumIndices)})
	}
	return nil
}

type gpuAtlasFont struct {
	font   *ttf.Font
	stream *sdl.IOStream
	pin    runtime.Pinner
}

func (f *gpuAtlasFont) open(data []byte, size float32) error {
	// SDL may access these bytes until the stream closes, not just during OpenFontIO.
	f.pin.Pin(&data[0])
	f.stream = sdl.IOFromConstMem(data)
	if f.stream == nil {
		return gpuFailure("open embedded atlas font stream", sdl.GetError())
	}
	f.font = ttf.OpenFontIO(f.stream, false, size)
	if f.font == nil {
		return gpuFailure("open embedded atlas font", sdl.GetError())
	}
	return nil
}

func (f *gpuAtlasFont) close() {
	if f.font != nil {
		ttf.CloseFont(f.font)
		f.font = nil
	}
	if f.stream != nil {
		sdl.CloseIO(f.stream) // A read-only memory stream has no writeback.
		f.stream = nil
	}
	f.pin.Unpin()
}

// gpuAtlasRenderer is a synchronous, alpha-only proof, not a paint backend.
// It borrows the device and adapter and runs only on their owning thread.
type gpuAtlasRenderer struct {
	abi      *gpuABI
	frame    *gpuFrame
	engine   *ttf.TextEngine
	fonts    [gpuAtlasFontCount]gpuAtlasFont
	pipeline *sdl.GPUGraphicsPipeline
	sampler  *sdl.GPUSampler
	vertices *sdl.GPUBuffer
	upload   *sdl.GPUTransferBuffer
}

func newGPUAtlasRenderer(abi *gpuABI, device *sdl.GPUDevice, width, height int) (_ *gpuAtlasRenderer, err error) {
	if !ttf.Init() {
		return nil, gpuFailure("initialize SDL_ttf for atlas proof", sdl.GetError())
	}
	frame, err := abi.frameAPI().newFrame(device, width, height)
	if err != nil {
		ttf.Quit()
		return nil, err
	}
	r := &gpuAtlasRenderer{abi: abi, frame: frame}
	defer func() {
		if err != nil {
			r.close()
		}
	}()
	r.engine = ttf.CreateGPUTextEngine(device)
	if r.engine == nil {
		return nil, gpuFailure("create SDL_ttf GPU text engine", sdl.GetError())
	}
	if err := r.fonts[gpuAtlasRegular].open(goregular.TTF, 20); err != nil {
		return nil, err
	}
	if err := r.fonts[gpuAtlasIcons].open(icons.FontTTF, 18); err != nil {
		return nil, err
	}
	r.pipeline, err = newGPUAtlasPipeline(device)
	if err != nil {
		return nil, err
	}
	r.sampler = sdl.CreateGPUSampler(device, new(sdl.GPUSamplerCreateInfo{
		MinFilter: sdl.GPUFilterLinear, MagFilter: sdl.GPUFilterLinear,
		AddressModeU: sdl.GPUSamplerAddressModeClampToEdge, AddressModeV: sdl.GPUSamplerAddressModeClampToEdge,
		AddressModeW: sdl.GPUSamplerAddressModeClampToEdge,
	}))
	if r.sampler == nil {
		return nil, gpuFailure("create atlas sampler", sdl.GetError())
	}
	const capacity = gpuAtlasMaxVertices * gpuAtlasVertexSize
	r.vertices = sdl.CreateGPUBuffer(device, new(sdl.GPUBufferCreateInfo{Usage: sdl.GPUBufferUsageVertex, Size: capacity}))
	if r.vertices == nil {
		return nil, gpuFailure("create atlas vertex buffer", sdl.GetError())
	}
	r.upload = sdl.CreateGPUTransferBuffer(device, new(sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPUTransferBufferUsageUpload, Size: capacity}))
	if r.upload == nil {
		return nil, gpuFailure("create atlas vertex upload buffer", sdl.GetError())
	}
	return r, nil
}

func (r *gpuAtlasRenderer) close() {
	if r.frame == nil {
		return
	}
	device := r.frame.device
	if r.upload != nil {
		sdl.ReleaseGPUTransferBuffer(device, r.upload)
	}
	if r.vertices != nil {
		sdl.ReleaseGPUBuffer(device, r.vertices)
	}
	if r.sampler != nil {
		sdl.ReleaseGPUSampler(device, r.sampler)
	}
	if r.pipeline != nil {
		sdl.ReleaseGPUGraphicsPipeline(device, r.pipeline)
	}
	if r.engine != nil {
		ttf.DestroyGPUTextEngine(r.engine)
	}
	for i := range r.fonts {
		r.fonts[i].close()
	}
	r.frame.close()
	r.frame = nil
	ttf.Quit()
}

func (r *gpuAtlasRenderer) render(runs []gpuAtlasRun) (*image.RGBA, error) {
	if r.frame == nil {
		return nil, errors.New("sdl3 gpu: offscreen atlas renderer is closed")
	}
	if len(runs) > gpuAtlasMaxRuns {
		return nil, errors.New("sdl3 gpu: atlas run limit exceeded")
	}
	for i, run := range runs {
		if run.font >= gpuAtlasFontCount || len(run.text) > gpuAtlasMaxUTF8 || !utf8.ValidString(run.text) || strings.ContainsAny(run.text, "\x00\r\n") ||
			run.origin.X < math.MinInt32 || run.origin.X > math.MaxInt32 || run.origin.Y < math.MinInt32 || run.origin.Y > math.MaxInt32 {
			return nil, fmt.Errorf("sdl3 gpu: atlas run %d has invalid font, single-line UTF-8 text or origin", i)
		}
	}
	pixels, err := r.renderValidated(runs)
	if err != nil {
		// No more writes or atlas reuse after a native failure. The caller
		// owns the Vulkan device and must tear it down, as in T04 and T07b.
		r.close()
	}
	return pixels, err
}

func (r *gpuAtlasRenderer) renderValidated(runs []gpuAtlasRun) (*image.RGBA, error) {
	var g gpuAtlasGeometry
	var texts []*ttf.Text
	defer func() {
		for _, text := range texts {
			ttf.DestroyText(text)
		}
	}()
	width, height := r.frame.width, r.frame.height
	bounds := image.Rect(0, 0, int(width), int(height))
	for i, run := range runs {
		clip := bounds
		if run.clip != nil {
			clip = clip.Intersect(*run.clip)
		}
		if run.text == "" || clip.Empty() {
			continue
		}
		text := ttf.CreateText(r.engine, r.fonts[run.font].font, run.text, uint64(len(run.text)))
		if text == nil {
			return nil, gpuFailure("create GPU atlas text", sdl.GetError())
		}
		texts = append(texts, text)
		sdl.ClearError()
		seq := ttf.GetGPUTextDrawData(text)
		if seq == nil {
			return nil, gpuFailure("get draw data for nonempty GPU atlas text", sdl.GetError())
		}
		if err := g.appendRun(seq, run, clip, width, height); err != nil {
			return nil, fmt.Errorf("atlas run %d: %w", i, err)
		}
	}

	if len(g.vertices) != 0 {
		mapped := sdl.MapGPUTransferBuffer(r.frame.device, r.upload, false)
		if mapped == nil {
			return nil, gpuFailure("map atlas vertex upload buffer", sdl.GetError())
		}
		copy(unsafe.Slice((*gpuAtlasVertex)(mapped), len(g.vertices)), g.vertices)
		sdl.UnmapGPUTransferBuffer(r.frame.device, r.upload)
	}
	// Keep the texts (and thus the sampled glyph slots) alive through the
	// submission and readback fence. Do not retain native arrays across calls.
	return r.frame.render(func(cmd *sdl.GPUCommandBuffer) error {
		return r.record(cmd, &g)
	})
}

func (r *gpuAtlasRenderer) record(cmd *sdl.GPUCommandBuffer, g *gpuAtlasGeometry) error {
	if len(g.vertices) != 0 {
		copyPass := sdl.BeginGPUCopyPass(cmd)
		if copyPass == nil {
			return gpuFailure("begin atlas vertex upload pass", sdl.GetError())
		}
		sdl.UploadToGPUBuffer(copyPass, new(sdl.GPUTransferBufferLocation{TransferBuffer: r.upload}),
			new(sdl.GPUBufferRegion{Buffer: r.vertices, Size: uint32(len(g.vertices)) * gpuAtlasVertexSize}), false)
		sdl.EndGPUCopyPass(copyPass)
	}
	pass := sdl.BeginGPURenderPass(cmd, []sdl.GPUColorTargetInfo{{
		Texture: r.frame.target,
		LoadOp:  sdl.GPULoadOpClear,
		StoreOp: sdl.GPUStoreOpStore,
	}}, nil)
	if pass == nil {
		return gpuFailure("begin offscreen atlas render pass", sdl.GetError())
	}
	sdl.BindGPUGraphicsPipeline(pass, r.pipeline)
	sdl.BindGPUVertexBuffers(pass, 0, new(sdl.GPUBufferBinding{Buffer: r.vertices}), 1)
	for _, draw := range g.draws {
		sdl.SetGPUScissor(pass, &draw.scissor)
		sdl.BindGPUFragmentSamplers(pass, 0, new(sdl.GPUTextureSamplerBinding{Texture: draw.texture, Sampler: r.sampler}), 1)
		sdl.DrawGPUPrimitives(pass, draw.count, 1, draw.first, 0)
	}
	sdl.EndGPURenderPass(pass)
	return r.abi.recordDownload(cmd, r.frame)
}

func newGPUAtlasPipeline(device *sdl.GPUDevice) (*sdl.GPUGraphicsPipeline, error) {
	vertex, err := newOffscreenShader(device, gpuAtlasVertexCode, sdl.GPUShaderStageVertex, "atlas vertex", 0, 0)
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, vertex)
	fragment, err := newOffscreenShader(device, gpuAtlasFragmentCode, sdl.GPUShaderStageFragment, "atlas fragment", 0, 1)
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, fragment)

	attrs := [...]sdl.GPUVertexAttribute{
		{Location: 0, Format: sdl.GPUVertexElementFormatFloat2, Offset: uint32(unsafe.Offsetof(gpuAtlasVertex{}.pos))},
		{Location: 1, Format: sdl.GPUVertexElementFormatFloat2, Offset: uint32(unsafe.Offsetof(gpuAtlasVertex{}.uv))},
		{Location: 2, Format: sdl.GPUVertexElementFormatFloat4, Offset: uint32(unsafe.Offsetof(gpuAtlasVertex{}.tint))},
	}
	pipeline := sdl.CreateGPUGraphicsPipeline(device, new(sdl.GPUGraphicsPipelineCreateInfo{
		VertexShader: vertex, FragmentShader: fragment,
		PrimitiveType: sdl.GPUPrimitiveTypeTrianglelist,
		VertexInputState: sdl.GPUVertexInputState{
			VertexBufferDescriptions: new(sdl.GPUVertexBufferDescription{Pitch: gpuAtlasVertexSize}), NumVertexBuffers: 1,
			VertexAttributes: &attrs[0], NumVertexAttributes: uint32(len(attrs)),
		},
		RasterizerState: sdl.GPURasterizerState{EnableDepthClip: true},
		TargetInfo: sdl.GPUGraphicsPipelineTargetInfo{
			ColorTargetDescriptions: new(sdl.GPUColorTargetDescription{Format: probeFormat, BlendState: sdl.GPUColorTargetBlendState{
				SrcColorBlendFactor: sdl.GPUBlendFactorSrcAlpha, DstColorBlendFactor: sdl.GPUBlendFactorOneMinusSrcAlpha,
				ColorBlendOp:        sdl.GPUBlendOpAdd,
				SrcAlphaBlendFactor: sdl.GPUBlendFactorOne, DstAlphaBlendFactor: sdl.GPUBlendFactorOneMinusSrcAlpha,
				AlphaBlendOp: sdl.GPUBlendOpAdd, EnableBlend: true,
			}}),
			NumColorTargets: 1,
		},
	}))
	if pipeline == nil {
		return nil, gpuFailure("create atlas graphics pipeline", sdl.GetError())
	}
	return pipeline, nil
}
