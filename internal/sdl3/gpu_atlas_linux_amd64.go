package sdl3

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
)

//go:embed shaders/atlas.vert.spv
var gpuAtlasVertexCode []byte

//go:embed shaders/atlas.frag.spv
var gpuAtlasFragmentCode []byte

const (
	gpuAtlasRegularSize = 20
	gpuAtlasIconSize    = 18
	gpuAtlasMaxRuns     = 16
	gpuAtlasMaxUTF8     = 256
	gpuAtlasMaxSequence = 32
	gpuAtlasMaxVertices = 6144 // After expanding triangle indices, per frame.
)

const (
	gpuAtlasRegular fontSource = ""
	gpuAtlasIcons   fontSource = icons.FontIdentifier
)

type gpuAtlasRun struct {
	text   string
	font   fontSource  // The standalone proof uses fixed sizes by face.
	origin image.Point // Integer pixels, measured from the top left.
	clip   *image.Rectangle
	tint   color.NRGBA
}

func (r gpuAtlasRun) valid() bool {
	return (r.font == gpuAtlasRegular || r.font == gpuAtlasIcons) && validGPUText(r.text) &&
		r.origin.X >= math.MinInt32 && r.origin.X <= math.MaxInt32 && r.origin.Y >= math.MinInt32 && r.origin.Y <= math.MaxInt32
}

func validGPUText(text string) bool {
	return len(text) <= gpuAtlasMaxUTF8 && utf8.ValidString(text) && !strings.ContainsAny(text, "\x00\r\n")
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
	vertices    []gpuAtlasVertex
	draws       []gpuAtlasDraw
	texts       []*ttf.Text // Uncached texts pinned through the submission fence.
	retained    *gpuRetainedCache
	maxVertices int
	coalesce    bool
	batchStart  int
}

func (g *gpuAtlasGeometry) reset() {
	for _, text := range g.texts {
		ttf.DestroyText(text)
	}
	clear(g.texts)
	clear(g.draws)
	g.texts = g.texts[:0]
	g.draws = g.draws[:0]
	g.vertices = g.vertices[:0]
	g.batchStart = 0
	if g.retained != nil {
		g.retained.frame++
		g.retained = nil
	}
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
		if seq.ImageType == ttf.ImageColor || seq.ImageType == ttf.ImageSDF {
			return fmt.Errorf("%w: unsupported atlas image type %d (only alpha is supported)", errApplicationFont, seq.ImageType)
		}
		if seq.ImageType != ttf.ImageAlpha {
			return fmt.Errorf("sdl3 gpu: unsupported atlas image type %d (only alpha is supported)", seq.ImageType)
		}
		if seq.AtlasTexture == nil || seq.XY == nil || seq.UV == nil || seq.Indices == nil ||
			seq.NumVertices <= 0 || seq.NumVertices > gpuAtlasMaxVertices || seq.NumIndices <= 0 ||
			seq.NumIndices%3 != 0 {
			return errors.New("sdl3 gpu: invalid atlas sequence pointers or counts")
		}
		if int(seq.NumIndices) > g.maxVertices-len(g.vertices) {
			return fmt.Errorf("sdl3 gpu: expanded atlas vertex limit (%d) exceeded", g.maxVertices)
		}
		if g.vertices == nil {
			g.vertices = make([]gpuAtlasVertex, 0, g.maxVertices)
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
		g.appendDraw(gpuAtlasDraw{seq.AtlasTexture, scissor, first, uint32(seq.NumIndices)})
	}
	return nil
}

func (g *gpuAtlasGeometry) appendDraw(draw gpuAtlasDraw) {
	if g.coalesce && len(g.draws) > g.batchStart {
		last := &g.draws[len(g.draws)-1]
		if last.texture == draw.texture && last.scissor == draw.scissor && last.first+last.count == draw.first {
			last.count += draw.count
			return
		}
	}
	g.draws = append(g.draws, draw)
}

// gpuAtlasRenderer is a synchronous, alpha-only proof, not a paint backend.
// It borrows the device and adapter and runs only on their owning thread.
type gpuAtlasRenderer struct {
	abi   *gpuABI
	frame *gpuFrame
	*gpuAtlasResources
}

