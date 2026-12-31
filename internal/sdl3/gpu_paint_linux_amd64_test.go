package sdl3

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/goregular"
)

var _ = Describe("mixed offscreen paint", func() {
	It("shares coverage only across adjacent rounded bases and gradients with the same physical mask", func() {
		base := ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: ui.Rect{Width: 15, Height: 20},
			RoundedRect: ui.RoundedRect{Radius: 4}, Color: ui.Color{A: 144}}
		gradient := base
		gradient.Type = ui.PaintGradient
		gradient.Gradient = ui.Gradient{Direction: ui.GradientToRight, From: ui.Color{A: 64}, To: ui.Color{A: 255}}
		prepare := func(commands ...ui.PaintCommand) [4]float32 {
			draws, err := prepareGPUPaint(commands, 30, 40, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(draws).To(HaveLen(2))
			return draws[0].rect.uniform.shape
		}
		Expect(prepare(base, gradient)).To(Equal([4]float32{4, -2, 64.0 / 255, 1}))
		solid := [4]float32{4}
		Expect(prepare(base, ui.PaintCommand{Type: ui.PaintRect}, gradient)).To(Equal(solid))
		changed := gradient
		changed.Rect.X = 0.125
		Expect(prepare(base, changed)).To(Equal(solid))
		changed = gradient
		changed.RoundedRect.Radius++
		Expect(prepare(base, changed)).To(Equal(solid))
		changed = gradient
		changed.Clip = new(ui.Rect{Width: 12, Height: 20})
		Expect(prepare(base, changed)).To(Equal(solid))
	})

	DescribeTable("rejects unsupported paint before touching native resources", func(change func(*ui.PaintCommand), diagnostic string) {
		command := ui.PaintCommand{Type: ui.PaintText, Text: "Weld", FontSize: 20, Clip: new(ui.Rect{X: 100, Y: 100, Width: 10, Height: 10})}
		change(&command)
		// With neither an atlas nor an acquisition hook, any native work
		// instead of preflight validation would fail the test.
		r := gpuPaintRenderer{frame: &gpuFrame{width: 30, height: 20}}
		pixels, err := r.render([]ui.PaintCommand{
			{Type: ui.PaintRect, Rect: ui.Rect{Width: 4, Height: 4}},
			{Type: ui.PaintText, Text: "Valid", FontSize: 20},
			command,
		})
		Expect(pixels).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("command 2")))
		Expect(err).To(MatchError(ContainSubstring(diagnostic)))
		Expect(r.frame).NotTo(BeNil())
	},
		Entry("nine-tile", func(c *ui.PaintCommand) { c.Type = ui.PaintNineTile }, "unsupported paint type"),
		Entry("gradient direction", func(c *ui.PaintCommand) { c.Type, c.Gradient.Direction = ui.PaintGradient, 9 }, "unknown gradient direction"),
		Entry("gradient radius", func(c *ui.PaintCommand) { c.Type, c.RoundedRect.Radius = ui.PaintGradient, 65 }, "rounded rectangle radius"),
		Entry("shadow blur", func(c *ui.PaintCommand) { c.Type, c.Shadow.Blur = ui.PaintShadow, 65 }, "shadow blur"),
		Entry("shadow spread", func(c *ui.PaintCommand) { c.Type, c.Shadow.Spread = ui.PaintShadow, -1 }, "shadow spread"),
		Entry("shadow radius", func(c *ui.PaintCommand) { c.Type, c.Shadow.Radius = ui.PaintShadow, 65 }, "shadow radius"),
		Entry("shadow offset", func(c *ui.PaintCommand) { c.Type, c.Shadow.Offset.Y = ui.PaintShadow, 129 }, "shadow y offset"),
		Entry("shadow clip before expansion", func(c *ui.PaintCommand) {
			c.Type, c.Clip.Width = ui.PaintShadow, float32(math.Inf(-1))
		}, "non-finite clip bounds"),
		Entry("invalid rounded radius", func(c *ui.PaintCommand) { c.Type, c.RoundedRect.Radius = ui.PaintRoundedRect, -1 }, "rounded rectangle radius"),
		Entry("external font", func(c *ui.PaintCommand) { c.FontPath = "external.ttf" }, "unsupported font"),
		Entry("size below minimum", func(c *ui.PaintCommand) { c.FontSize = math.Nextafter32(6, 0) }, "unsupported font size"),
		Entry("size above maximum", func(c *ui.PaintCommand) { c.FontSize = math.Nextafter32(512, 513) }, "unsupported font size"),
		Entry("negative size", func(c *ui.PaintCommand) { c.FontSize = -1 }, "unsupported font size"),
		Entry("zero size", func(c *ui.PaintCommand) { c.FontSize = 0 }, "unsupported font size"),
		Entry("NaN size", func(c *ui.PaintCommand) { c.FontSize = float32(math.NaN()) }, "unsupported font size"),
		Entry("infinite size", func(c *ui.PaintCommand) { c.FontSize = float32(math.Inf(1)) }, "unsupported font size"),
		Entry("fractional origin", func(c *ui.PaintCommand) { c.Rect.X = -0.5 }, "integer pixel text origin"),
		Entry("overflowing origin", func(c *ui.PaintCommand) { c.Rect.Y = 1 << 31 }, "integer pixel text origin"),
		Entry("invalid UTF-8", func(c *ui.PaintCommand) { c.Text = "\xff" }, "invalid single-line UTF-8 text"),
		Entry("multiline text", func(c *ui.PaintCommand) { c.Text = "Weld\nUI" }, "invalid single-line UTF-8 text"),
		Entry("oversized text", func(c *ui.PaintCommand) { c.Text = strings.Repeat("a", gpuAtlasMaxUTF8+1) }, "invalid single-line UTF-8 text"),
		Entry("non-finite clip", func(c *ui.PaintCommand) { c.Clip.Width = float32(math.Inf(1)) }, "non-finite clip bounds"),
	)

	It("does not draw a shadow for an empty caster, even when blur would give its layers area", func() {
		draws, err := prepareGPUPaint([]ui.PaintCommand{{
			Type: ui.PaintShadow, Rect: ui.Rect{X: 10, Y: 10, Height: 6}, Color: ui.Color{A: 255},
			Shadow: ui.Shadow{Blur: 4, Spread: 2},
		}}, 30, 20, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(BeEmpty())
	})

	It("counts every text command separately from rectangles and the font cache", func() {
		r := gpuPaintRenderer{frame: &gpuFrame{width: 30, height: 20}}
		text := ui.PaintCommand{Type: ui.PaintText, Text: "I", FontSize: 20, Color: ui.Color{A: 255}}
		rect := ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: 4, Height: 4}}
		commands := slices.Repeat([]ui.PaintCommand{text, rect}, 1024)
		draws, err := r.prepare(commands)
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(HaveLen(2048))

		hidden := text
		hidden.Color.A = 0
		pixels, err := r.render(append(commands, hidden))
		Expect(pixels).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("command 2048 exceeds mixed paint text command limit (1024)")))
		Expect(r.frame).NotTo(BeNil())
	})

	It("counts only distinct effective font keys of visible commands", func() {
		r := gpuPaintRenderer{frame: &gpuFrame{width: 30, height: 20}}
		commands := fontPressurePaintCommands()
		hidden := commands[16]
		hidden.Clip = new(ui.Rect{X: 30, Width: 4, Height: 4})
		transparent := commands[16]
		transparent.Color.A = 0
		blank := commands[16]
		blank.Text = " \t"
		alias := commands[0]
		alias.FontSize += 0.001
		valid := append(slices.Clone(commands[:16]), hidden, transparent, blank, alias)
		draws, err := r.prepare(valid)
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(HaveLen(17))
		Expect(draws[16].font).To(Equal(draws[0].font))

		pixels, err := r.render(commands)
		Expect(pixels).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("command 16 exceeds mixed paint font key limit (16)")))
		Expect(r.frame).NotTo(BeNil())
	})
})

