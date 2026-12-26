package sdl3

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU atlas SDL_ttf ownership", func() {
	It("does not consume the session reference during partial atlas cleanup", withSDLSession(func(session *Session) {
		baseline := ttf.WasInit()
		var first, second, isolated gpuAtlasResources
		Expect(first.openTTF(session)).To(Succeed())
		Expect(second.openTTF(session)).To(Succeed())
		Expect(ttf.WasInit()).To(Equal(baseline + 1))
		Expect(isolated.openTTF(nil)).To(Succeed())
		defer isolated.close()
		Expect(ttf.WasInit()).To(Equal(baseline + 2))
		first.close()
		second.close()
		Expect(ttf.WasInit()).To(Equal(baseline + 2))
		isolated.close()
		Expect(ttf.WasInit()).To(Equal(baseline + 1))
	}))
})

var _ = Describe("offscreen atlas geometry", func() {
	It("matches the shader's float2, float2, float4 vertex layout", func() {
		var v gpuAtlasVertex
		Expect(unsafe.Offsetof(v.pos)).To(Equal(uintptr(0)))
		Expect(unsafe.Offsetof(v.uv)).To(Equal(uintptr(8)))
		Expect(unsafe.Offsetof(v.tint)).To(Equal(uintptr(16)))
		Expect(gpuAtlasVertexSize).To(Equal(uint32(32)))
	})

	It("copies linked draws in sequence order and flips text Y without flipping atlas UV", func() {
		xy := [...]sdl.FPoint{{X: 0, Y: -1}, {X: 1, Y: -1}, {X: 0, Y: -2}}
		uv := [...]sdl.FPoint{{X: 0, Y: 0.25}, {X: 1, Y: 0.25}, {X: 0, Y: 0.5}}
		indices := [...]int32{2, 0, 1}
		var textures [2]struct {
			texture sdl.GPUTexture
			_       byte // Distinguish the two opaque handles in Go memory.
		}
		a, b := &textures[0].texture, &textures[1].texture
		second := ttf.GPUAtlasDrawSequence{AtlasTexture: b, XY: &xy[0], UV: &uv[0], NumVertices: 3,
			Indices: &indices[0], NumIndices: 3, ImageType: ttf.ImageAlpha}
		first := second
		first.AtlasTexture, first.Next = a, &second
		g := gpuAtlasGeometry{maxVertices: gpuAtlasMaxVertices}
		run := gpuAtlasRun{origin: image.Pt(2, 1), tint: color.NRGBA{B: 255, A: 255}}
		Expect(g.appendRun(&first, run, image.Rect(2, 2, 6, 6), 8, 8)).To(Succeed())
		scissor := sdl.Rect{X: 2, Y: 2, W: 4, H: 4}
		Expect(g.draws).To(Equal([]gpuAtlasDraw{{a, scissor, 0, 3}, {b, scissor, 3, 3}}))
		// Mutating the borrowed arrays must not change recorded vertices.
		xy[2], uv[2] = sdl.FPoint{}, sdl.FPoint{}
		Expect(g.vertices[0]).To(Equal(gpuAtlasVertex{pos: [2]float32{-0.5, 0.25}, uv: [2]float32{0, 0.5}, tint: [4]float32{0, 0, 1, 1}}))
	})

	DescribeTable("rejects unusable native sequences", func(change func(*ttf.GPUAtlasDrawSequence), diagnostic string) {
		p := [3]sdl.FPoint{{}, {X: 1}, {Y: 1}}
		indices := [3]int32{0, 1, 2}
		seq := ttf.GPUAtlasDrawSequence{
			AtlasTexture: new(sdl.GPUTexture), XY: &p[0], UV: &p[0], NumVertices: 3,
			Indices: &indices[0], NumIndices: 3, ImageType: ttf.ImageAlpha,
		}
		change(&seq)
		g := gpuAtlasGeometry{maxVertices: gpuAtlasMaxVertices}
		Expect(g.appendRun(&seq, gpuAtlasRun{}, image.Rect(0, 0, 1, 1), 1, 1)).To(MatchError(ContainSubstring(diagnostic)))
	},
		Entry("color glyph data", func(s *ttf.GPUAtlasDrawSequence) { s.ImageType = ttf.ImageColor }, "unsupported atlas image type"),
		Entry("SDF glyph data", func(s *ttf.GPUAtlasDrawSequence) { s.ImageType = ttf.ImageSDF }, "unsupported atlas image type"),
		Entry("unknown glyph data", func(s *ttf.GPUAtlasDrawSequence) { s.ImageType = 99 }, "unsupported atlas image type"),
		Entry("absent atlas", func(s *ttf.GPUAtlasDrawSequence) { s.AtlasTexture = nil }, "invalid atlas sequence pointers or counts"),
		Entry("oversize vertex array", func(s *ttf.GPUAtlasDrawSequence) { s.NumVertices = gpuAtlasMaxVertices + 1 }, "invalid atlas sequence pointers or counts"),
		Entry("negative index count", func(s *ttf.GPUAtlasDrawSequence) { s.NumIndices = -3 }, "invalid atlas sequence pointers or counts"),
		Entry("out-of-range index", func(s *ttf.GPUAtlasDrawSequence) { *s.Indices = s.NumVertices }, "atlas index 3 out of bounds"),
		Entry("negative index", func(s *ttf.GPUAtlasDrawSequence) { *s.Indices = -1 }, "atlas index -1 out of bounds"),
		Entry("invalid UV", func(s *ttf.GPUAtlasDrawSequence) { s.UV.X = 2 }, "invalid atlas position or texture coordinate"),
		Entry("cycle", func(s *ttf.GPUAtlasDrawSequence) { s.Next = s }, "atlas sequence limit exceeded"),
	)
})

