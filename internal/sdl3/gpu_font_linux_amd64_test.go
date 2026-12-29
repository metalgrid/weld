package sdl3

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// CPU reference fixtures open their own font handles, outside the atlas cache.
type gpuAtlasFont = nativeFont

var _ = Describe("GPU paint fonts", func() {
	DescribeTable("keeps face identities separate at the same effective size", func(size float32) {
		regular, err := newGPUFontKey(GoRegularFontIdentifier, size)
		Expect(err).NotTo(HaveOccurred())
		legacy, err := newGPUFontKey("", size)
		Expect(err).NotTo(HaveOccurred())
		Expect(legacy).To(Equal(regular))
		mono, err := newGPUFontKey(GoMonoFontIdentifier, size)
		Expect(err).NotTo(HaveOccurred())
		icon, err := newGPUFontKey(icons.FontIdentifier, size)
		Expect(err).NotTo(HaveOccurred())
		Expect(mono.size64).To(Equal(regular.size64))
		Expect(icon.size64).To(Equal(regular.size64))
		Expect(map[gpuFontKey]struct{}{regular: {}, mono: {}, icon: {}}).To(HaveLen(3))
	},
		Entry("minimum", float32(6)),
		Entry("fractional", float32(18.5)),
		Entry("maximum", float32(512)),
	)

	It("rounds sizes to the native 1/64-pixel size", func() {
		regular, err := newGPUFontKey("", 18.5)
		Expect(err).NotTo(HaveOccurred())
		same, err := newGPUFontKey("", 18.501)
		Expect(err).NotTo(HaveOccurred())
		Expect(same).To(Equal(regular))
		next, err := newGPUFontKey("", 18.5078125)
		Expect(err).NotTo(HaveOccurred())
		Expect(next.size64).To(Equal(regular.size64 + 1))
	})

	It("accepts bounded physical sizes and single-line whitespace before native work", func() {
		r := gpuPaintRenderer{frame: &gpuFrame{width: 30, height: 20}}
		ink := ui.Color{A: 255}
		draws, err := r.prepare([]ui.PaintCommand{
			{Type: ui.PaintText, Text: "A", FontSize: 6, Color: ink},
			{Type: ui.PaintText, Text: string(icons.IconSearch), FontPath: icons.FontIdentifier, FontSize: 20, Color: ink},
			{Type: ui.PaintText, Text: "A", FontSize: 18, Color: ink},
			{Type: ui.PaintText, Text: "A", FontSize: 512, Color: ink},
			{Type: ui.PaintText, Text: "A", FontSize: 23.75, Color: ink},
			{Type: ui.PaintText, Text: " \t\u00a0", FontPath: icons.FontIdentifier, FontSize: 128, Color: ink},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(HaveLen(5))
		Expect(draws[0].font.size64).To(Equal(uint16(6 * 64)))
		Expect(draws[1].font.face).To(Equal(gpuAtlasIcons))
		Expect(draws[3].font.size64).To(Equal(uint16(512 * 64)))
		Expect(draws[4].font.size64).To(Equal(uint16(23.75 * 64)))
	})
})

func (r *gpuPaintTestResult) checkFontSizes(renderer *gpuPaintRenderer) error {
	white := ui.Color{R: 255, G: 255, B: 255, A: 255}
	sized := []ui.PaintCommand{
		{Type: ui.PaintText, Text: "Ag", FontSize: 6, Rect: ui.Rect{X: 2, Y: 2}, Color: white},
		{Type: ui.PaintText, Text: "Ag", FontSize: 17.625, Rect: ui.Rect{X: 2, Y: 12}, Color: white},
		{Type: ui.PaintText, Text: string(icons.IconCheck), FontPath: icons.FontIdentifier, FontSize: 17.625, Rect: ui.Rect{X: 4, Y: 36}, Color: white},
		{Type: ui.PaintText, Text: string(icons.IconSearch), FontPath: icons.FontIdentifier, FontSize: 128, Rect: ui.Rect{X: 32, Y: -24}, Color: white},
	}
	if err := r.checkSizedFontFrame(renderer, sized); err != nil {
		return fmt.Errorf("sized text frame: %w", err)
	}
	// Use the same size for all faces so that a cache keyed only by size
	// cannot pass the independent CPU measurements or pixel comparison.
	faces := []ui.PaintCommand{
		{Type: ui.PaintText, Text: "Wiii", FontPath: GoRegularFontIdentifier, FontSize: 17.625, Rect: ui.Rect{X: 2, Y: 2}, Color: white},
		{Type: ui.PaintText, Text: "Wiii", FontPath: GoMonoFontIdentifier, FontSize: 17.625, Rect: ui.Rect{X: 2, Y: 28}, Color: white},
		{Type: ui.PaintText, Text: string(icons.IconCheck), FontPath: icons.FontIdentifier, FontSize: 17.625, Rect: ui.Rect{X: 80, Y: 2}, Color: white},
	}
	if err := r.checkSizedFontFrame(renderer, faces); err != nil {
		return fmt.Errorf("same-size faces frame: %w", err)
	}
	if err := r.checkSizedFontFrame(renderer, []ui.PaintCommand{{Type: ui.PaintText, Text: "   ", FontSize: 41.5, Color: white}}); err != nil {
		return fmt.Errorf("whitespace-only frame: %w", err)
	}

	key, err := newGPUFontKey("", 17.625)
	if err != nil {
		return err
	}
	font := renderer.atlas.fontFor(key)
	if _, err := renderer.measureText("Ag", GoRegularFontIdentifier, 17.626); err != nil || font == nil || renderer.atlas.fontFor(key) != font {
		return fmt.Errorf("nearby measurement did not reuse the effective paint size: %v", err)
	}

	// The oldest fixture font appears last, after enough new requests that
	// a cache admitting runs one by one could evict a font needed by this batch.
	pressure := make([]ui.PaintCommand, gpuFontCapacity)
	for i := range pressure {
		pressure[i] = ui.PaintCommand{Type: ui.PaintText, Text: "I", FontSize: 8.25 + float32(i)/2,
			Rect: ui.Rect{X: float32(i%8*15 + 2), Y: float32(i/8*26 + 2)}, Color: white}
	}
	pressure[len(pressure)-1].FontSize = 6
	if err := r.checkSizedFontFrame(renderer, pressure); err != nil {
		return fmt.Errorf("full font-cache frame: %w", err)
	}
	if len(renderer.atlas.fonts) != gpuFontCapacity || renderer.atlas.fontFor(key) != nil {
		return errors.New("full font-cache frame did not evict the earlier size")
	}

	// A failed recording callback must not leave the renderer in use or
	// allow a measurement to evict a font while the current texts are alive.
	draws, err := renderer.prepare(pressure)
	if err != nil {
		return err
	}
	abort := errors.New("fixture aborted before recording")
	if err := renderer.withPaint(draws, bitmapFrame{}, sdl.FColor{}, func(func(*sdl.GPUCommandBuffer) error) error {
		if _, err := renderer.measureText("Ag", "", 77.5); err == nil || !strings.Contains(err.Error(), "while paint is in use") {
			return fmt.Errorf("active font batch did not reject measurement: %v", err)
		}
		return abort
	}); !errors.Is(err, abort) {
		return fmt.Errorf("failed recording callback: %v", err)
	}
	if _, err := renderer.measureText("Ag", "", 77.5); err != nil {
		return fmt.Errorf("measurement after failed recording callback: %w", err)
	}
	if renderer.atlas.engine != nil || len(renderer.atlas.fonts) != gpuFontCapacity || len(renderer.atlas.retained.entries) != 0 {
		return errors.New("measurement eviction did not invalidate the atlas engine")
	}
	if err := r.checkSizedFontFrame(renderer, sized); err != nil {
		return fmt.Errorf("sized text after eviction: %w", err)
	}
	if err := r.checkSizedFontFrame(renderer, faces); err != nil {
		return fmt.Errorf("same-size faces after eviction: %w", err)
	}
	if err := r.checkRetainedText(renderer); err != nil {
		return fmt.Errorf("retained text: %w", err)
	}

	// Submit real paint, but fail its fence wait. The idle drain must happen
	// inside the text batch; the failed renderer must not be used again.
	abi := *renderer.abi
	failure, err := newGPUPaintRenderer(&abi, renderer.frame.device, r.width, r.height)
	if err != nil {
		return err
	}
	defer failure.close()
	failure.frame.api.wait = func(*sdl.GPUDevice, bool, **sdl.GPUFence, uint32) bool { return false }
	waitIdle := abi.waitIdle
	cache := &failure.atlas.retained
	drained := false
	abi.waitIdle = func(device *sdl.GPUDevice) bool {
		drained = waitIdle(device) && failure.painting && len(cache.entries) != 0
		return drained
	}
	pixels, err := failure.render(sized)
	if pixels != nil || err == nil || !strings.Contains(err.Error(), "wait for offscreen readback fence") || !drained || failure.atlas != nil || len(cache.entries) != 0 {
		return fmt.Errorf("failed fence wait did not drain and close paint: drained=%t, err=%v", drained, err)
	}
	return nil
}

func (r *gpuPaintTestResult) checkLargeClock(abi *gpuABI, device *sdl.GPUDevice) error {
	frame := gpuPaintTestResult{width: 1600, height: 640}
	renderer, err := newGPUPaintRenderer(abi, device, frame.width, frame.height)
	if err != nil {
		return err
	}
	defer renderer.close()

	clock := ui.PaintCommand{
		Type: ui.PaintText, Text: "12:34", FontPath: GoMonoFontIdentifier, FontSize: 512,
		Rect: ui.Rect{X: 16, Y: 16}, Color: ui.Color{R: 255, G: 255, B: 255, A: 255},
	}
	if err := frame.checkSizedFontFrame(renderer, []ui.PaintCommand{clock}); err != nil {
		return err
	}
	font := renderer.atlas.fontFor(gpuFontKey{face: GoMonoFontIdentifier, size64: 512 * 64})
	if font == nil || ttf.GetFontSize(font) != 512 {
		return errors.New("paint did not cache a native 512 px Go Mono face")
	}
	r.fontFrames += frame.fontFrames
	r.fontMeasurements += frame.fontMeasurements
	return nil
}

func (r *gpuPaintTestResult) checkSizedFontFrame(renderer *gpuPaintRenderer, commands []ui.PaintCommand) error {
	got, err := renderer.render(commands)
	if err != nil {
		return err
	}
	want := image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	if got.Bounds() != want.Bounds() {
		return fmt.Errorf("readback bounds %v, want %v", got.Bounds(), want.Bounds())
	}
	for _, cmd := range commands {
		if err := r.checkSizedFontRun(renderer, want, cmd); err != nil {
			return fmt.Errorf("%q with face %q at %g px: %w", cmd.Text, cmd.FontPath, cmd.FontSize, err)
		}
	}
	if _, _, err := compareGPUAtlasPixels(got, want); err != nil {
		return err
	}
	r.fontFrames++
	return nil
}

func (r *gpuPaintTestResult) checkSizedFontRun(renderer *gpuPaintRenderer, want *image.RGBA, cmd ui.PaintCommand) error {
	var cpu nativeFont
	defer cpu.close()
	var data []byte
	switch cmd.FontPath {
	case "", GoRegularFontIdentifier:
		data = goregular.TTF
	case GoMonoFontIdentifier:
		data = gomono.TTF
	case icons.FontIdentifier:
		data = icons.FontTTF
	default:
		return fmt.Errorf("no CPU fixture for font %q", cmd.FontPath)
	}
	// Use the original fractional request, not the cache's key or font handle.
	if err := cpu.open(data, cmd.FontSize); err != nil {
		return err
	}
	count := uint64(len(cmd.Text))
	var w, h int32
	if !ttf.GetStringSize(cpu.font, cmd.Text, count, &w, &h) {
		return gpuFailure("measure independent CPU text", sdl.GetError())
	}
	got, err := renderer.measureText(cmd.Text, cmd.FontPath, cmd.FontSize)
	if err != nil {
		return err
	}
	if got != (ui.Size{Width: float32(w), Height: float32(h)}) || w <= 0 || h <= 0 {
		return fmt.Errorf("measurement %v, want %dx%d", got, w, h)
	}
	r.fontMeasurements++
	visible, _, err := referenceGPUAtlasRun(want, cpu.font, gpuAtlasRun{text: cmd.Text,
		origin: image.Pt(int(cmd.Rect.X), int(cmd.Rect.Y)), tint: color.NRGBA{R: 255, G: 255, B: 255, A: 255}})
	if err != nil {
		return err
	}
	if (visible == 0) != (strings.TrimSpace(cmd.Text) == "") {
		return fmt.Errorf("unexpected CPU ink count %d", visible)
	}
	return nil
}