const (
	gpuPaintChild = "weld-gpu-paint-child"
	gpuPaintPass  = "WELD_GPU_PAINT_VALIDATED"
)

var (
	gpuPaintEvidence gpuPaintTestResult
	gpuPaintError    error
)

type gpuPaintTestResult struct {
	gpuDeviceInfo
	frames, width, height, maxDelta, orderPixels int
	fontFrames, fontMeasurements                 int
	effectFrames, effectMaxDelta                 int
	repeatedRuns                                 int
	workload                                     []gpuWorkloadEvidence
}

func TestGPUOffscreenPaint(t *testing.T) {
	if !superviseGPU(t, gpuPaintChild, gpuPaintPass) {
		return
	}
	r := gpuPaintEvidence
	major, minor, patch := ttf.Version()
	t.Logf("SDL %s, SDL_ttf %d.%d.%d video=%q backend=%q physical=%q driver=%q version=%q info=%q",
		r.version, major, minor, patch, r.video, r.backend, r.device, r.driver, r.driverVersion, r.driverInfo)
	if gpuPaintError != nil {
		t.Fatal(gpuPaintError)
	}
	t.Logf("%d %dx%d frames, %d pixels matched (max delta %d); %d overlap pixels prove rect–text–rect order",
		r.frames, r.width, r.height, r.frames*r.width*r.height, r.maxDelta, r.orderPixels)
	t.Logf("%d additional size/cache frames (including a 512 px clock) and %d text measurements matched independent CPU results", r.fontFrames, r.fontMeasurements)
	t.Logf("%d effect frames, %d pixels matched (max delta %d); gradient, shadow and text order at 1×, unequal axes and 2×",
		r.effectFrames, r.effectFrames*r.width*r.height, r.effectMaxDelta)
	t.Log("8 button skin frames: rectangular, rounded, clipped and transparent borders at 1× and 1.25×")
	t.Log("96 nine-slice frames: 921600 pixels matched across three sprites at 1× and 1.25×")
	t.Log("3 image frames: 24576 pixels matched; one 80-byte texture upload across crops, scaling and replay")
	t.Logf("%d visible repeated-font runs with interleaved rectangles; over-budget fonts and vertices rejected", r.repeatedRuns)
	for _, frame := range r.workload {
		t.Logf("1920×1080 1× offset %d (%s): %d ink, %d clipped ink pixels, max delta %d; %d text draw, %d vertex upload (%d vertices)",
			frame.offset, frame.mode, frame.ink, frame.clipped, frame.delta, frame.stats.draws, frame.stats.vertexUploads, frame.stats.uploadedVertices)
	}
	fmt.Println(gpuPaintPass)
}