const (
	gpuAtlasChild = "weld-gpu-atlas-child"
	gpuAtlasPass  = "WELD_GPU_ATLAS_VALIDATED"
)

var (
	gpuAtlasEvidence gpuAtlasTestResult
	gpuAtlasError    error
)

type gpuAtlasTestResult struct {
	gpuDeviceInfo
	ttfVersion    string
	width, height int
	measurements  []string
	frames        []string
}

func TestGPUOffscreenAtlas(t *testing.T) {
	if !superviseGPU(t, gpuAtlasChild, gpuAtlasPass) {
		return
	}
	r := gpuAtlasEvidence
	t.Logf("SDL %s, SDL_ttf %s video=%q backend=%q physical=%q driver=%q version=%q info=%q",
		r.version, r.ttfVersion, r.video, r.backend, r.device, r.driver, r.driverVersion, r.driverInfo)
	for _, frame := range r.frames {
		t.Log(frame)
	}
	for _, m := range r.measurements {
		t.Log(m)
	}
	if gpuAtlasError != nil {
		t.Fatal(gpuAtlasError)
	}
	t.Logf("%d %dx%d RGBA8 frames validated; renderer, SDL_ttf and Vulkan torn down", len(r.frames), r.width, r.height)
	fmt.Println(gpuAtlasPass)
}

func checkGPUAtlasFrames() (gpuAtlasTestResult, error) {
	result := gpuAtlasTestResult{width: 128, height: 72}
	major, minor, patch := ttf.Version()
	result.ttfVersion = fmt.Sprintf("%d.%d.%d", major, minor, patch)
	info, err := withHardwareGPU(result.check)
	result.gpuDeviceInfo = info
	return result, err
}