// gpuAtlasResources owns atlas drawing resources, not the output target.
type gpuAtlasResources struct {
	ownsTTF     bool // Only isolated GPU proofs own a reference rather than borrowing one.
	device      *sdl.GPUDevice
	engine      *ttf.TextEngine
	fonts       []gpuFontEntry // Least recently used first.
	retained    gpuRetainedCache
	pipeline    *sdl.GPUGraphicsPipeline
	sampler     *sdl.GPUSampler
	vertices    *sdl.GPUBuffer
	upload      *sdl.GPUTransferBuffer
	maxVertices int
}

func newGPUAtlasRenderer(abi *gpuABI, device *sdl.GPUDevice, width, height int) (*gpuAtlasRenderer, error) {
	frame, err := abi.frameAPI().newFrame(device, width, height)
	if err != nil {
		return nil, err
	}
	atlas, err := newGPUAtlasResources(device, gpuAtlasMaxVertices, nil)
	if err != nil {
		frame.close()
		return nil, err
	}
	r := &gpuAtlasRenderer{abi: abi, frame: frame, gpuAtlasResources: atlas}
	if err := atlas.loadFonts([]gpuFontKey{gpuAtlasProofFont(gpuAtlasRegular), gpuAtlasProofFont(gpuAtlasIcons)}); err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}

func gpuAtlasProofFont(face fontSource) gpuFontKey {
	size := gpuAtlasRegularSize
	if face == gpuAtlasIcons {
		size = gpuAtlasIconSize
	}
	return gpuFontKey{face: face, size64: uint16(size * 64)}
}

func newGPUAtlasResources(device *sdl.GPUDevice, maxVertices int, session *Session) (_ *gpuAtlasResources, err error) {
	r := &gpuAtlasResources{device: device, maxVertices: maxVertices}
	if err := r.openTTF(session); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			r.close()
		}
	}()
	if err := r.ensureEngine(); err != nil {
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
	capacity := uint32(maxVertices) * gpuAtlasVertexSize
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
	r.gpuAtlasResources.close()
	r.frame.close()
	r.frame, r.gpuAtlasResources = nil, nil
}

func (r *gpuAtlasResources) openTTF(session *Session) error {
	if session != nil {
		return session.ensureTTF()
	}
	if !ttf.Init() {
		return gpuFailure("initialize SDL_ttf for GPU text", sdl.GetError())
	}
	r.ownsTTF = true
	return nil
}

func (r *gpuAtlasResources) close() {
	device := r.device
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
	r.destroyEngine()
	for _, entry := range r.fonts {
		entry.font.close()
	}
	r.fonts = nil
	if r.ownsTTF {
		ttf.Quit()
		r.ownsTTF = false
	}
}

func (r *gpuAtlasResources) ensureEngine() error {
	if r.engine == nil {
		r.engine = ttf.CreateGPUTextEngine(r.device)
		if r.engine == nil {
			return gpuFailure("create SDL_ttf GPU text engine", sdl.GetError())
		}
	}
	return nil
}

func (r *gpuAtlasResources) destroyEngine() {
	r.retained.clear()
	if r.engine != nil {
		ttf.DestroyGPUTextEngine(r.engine)
		r.engine = nil
	}
}