func checkGPUPaintFrames() (gpuPaintTestResult, error) {
	result := gpuPaintTestResult{width: 128, height: 64}
	info, err := withHardwareGPU(result.check)
	result.gpuDeviceInfo = info
	return result, err
}

func (r *gpuPaintTestResult) check(abi *gpuABI, device *sdl.GPUDevice) error {
	initialTTF := ttf.WasInit()
	renderer, err := newGPUPaintRenderer(abi, device, r.width, r.height)
	if err != nil {
		return err
	}
	defer renderer.close()

	commands := []ui.PaintCommand{
		{Type: ui.PaintRect, Rect: ui.Rect{X: 2, Y: 4, Width: 119, Height: 38}, Color: ui.Color{R: 235, G: 31, B: 12, A: 154}},
		{Type: ui.PaintText, Rect: ui.Rect{X: 9, Y: 8}, Text: "Weld Agj", FontSize: 20, Color: ui.Color{R: 15, G: 240, B: 47, A: 196},
			Clip: new(ui.Rect{X: 12.75, Y: 10.25, Width: 64.5, Height: 17.25})},
		{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 19, Y: 11, Width: 105, Height: 38}, RoundedRect: ui.RoundedRect{Radius: 9},
			Color: ui.Color{R: 37, G: 55, B: 244, A: 171}, Clip: new(ui.Rect{X: 24.5, Y: 14.5, Width: 94, Height: 26.75})},
		{Type: ui.PaintText, Rect: ui.Rect{X: 91, Y: 25}, Text: string(icons.IconSearch), FontPath: icons.FontIdentifier, FontSize: 18,
			Color: ui.Color{R: 255, G: 183, B: 44, A: 210}, Clip: new(ui.Rect{X: 94.75, Y: 32.5, Width: 30, Height: 28})},
		{Type: ui.PaintText, Rect: ui.Rect{X: 113, Y: 43}, Text: string(icons.IconCheck), FontPath: icons.FontIdentifier, FontSize: 18,
			Color: ui.Color{R: 85, G: 156, B: 220, A: 255}},
		{Type: ui.PaintText, Text: "Outside clip", FontSize: 20, Color: ui.Color{R: 255, A: 255},
			Clip: new(ui.Rect{X: 128, Width: 16, Height: 16})},
	}
	bounds := image.Rect(0, 0, r.width, r.height)
	layers, err := referenceGPUPaintLayers(bounds, commands)
	if err != nil {
		return err
	}
	reversed, reversedLayers := slices.Clone(commands), slices.Clone(layers)
	slices.Reverse(reversed)
	slices.Reverse(reversedLayers)
	many := repeatedFontPaintCommands()
	manyLayers, err := referenceGPUPaintLayers(bounds, many)
	if err != nil {
		return err
	}
	var initial *image.RGBA
	var saved []byte
	var forward *image.RGBA
	for i, frame := range []struct {
		commands []ui.PaintCommand
		layers   []gpuPaintTestLayer
	}{{commands, layers}, {reversed, reversedLayers}, {}, {commands, layers}, {many, manyLayers}} {
		if i == 4 {
			// A refused preflight must not replace the live cache or poison this frame.
			engine := renderer.atlas.engine
			pixels, err := renderer.render(fontPressurePaintCommands())
			if pixels != nil || err == nil || !strings.Contains(err.Error(), "font key limit (16)") ||
				renderer.atlas == nil || renderer.atlas.engine != engine {
				return fmt.Errorf("over-budget fonts were not refused before native work: %v", err)
			}
		}
		got, err := renderer.render(frame.commands)
		if err != nil {
			return fmt.Errorf("frame %d: %w", i, err)
		}
		if i == 2 && renderer.textStats != (gpuPaintTextStats{}) {
			return fmt.Errorf("empty frame recorded text work: %+v", renderer.textStats)
		}
		if i == 4 && renderer.textStats.draws != (len(many)-1)/2 {
			return fmt.Errorf("interleaved rectangles did not preserve text draw barriers: %+v", renderer.textStats)
		}
		if got.Bounds() != bounds || got.Stride != r.width*4 || len(got.Pix) != r.width*r.height*4 {
			return fmt.Errorf("frame %d: unexpected readback layout: bounds %v, stride %d, bytes %d", i, got.Bounds(), got.Stride, len(got.Pix))
		}
		if i == 0 {
			initial, saved = got, bytes.Clone(got.Pix)
		} else if !bytes.Equal(initial.Pix, saved) || bytes.Equal(got.Pix, saved) != (i == 3) {
			return fmt.Errorf("frame %d: changed paint or replay did not preserve independent readbacks", i)
		}
		want := referenceGPUPaintComposite(bounds, frame.layers)
		if i == 0 {
			forward = want
		}
		for y := range r.height {
			for x := range r.width {
				gp, wp := got.RGBAAt(x, y), want.RGBAAt(x, y)
				// Allow one RGBA8 step per contributing blend and one per
				// contributing atlas layer for sampling. Clear pixels are exact.
				steps := 0
				for _, layer := range frame.layers {
					if layer.coverage.AlphaAt(x, y).A != 0 {
						steps++
						if layer.text {
							steps++
						}
					}
				}
				delta := gpuPaintPixelDelta(gp, wp)
				r.maxDelta = max(r.maxDelta, delta)
				if delta > steps || (gp.A == 0) != (wp.A == 0) {
					return fmt.Errorf("frame %d pixel (%d,%d) = %v; want %v (delta %d, allowed %d)", i, x, y, gp, wp, delta, steps)
				}
				if i == 1 && layers[0].coverage.AlphaAt(x, y).A != 0 && layers[1].coverage.AlphaAt(x, y).A != 0 &&
					layers[2].coverage.AlphaAt(x, y).A != 0 && gpuPaintPixelDelta(forward.RGBAAt(x, y), wp) > 2*steps {
					r.orderPixels++
				}
			}
		}
		r.frames++
	}
	if r.orderPixels == 0 {
		return fmt.Errorf("fixture has no rect–text–rect overlap distinguishable under the pixel tolerance")
	}
	r.repeatedRuns = (len(many) - 1) / 2
	if err := r.checkFontSizes(renderer); err != nil {
		return err
	}
	if err := r.checkEffects(renderer); err != nil {
		return err
	}
	if err := checkBitmapPixels(renderer); err != nil {
		return err
	}
	slicesRenderer, err := newGPUPaintRenderer(abi, device, sliceWidth, sliceHeight)
	if err != nil {
		return err
	}
	err = checkSlicePixels(slicesRenderer, nil)
	slicesRenderer.close()
	if err != nil {
		return err
	}
	if err := checkSkinCorners(abi, device); err != nil {
		return err
	}
	if err := checkGPUPaths(renderer); err != nil {
		return err
	}
	if err := checkApplicationFonts(renderer); err != nil {
		return err
	}
	if err := r.checkPaintVertexLimit(abi, device); err != nil {
		return err
	}
	renderer.close()
	renderer.close()
	if err := r.checkLargeClock(abi, device); err != nil {
		return fmt.Errorf("512 px clock: %w", err)
	}
	if ttf.WasInit() != initialTTF {
		return fmt.Errorf("sdl3 gpu: paint teardown left SDL_ttf initialization count at %d, want %d", ttf.WasInit(), initialTTF)
	}
	if _, err := renderer.render(nil); err == nil {
		return fmt.Errorf("sdl3 gpu: closed paint renderer accepted a frame")
	}
	if _, err := renderer.measureText("Weld", "", 20); err == nil {
		return fmt.Errorf("sdl3 gpu: closed paint renderer accepted measurement")
	}
	r.workload, err = checkGPUScrollWorkload(abi, device)
	return err
}