func (r *gpuAtlasTestResult) check(abi *gpuABI, device *sdl.GPUDevice) error {
	initialTTF := ttf.WasInit()
	renderer, err := newGPUAtlasRenderer(abi, device, r.width, r.height)
	if err != nil {
		return err
	}
	defer renderer.close()

	var invalid gpuAtlasFont
	defer invalid.close()
	if err := invalid.open([]byte{0}, 16); err == nil || invalid.stream != nil || invalid.font != nil {
		return fmt.Errorf("failed font open did not release its stream")
	}

	first := []gpuAtlasRun{
		{text: "Weld Agj", origin: image.Pt(9, 3), tint: color.NRGBA{R: 30, G: 195, B: 255, A: 255}},
		{text: string(icons.IconSearch), font: gpuAtlasIcons, origin: image.Pt(96, 38), tint: color.NRGBA{R: 248, G: 142, B: 23, A: 159}},
	}
	changed := []gpuAtlasRun{
		{text: "AV glyph", origin: image.Pt(-5, 39), clip: new(image.Rect(-20, 45, 54, 59)), tint: color.NRGBA{R: 242, G: 135, B: 30, A: 223}},
		{text: string(icons.IconCheck), font: gpuAtlasIcons, origin: image.Pt(114, 5), clip: new(image.Rect(116, 10, 140, 27)), tint: color.NRGBA{R: 63, G: 220, B: 122, A: 255}},
		{text: "Not drawn", origin: image.Pt(48, 10), clip: new(image.Rect(160, 10, 170, 20)), tint: color.NRGBA{A: 255}},
	}
	var initial *image.RGBA
	var saved []byte
	bounds := image.Rect(0, 0, r.width, r.height)
	for i, runs := range [][]gpuAtlasRun{first, changed, nil, first} {
		started := time.Now()
		got, err := renderer.render(runs)
		duration := time.Since(started)
		if err != nil {
			return fmt.Errorf("frame %d: %w", i, err)
		}
		if got.Bounds() != bounds || got.Stride != r.width*4 || len(got.Pix) != r.width*r.height*4 {
			return fmt.Errorf("frame %d: incorrect readback layout: bounds %v stride %d bytes %d", i, got.Bounds(), got.Stride, len(got.Pix))
		}
		if i == 0 {
			initial, saved = got, bytes.Clone(got.Pix)
		} else if !bytes.Equal(initial.Pix, saved) || bytes.Equal(got.Pix, saved) != (i == 3) {
			return fmt.Errorf("frame %d: changed or replayed frame did not preserve independent readbacks", i)
		}
		want := image.NewRGBA(bounds)
		for j, run := range runs {
			visible, clipped, err := referenceGPUAtlasRun(want, renderer.fontFor(gpuAtlasProofFont(run.font)), run)
			if err != nil {
				return fmt.Errorf("frame %d run %d: %w", i, j, err)
			}
			hidden := i == 1 && j == 2
			if (visible == 0) != hidden || (i == 1 && clipped == 0) {
				return fmt.Errorf("frame %d run %d: ineffective fixture (visible=%d clipped=%d)", i, j, visible, clipped)
			}
		}
		ink, delta, err := compareGPUAtlasPixels(got, want)
		if err != nil {
			return fmt.Errorf("frame %d: %w", i, err)
		}
		r.frames = append(r.frames, fmt.Sprintf("frame %d: %d ink pixels, max channel delta %d, render/readback %s, raw SHA-256 %x", i, ink, delta, duration, sha256.Sum256(got.Pix)))
	}
	for _, run := range first {
		measurement, err := renderer.measureFixture(run)
		if err != nil {
			return err
		}
		r.measurements = append(r.measurements, measurement)
	}
	renderer.close()
	renderer.close()
	if ttf.WasInit() != initialTTF {
		return fmt.Errorf("sdl3 gpu: atlas teardown left SDL_ttf initialization count at %d, want %d", ttf.WasInit(), initialTTF)
	}
	if _, err := renderer.render(nil); err == nil {
		return fmt.Errorf("sdl3 gpu: closed atlas renderer accepted a frame")
	}
	return nil
}

func (r *gpuAtlasRenderer) measureFixture(run gpuAtlasRun) (string, error) {
	font := r.fontFor(gpuAtlasProofFont(run.font))
	count := uint64(len(run.text))
	text := ttf.CreateText(r.engine, font, run.text, count)
	if text == nil {
		return "", gpuFailure("create GPU text for measurement", sdl.GetError())
	}
	defer ttf.DestroyText(text)
	var w, h, cw, ch int32
	if !ttf.GetTextSize(text, &w, &h) || !ttf.GetStringSize(font, run.text, count, &cw, &ch) {
		return "", gpuFailure("measure atlas fixture", sdl.GetError())
	}
	if w != cw || h != ch || w <= 0 || h <= 0 {
		return "", fmt.Errorf("measure %q: GPU-engine text %dx%d, native string %dx%d", run.text, w, h, cw, ch)
	}
	return fmt.Sprintf("measure %q: %dx%d (matches native string size)", run.text, w, h), nil
}

