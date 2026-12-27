package sdl3

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"runtime"
	"testing/fstest"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
)

type applicationFontRun struct {
	command ui.PaintCommand
	data    []byte
}

func (run applicationFontRun) load() (ui.Font, error) {
	const name = "fixture.ttf"
	return ui.LoadFontFS(fstest.MapFS{name: {Data: run.data}}, name)
}

func checkApplicationFonts(renderer *gpuPaintRenderer) error {
	const size = 16
	runs := []applicationFontRun{
		{ui.PaintCommand{Type: ui.PaintText, FontPath: "app-bold", FontSize: size, Text: "Wiii", Rect: ui.Rect{X: 2, Y: 2}, Color: ui.Color{R: 255, A: 255}}, gobold.TTF},
		{ui.PaintCommand{Type: ui.PaintText, FontPath: "app-mono", FontSize: size, Text: "Wiii", Rect: ui.Rect{X: 2, Y: 2}, Color: ui.Color{G: 255, A: 192}}, gomono.TTF},
		{ui.PaintCommand{Type: ui.PaintText, FontPath: "app-icons", FontSize: size, Text: string(icons.IconSearch), Rect: ui.Rect{X: 48, Y: 2}, Color: ui.Color{B: 255, A: 255}}, icons.FontTTF},
		{ui.PaintCommand{Type: ui.PaintText, FontPath: "app-bold-alias", FontSize: size, Text: "Wiii", Rect: ui.Rect{X: 2, Y: 16}, Color: ui.Color{R: 255, A: 255}}, gobold.TTF},
	}
	fonts := make(map[string]ui.Font, len(runs))
	commands := make([]ui.PaintCommand, len(runs))
	for i, run := range runs {
		// Load each name separately; sharing one Go handle would not test
		// whether the backend recognizes independently loaded identical bytes.
		font, err := run.load()
		if err != nil {
			return fmt.Errorf("sdl3 test: load %q: %w", run.command.FontPath, err)
		}
		fonts[run.command.FontPath] = font
		commands[i] = run.command
	}
	snapshot, err := snapshotFonts(fonts, 0)
	if err != nil {
		return fmt.Errorf("sdl3 test: snapshot application fonts: %w", err)
	}
	previous := renderer.preparation.fonts
	renderer.preparation.fonts = snapshot
	defer func() { renderer.preparation.fonts = previous }()

	proof := applicationFontProof{renderer: renderer, runs: runs}
	first, fonts1x, err := proof.checkGPUFrame(commands, 1)
	if err != nil {
		return fmt.Errorf("sdl3 test: application fonts at 1x: %w", err)
	}
	larger, fonts2x, err := proof.checkGPUFrame(commands, 2)
	if err != nil {
		return fmt.Errorf("sdl3 test: application fonts at 2x: %w", err)
	}
	for i, font := range fonts1x {
		if font == fonts2x[i] {
			return fmt.Errorf("sdl3 test: %q reused the 1x native font at 2x", commands[i].FontPath)
		}
	}
	if bytes.Equal(first.Pix, larger.Pix) {
		return fmt.Errorf("sdl3 test: application font readback did not change at 2x")
	}
	// Swap only the names: the independently loaded byte alias must reuse
	// the original 1x native face and produce exactly the same pixels.
	commands[0].FontPath, commands[3].FontPath = commands[3].FontPath, commands[0].FontPath
	replay, replayFonts, err := proof.checkGPUFrame(commands, 1)
	if err != nil {
		return fmt.Errorf("sdl3 test: application font alias replay: %w", err)
	}
	for i, font := range fonts1x {
		if font != replayFonts[i] {
			return fmt.Errorf("sdl3 test: %q reopened a resident 1x font", commands[i].FontPath)
		}
	}
	if !bytes.Equal(first.Pix, replay.Pix) {
		return fmt.Errorf("sdl3 test: application font alias replay changed the 1x readback")
	}
	return nil
}

type applicationFontProof struct {
	renderer *gpuPaintRenderer
	runs     []applicationFontRun
}