func fontPressurePaintCommands() []ui.PaintCommand {
	commands := make([]ui.PaintCommand, 17)
	for i := range commands {
		commands[i] = ui.PaintCommand{Type: ui.PaintText, Text: "A", FontSize: 8 + float32(i), Color: ui.Color{A: 255}}
	}
	return commands
}

func repeatedFontPaintCommands() []ui.PaintCommand {
	const runs = 24
	commands := make([]ui.PaintCommand, 0, 2*runs+1)
	for i := range runs {
		// The first two text commands share a texture and scissor; the
		// intervening rectangle must still prevent coalescing them.
		pos := i
		if i == 1 {
			pos = 0
		}
		x, y := float32(pos%8*16), float32(pos/8*20)
		text := ui.PaintCommand{Type: ui.PaintText, Text: "A", FontSize: 20, Rect: ui.Rect{X: x, Y: y},
			Color: ui.Color{R: 30, G: 220, B: 100, A: 230}, Clip: new(ui.Rect{X: x + 2.75, Y: y, Width: 9.5, Height: 20})}
		rect := ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{X: x + 4, Y: y + 7, Width: 11, Height: 11},
			Color: ui.Color{R: 200, G: 40, B: 150, A: 180}}
		commands = append(commands, rect, text)
	}
	// The CPU oracle verifies that this final command had ink before clipping.
	return append(commands, ui.PaintCommand{Type: ui.PaintText, Text: "A", FontSize: 20, Color: ui.Color{A: 255},
		Clip: new(ui.Rect{X: 128, Width: 16, Height: 16})})
}