// The CPU reference uses SDL_ttf's standalone rasterizer, never the atlas,
// draw sequence, shader, or GPU scissor calculation. White isolates coverage.
func referenceGPUAtlasRun(dst *image.RGBA, font *ttf.Font, run gpuAtlasRun) (visible, clipped int, err error) {
	text := ttf.RenderTextBlended(font, run.text, uint64(len(run.text)), sdl.Color{R: 255, G: 255, B: 255, A: 255})
	if text == nil {
		return 0, 0, gpuFailure("rasterize independent CPU text", sdl.GetError())
	}
	defer sdl.DestroySurface(text)
	surface := sdl.ConvertSurface(text, sdl.PixelFormatRGBA32)
	if surface == nil {
		return 0, 0, gpuFailure("convert CPU text surface to RGBA8", sdl.GetError())
	}
	defer sdl.DestroySurface(surface)
	if !sdl.LockSurface(surface) {
		return 0, 0, gpuFailure("lock CPU text surface", sdl.GetError())
	}
	defer sdl.UnlockSurface(surface)
	if surface.Pixels == nil || surface.W <= 0 || surface.H <= 0 || int(surface.Pitch) < int(surface.W)*4 {
		return 0, 0, fmt.Errorf("invalid CPU text surface layout")
	}
	pixels := unsafe.Slice((*byte)(surface.Pixels), int(surface.Pitch)*int(surface.H))
	for y := range int(surface.H) {
		for x := range int(surface.W) {
			coverage := int(pixels[y*int(surface.Pitch)+4*x+3])
			if coverage == 0 {
				continue
			}
			p := run.origin.Add(image.Pt(x, y))
			if !p.In(dst.Bounds()) {
				continue
			}
			if run.clip != nil && !p.In(*run.clip) {
				clipped++
				continue
			}
			visible++
			// Source-over in premultiplied RGBA8, rounding only on store.
			alpha := coverage * int(run.tint.A)
			off := dst.PixOffset(p.X, p.Y)
			for c, src := range [4]byte{run.tint.R, run.tint.G, run.tint.B, 255} {
				dst.Pix[off+c] = byte((int(src)*alpha + int(dst.Pix[off+c])*(65025-alpha) + 32512) / 65025)
			}
		}
	}
	return visible, clipped, nil
}

func compareGPUAtlasPixels(got, want *image.RGBA) (ink, delta int, err error) {
	var gotBox, wantBox image.Rectangle
	var mismatch error
	for y := range got.Bounds().Dy() {
		for x := range got.Bounds().Dx() {
			gp, wp := got.RGBAAt(x, y), want.RGBAAt(x, y)
			pixel := image.Rect(x, y, x+1, y+1)
			if gp.A != 0 {
				gotBox = gotBox.Union(pixel)
			}
			if wp.A != 0 {
				wantBox = wantBox.Union(pixel)
				ink++
			}
			for c, a := range [4]byte{gp.R, gp.G, gp.B, gp.A} {
				b := [...]byte{wp.R, wp.G, wp.B, wp.A}[c]
				d := max(int(a)-int(b), int(b)-int(a))
				delta = max(delta, d)
				// Exact clear and at most two UNORM steps on ink, allowing
				// texture sampling and fixed-function blend rounding only.
				if mismatch == nil && (d > 2 || wp.A == 0 && d != 0) {
					mismatch = fmt.Errorf("pixel (%d,%d) = %v; want %v", x, y, gp, wp)
				}
			}
		}
	}
	if mismatch != nil {
		return ink, delta, fmt.Errorf("%w (GPU bounds %v, CPU bounds %v, max delta %d)", mismatch, gotBox, wantBox, delta)
	}
	if gotBox != wantBox {
		return ink, delta, fmt.Errorf("GPU ink bounds %v; want %v", gotBox, wantBox)
	}
	return ink, delta, nil
}