func (p applicationFontProof) checkGPUFrame(commands []ui.PaintCommand, scale int) (*image.RGBA, []*ttf.Font, error) {
	r := p.renderer
	width, height := r.frame.width, r.frame.height
	physical := image.Pt(int(width), int(height))
	var draws []gpuPaintDraw
	defer r.preparation.reset()
	if scale == 1 {
		var err error
		draws, err = r.prepare(commands)
		if err != nil {
			return nil, nil, err
		}
	} else {
		factor := float32(scale)
		size := ui.Size{Width: float32(width) / factor, Height: float32(height) / factor}
		paintScale, err := newGPUPaintScale(size, physical)
		if err != nil {
			return nil, nil, err
		}
		if err := r.preparation.prepare(commands, width, height, &paintScale); err != nil {
			return nil, nil, err
		}
		draws = r.preparation.draws
	}
	if len(draws) != len(commands) {
		return nil, nil, fmt.Errorf("prepared %d text runs, want %d", len(draws), len(commands))
	}
	got, err := r.renderDraws(draws)
	if err != nil {
		return nil, nil, err
	}
	bounds := image.Rectangle{Max: physical}
	if got.Bounds() != bounds {
		return nil, nil, fmt.Errorf("readback bounds %v, want %v", got.Bounds(), bounds)
	}
	want := image.NewRGBA(bounds)
	fonts := make([]*ttf.Font, len(draws))
	for i, cmd := range commands {
		fonts[i] = r.atlas.fontFor(draws[i].font)
		if err := p.checkGPURun(want, cmd, p.runs[i].data, fonts[i], scale); err != nil {
			return nil, nil, fmt.Errorf("font %q: %w", cmd.FontPath, err)
		}
	}
	if fonts[0] != fonts[3] || fonts[0] == fonts[1] || fonts[0] == fonts[2] || fonts[1] == fonts[2] {
		return nil, nil, fmt.Errorf("identical font bytes did not alias or different faces shared a native font")
	}
	var overlap bool
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			gp, wp := got.RGBAAt(x, y), want.RGBAAt(x, y)
			// Red and green share an origin. Require actual overlap so the
			// independent CPU composition also detects a draw-order error.
			overlap = overlap || wp.R > 12 && wp.G > 12
			// Allow a sampling and blend rounding step per overlapping run.
			if delta := gpuPaintPixelDelta(gp, wp); delta > 4 || wp.A == 0 && delta != 0 {
				return nil, nil, fmt.Errorf("pixel (%d,%d) = %v; want %v (delta %d)", x, y, gp, wp, delta)
			}
		}
	}
	if !overlap {
		return nil, nil, fmt.Errorf("application font fixture did not produce overlapping ink")
	}
	return got, fonts, nil
}

func (p applicationFontProof) checkGPURun(want *image.RGBA, cmd ui.PaintCommand, data []byte, loaded *ttf.Font, scale int) error {
	pixels := cmd.FontSize * float32(scale)
	var cpu nativeFont
	defer cpu.close()
	if err := cpu.open(data, pixels); err != nil {
		return err
	}
	if loaded == nil {
		return fmt.Errorf("paint did not load a native font")
	}
	if size := ttf.GetFontSize(loaded); size != pixels {
		return fmt.Errorf("native font size %g, want %g physical pixels", size, pixels)
	}
	family, style := ttf.GetFontFamilyName(loaded), ttf.GetFontStyleName(loaded)
	if family != ttf.GetFontFamilyName(cpu.font) || style != ttf.GetFontStyleName(cpu.font) {
		return fmt.Errorf("loaded native face %q %q, want %q %q", family, style, ttf.GetFontFamilyName(cpu.font), ttf.GetFontStyleName(cpu.font))
	}
	for _, glyph := range cmd.Text {
		if !ttf.FontHasGlyph(loaded, glyph) {
			return fmt.Errorf("native face does not contain %U", glyph)
		}
	}
	var width, height int32
	if !ttf.GetStringSize(cpu.font, cmd.Text, uint64(len(cmd.Text)), &width, &height) || width <= 0 || height <= 0 {
		return fmt.Errorf("sdl3 test: could not measure independent reference text: %s", sdl.GetError())
	}
	measured, err := p.renderer.measureText(cmd.Text, cmd.FontPath, pixels)
	if err != nil {
		return err
	}
	if measured != (ui.Size{Width: float32(width), Height: float32(height)}) {
		return fmt.Errorf("measurement %v, want %dx%d", measured, width, height)
	}
	measuredFont, err := p.renderer.textFont(cmd.Text, cmd.FontPath, pixels)
	if err != nil {
		return err
	}
	if measuredFont != loaded {
		return fmt.Errorf("measurement did not reuse the native paint font")
	}
	visible, _, err := referenceGPUAtlasRun(want, cpu.font, gpuAtlasRun{
		text: cmd.Text, origin: image.Pt(int(cmd.Rect.X)*scale, int(cmd.Rect.Y)*scale),
		tint: color.NRGBA{R: cmd.Color.R, G: cmd.Color.G, B: cmd.Color.B, A: cmd.Color.A},
	})
	if err != nil {
		return err
	}
	if visible == 0 {
		return fmt.Errorf("independent rasterizer produced no visible ink")
	}
	return nil
}