func (r *gpuPaintTestResult) checkPaintVertexLimit(abi *gpuABI, device *sdl.GPUDevice) error {
	limitFrame := gpuPaintTestResult{width: r.width, height: 256}
	renderer, err := newGPUPaintRenderer(abi, device, limitFrame.width, limitFrame.height)
	if err != nil {
		return err
	}
	defer renderer.close()

	// Sixteen 256-glyph runs emit exactly 24,576 expanded vertices.
	// Off-target glyphs still count: the GPU reads their vertices.
	commands := make([]ui.PaintCommand, 16, 17)
	for i := range commands {
		commands[i] = ui.PaintCommand{Type: ui.PaintText, Text: strings.Repeat("I", 256), FontSize: 8,
			Rect: ui.Rect{Y: float32(i * 16)}, Color: ui.Color{R: 255, G: 255, B: 255, A: 255}}
	}
	if err := limitFrame.checkSizedFontFrame(renderer, commands); err != nil {
		return fmt.Errorf("at the expanded vertex limit: %w", err)
	}
	r.fontFrames += limitFrame.fontFrames
	r.fontMeasurements += limitFrame.fontMeasurements
	if stats := renderer.textStats; stats.vertexUploads != 1 || stats.uploadedVertices != 24576 {
		return fmt.Errorf("at the expanded vertex limit: unexpected upload %+v", stats)
	}
	extra := commands[0]
	extra.Text = "I"
	pixels, err := renderer.render(append(commands, extra))
	if pixels != nil || err == nil || !strings.Contains(err.Error(), "command 16: sdl3 gpu: expanded atlas vertex limit (24576) exceeded") {
		return fmt.Errorf("excess vertices were not explicitly refused: %v", err)
	}
	return nil
}