func (r *gpuAtlasRenderer) render(runs []gpuAtlasRun) (*image.RGBA, error) {
	if r.frame == nil {
		return nil, errors.New("sdl3 gpu: offscreen atlas renderer is closed")
	}
	if len(runs) > gpuAtlasMaxRuns {
		return nil, errors.New("sdl3 gpu: atlas run limit exceeded")
	}
	for i, run := range runs {
		if !run.valid() {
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
	g := gpuAtlasGeometry{maxVertices: r.maxVertices}
	defer g.reset()
	for i, run := range runs {
		if err := r.prepareAtlasRun(&g, r.fontFor(gpuAtlasProofFont(run.font)), run, r.frame.width, r.frame.height, nil); err != nil {
			return nil, fmt.Errorf("atlas run %d: %w", i, err)
		}
	}
	if err := r.stageVertices(g.vertices); err != nil {
		return nil, err
	}
	return r.frame.renderPaint(r.abi, r.vertexUpload(len(g.vertices)), func(_ *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass) {
		if len(g.draws) != 0 {
			r.bind(pass)
			r.recordDraws(pass, g.draws)
		}
	})
}

func (r *gpuAtlasResources) prepareAtlasRun(g *gpuAtlasGeometry, font *ttf.Font, run gpuAtlasRun, width, height uint32, cache *gpuRetainedCache) error {
	clip := image.Rect(0, 0, int(width), int(height))
	if run.clip != nil {
		clip = clip.Intersect(*run.clip)
	}
	if strings.TrimSpace(run.text) == "" || clip.Empty() {
		return nil
	}
	key := gpuRetainedKey{font: font, text: run.text}
	if cache != nil {
		g.retained = cache
		if entry := cache.get(key); entry != nil {
			return g.appendRetained(entry, run, clip, width, height)
		}
	}
	text := ttf.CreateText(r.engine, font, run.text, uint64(len(run.text)))
	if text == nil {
		return gpuFailure("create GPU atlas text", sdl.GetError())
	}
	g.texts = append(g.texts, text)
	first := len(g.vertices)
	err := g.appendText(text, run, clip, width, height)
	if err == nil && cache != nil && cache.add(key, text, len(g.vertices)-first) {
		g.texts[len(g.texts)-1] = nil
		g.texts = g.texts[:len(g.texts)-1]
	}
	return err
}

func (g *gpuAtlasGeometry) appendText(text *ttf.Text, run gpuAtlasRun, clip image.Rectangle, width, height uint32) error {
	sdl.ClearError()
	seq := ttf.GetGPUTextDrawData(text)
	if seq == nil {
		if message := sdl.GetError(); message != "" {
			return gpuFailure("get GPU atlas text draw data", message)
		}
		return nil // SDL_ttf can succeed without generating ink.
	}
	return g.appendRun(seq, run, clip, width, height)
}

func (r *gpuAtlasResources) stageVertices(vertices []gpuAtlasVertex) error {
	if len(vertices) > r.maxVertices {
		return fmt.Errorf("sdl3 gpu: cannot stage %d atlas vertices (limit %d)", len(vertices), r.maxVertices)
	}
	if len(vertices) == 0 {
		return nil
	}
	mapped := sdl.MapGPUTransferBuffer(r.device, r.upload, false)
	if mapped == nil {
		return gpuFailure("map atlas vertex upload buffer", sdl.GetError())
	}
	copy(unsafe.Slice((*gpuAtlasVertex)(mapped), len(vertices)), vertices)
	sdl.UnmapGPUTransferBuffer(r.device, r.upload)
	return nil
}

func (r *gpuAtlasResources) vertexUpload(vertexCount int) func(*sdl.GPUCommandBuffer) error {
	if vertexCount == 0 {
		return nil
	}
	return func(cmd *sdl.GPUCommandBuffer) error {
		pass := sdl.BeginGPUCopyPass(cmd)
		if pass == nil {
			return gpuFailure("begin atlas vertex upload pass", sdl.GetError())
		}
		sdl.UploadToGPUBuffer(pass, new(sdl.GPUTransferBufferLocation{TransferBuffer: r.upload}),
			new(sdl.GPUBufferRegion{Buffer: r.vertices, Size: uint32(vertexCount) * gpuAtlasVertexSize}), false)
		sdl.EndGPUCopyPass(pass)
		return nil
	}
}

func (r *gpuAtlasResources) bind(pass *sdl.GPURenderPass) {
	sdl.BindGPUGraphicsPipeline(pass, r.pipeline)
	sdl.BindGPUVertexBuffers(pass, 0, new(sdl.GPUBufferBinding{Buffer: r.vertices}), 1)
}

func (r *gpuAtlasResources) recordDraws(pass *sdl.GPURenderPass, draws []gpuAtlasDraw) {
	for _, draw := range draws {
		sdl.SetGPUScissor(pass, &draw.scissor)
		sdl.BindGPUFragmentSamplers(pass, 0, new(sdl.GPUTextureSamplerBinding{Texture: draw.texture, Sampler: r.sampler}), 1)
		sdl.DrawGPUPrimitives(pass, draw.count, 1, draw.first, 0)
	}
}

func newGPUAtlasPipeline(device *sdl.GPUDevice) (*sdl.GPUGraphicsPipeline, error) {
	vertex, err := newOffscreenShader(device, gpuAtlasVertexCode, sdl.GPUShaderStageVertex, "atlas vertex", shaderBindings{})
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, vertex)
	fragment, err := newOffscreenShader(device, gpuAtlasFragmentCode, sdl.GPUShaderStageFragment, "atlas fragment", shaderBindings{samplers: 1})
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
			ColorTargetDescriptions: new(sdl.GPUColorTargetDescription{Format: probeFormat, BlendState: gpuPaintBlendState()}),
			NumColorTargets:         1,
		},
	}))
	if pipeline == nil {
		return nil, gpuFailure("create atlas graphics pipeline", sdl.GetError())
	}
	return pipeline, nil
}