var _ = Describe("Registered application fonts on the SDL renderer", func() {
	It("shapes, measures, paints, and closes native CFF and TrueType fonts", func() {
		cff, err := ui.LoadFontFS(os.DirFS("../../ui/testdata/font"), "CFFTest.otf")
		Expect(err).NotTo(HaveOccurred())
		bold, err := (applicationFontRun{data: gobold.TTF}).load()
		Expect(err).NotTo(HaveOccurred())

		// SDL ownership, all native calls, and cleanup stay on one thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		initialTTF := ttf.WasInit()
		p, err := NewPlatformWithOptions(PlatformOptions{
			Title: "application font proof", Width: 140, Height: 48, Backend: BackendRenderer,
			Fonts: map[string]ui.Font{"app-cff": cff, "app-bold": bold},
		})
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))

		commands := []ui.PaintCommand{
			{Type: ui.PaintText, FontPath: "app-cff", FontSize: 24, Text: "Q10", Rect: ui.Rect{X: 4, Y: 4}, Color: ui.Color{R: 255, A: 255}},
			{Type: ui.PaintText, FontPath: "app-bold", FontSize: 24, Text: "AéB", Rect: ui.Rect{X: 72, Y: 4}, Color: ui.Color{G: 255, A: 255}},
		}
		for _, cmd := range commands {
			layout, err := p.ShapeText(cmd.Text, cmd.FontPath, cmd.FontSize)
			Expect(err).NotTo(HaveOccurred(), cmd.FontPath)
			Expect(p.MeasureText(cmd.Text, cmd.FontPath, cmd.FontSize)).To(Equal(layout.Size), cmd.FontPath)
			Expect(layout.Size.Width).To(BeNumerically(">", 0), cmd.FontPath)
			Expect(layout.Size.Height).To(BeNumerically(">", 0), cmd.FontPath)
			Expect(layout.Clusters).To(HaveLen(3), cmd.FontPath)
			Expect(layout.Clusters[2].Start).To(Equal(len(cmd.Text)-1), cmd.FontPath)
			Expect(layout.Clusters[2].End).To(Equal(len(cmd.Text)), cmd.FontPath)
		}
		frame, err := p.DrawFrame(ui.Color{A: 255}, commands, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(frame.Presented).To(BeTrue())
		Expect(frame.Screenshot).NotTo(BeNil())
		var cffInk, boldInk bool
		for y := range 48 {
			for x := range 140 {
				pixel := frame.Screenshot.RGBAAt(x, y)
				cffInk = cffInk || x < 72 && pixel.R != 0
				boldInk = boldInk || x >= 72 && pixel.G != 0
			}
		}
		Expect(cffInk).To(BeTrue(), "registered CFF text must paint red ink")
		Expect(boldInk).To(BeTrue(), "registered TrueType text must paint green ink")

		missing := commands[0]
		missing.FontPath = "app-missing"
		_, err = p.ShapeText(missing.Text, missing.FontPath, missing.FontSize)
		Expect(err).To(MatchError(ContainSubstring(missing.FontPath)))
		_, err = p.MeasureText(missing.Text, missing.FontPath, missing.FontSize)
		Expect(err).To(MatchError(ContainSubstring(missing.FontPath)))
		Expect(p.Render([]ui.PaintCommand{missing})).To(MatchError(ContainSubstring(missing.FontPath)))

		for _, name := range []string{"", "app\x00bold"} {
			// Validate registration names before trying to take SDL ownership
			// from the live platform.
			invalid, err := NewPlatformWithOptions(PlatformOptions{
				Title: "invalid font name", Width: 32, Height: 32, Backend: BackendRenderer,
				Fonts: map[string]ui.Font{name: bold},
			})
			Expect(invalid).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring("font")), "registration name %q", name)
		}

		text := p.text
		Expect(text.fonts).To(HaveLen(2))
		var native []*nativeFont
		var families []string
		var styles []string
		for _, cached := range text.fonts {
			Expect(cached.font).NotTo(BeNil())
			Expect(cached.stream).NotTo(BeNil())
			native = append(native, cached)
			families = append(families, ttf.GetFontFamilyName(cached.font))
			styles = append(styles, ttf.GetFontStyleName(cached.font))
		}
		Expect(families).To(ContainElement("CFFTest"))
		Expect(styles).To(ContainElement("Bold"))
		Expect(p.Close()).To(Succeed())
		Expect(p.fonts).To(BeNil())
		Expect(p.text).To(BeNil())
		Expect(text.engine).To(BeNil())
		Expect(text.fonts).To(BeNil())
		for _, cached := range native {
			Expect(cached.font).To(BeNil())
			Expect(cached.stream).To(BeNil())
		}
		Expect(ttf.WasInit()).To(Equal(initialTTF))
	})
})