type gpuPaintTestLayer struct {
	coverage *image.Alpha
	tint     ui.Color
	text     bool
}

// The oracle rasterizes each command to a coverage mask, using corner-circle
// CPU geometry or standalone SDL_ttf surfaces from separately opened fonts.
// It does not use GPU preparation, atlas geometry, uniforms or scissors.
func referenceGPUPaintLayers(bounds image.Rectangle, commands []ui.PaintCommand) ([]gpuPaintTestLayer, error) {
	var regular, icon gpuAtlasFont
	defer regular.close()
	defer icon.close()
	if err := regular.open(goregular.TTF, 20); err != nil {
		return nil, err
	}
	if err := icon.open(icons.FontTTF, 18); err != nil {
		return nil, err
	}
	layers := make([]gpuPaintTestLayer, 0, len(commands))
	for i, cmd := range commands {
		mask := image.NewAlpha(bounds)
		if cmd.Type == ui.PaintText {
			font := regular.font
			if cmd.FontPath == icons.FontIdentifier {
				font = icon.font
			}
			unclipped := image.NewRGBA(bounds)
			_, _, err := referenceGPUAtlasRun(unclipped, font, gpuAtlasRun{text: cmd.Text,
				origin: image.Pt(int(cmd.Rect.X), int(cmd.Rect.Y)), tint: color.NRGBA{A: 255}})
			if err != nil {
				return nil, fmt.Errorf("reference command %d: %w", i, err)
			}
			visible, clipped := 0, 0
			for y := range bounds.Dy() {
				for x := range bounds.Dx() {
					a := unclipped.RGBAAt(x, y).A
					if a == 0 {
						continue
					}
					if clip := cmd.Clip; clip != nil {
						x, y := float64(x)+0.5-float64(clip.X), float64(y)+0.5-float64(clip.Y)
						if x < 0 || y < 0 || x >= float64(clip.Width) || y >= float64(clip.Height) {
							clipped++
							continue
						}
					}
					visible++
					mask.SetAlpha(x, y, color.Alpha{A: a})
				}
			}
			hidden := i == len(commands)-1
			if (visible == 0) != hidden || cmd.Clip != nil && clipped == 0 {
				return nil, fmt.Errorf("command %d: ineffective fixture (visible=%d clipped=%d)", i, visible, clipped)
			}
		} else {
			opaque := cmd
			opaque.Color.A = 255
			for y := range bounds.Dy() {
				for x := range bounds.Dx() {
					pixel, _ := referenceGPURectPixel([]ui.PaintCommand{opaque}, x, y)
					mask.SetAlpha(x, y, color.Alpha{A: pixel[3]})
				}
			}
		}
		layers = append(layers, gpuPaintTestLayer{mask, cmd.Color, cmd.Type == ui.PaintText})
	}
	return layers, nil
}

func referenceGPUPaintComposite(bounds image.Rectangle, layers []gpuPaintTestLayer) *image.RGBA {
	pixels := image.NewRGBA(bounds)
	for _, layer := range layers {
		for y := range bounds.Dy() {
			for x := range bounds.Dx() {
				alpha := float64(layer.coverage.AlphaAt(x, y).A) * float64(layer.tint.A) / (255 * 255)
				off := pixels.PixOffset(x, y)
				for c, src := range [...]uint8{layer.tint.R, layer.tint.G, layer.tint.B, 255} {
					pixels.Pix[off+c] = uint8(math.Round(alpha*float64(src) + (1-alpha)*float64(pixels.Pix[off+c])))
				}
			}
		}
	}
	return pixels
}

func gpuPaintPixelDelta(got, want color.RGBA) int {
	return int(max(math.Abs(float64(int(got.R)-int(want.R))), math.Abs(float64(int(got.G)-int(want.G))),
		math.Abs(float64(int(got.B)-int(want.B))), math.Abs(float64(int(got.A)-int(want.A)))))
}
