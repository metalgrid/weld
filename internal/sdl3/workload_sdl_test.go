package sdl3

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// cachedWorkloadSDL borrows a Platform but owns its text objects, font and text
// engine. Use it on the SDL thread, keep renderer configuration fixed after
// preparation, and close it before the Platform.
type cachedWorkloadSDL struct {
	platform *Platform
	workload *scrollWorkload
	text     textRenderer
	labels   [workloadLabels]*ttf.Text
	ownsTTF  bool // The offscreen benchmark has no Platform session.
}

// prepareWorkloadSDL builds and updates one renderer text object per label.
// This does not draw, present or read back any frame.
func prepareWorkloadSDL(p *Platform, workload *scrollWorkload) (*cachedWorkloadSDL, error) {
	return prepareWorkloadSDLTarget(p, workload, nil)
}

// A non-nil target opts in to a fixed-size offscreen texture instead of the window.
func prepareWorkloadSDLTarget(p *Platform, workload *scrollWorkload, target *sdl.Texture) (_ *cachedWorkloadSDL, err error) {
	if p == nil || p.renderer == nil || (target == nil && p.window == nil) {
		return nil, errors.New("sdl3 workload: missing SDL window renderer")
	}
	base, err := workload.commands(0)
	if err != nil {
		return nil, err
	}
	if base[0] != (ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: workloadWidth, Height: workloadHeight}, Color: ui.Color{A: 255}}) {
		return nil, errors.New("sdl3 workload: unsupported background command")
	}
	// The cache is indexed by command order, so only position may vary
	// between corresponding commands. Check once, outside the draw phase.
	for offset := 1; offset < workloadOffsets; offset++ {
		commands, err := workload.commands(offset)
		if err != nil {
			return nil, err
		}
		for i, command := range commands {
			if i != 0 {
				command.Rect.Y += float32(offset)
			}
			if command != base[i] {
				return nil, fmt.Errorf("sdl3 workload: inconsistent command %d at offset %d", i, offset)
			}
		}
	}
	baseline := &cachedWorkloadSDL{platform: p, workload: workload}
	if err := baseline.checkTarget(target); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			baseline.close()
		}
	}()
	if p.session != nil {
		if err := p.session.ensureTTF(); err != nil {
			return nil, err
		}
	} else {
		if !ttf.Init() {
			return nil, fmt.Errorf("sdl3 workload: initialize SDL_ttf: %s", sdl.GetError())
		}
		baseline.ownsTTF = true
	}
	if err := baseline.text.initialize(p.renderer); err != nil {
		return nil, err
	}
	font, err := baseline.text.font("", workloadFont)
	if err != nil {
		return nil, err
	}
	for i, command := range base[1:] {
		if command.Type != ui.PaintText || command.FontPath != "" || command.FontSize != workloadFont || command.Text != fmt.Sprintf("%03d", i) {
			return nil, fmt.Errorf("sdl3 workload: unsupported label at index %d", i)
		}
		var width, height int32
		if !ttf.GetStringSize(font, command.Text, uint64(len(command.Text)), &width, &height) {
			return nil, fmt.Errorf("sdl3 workload: measure label %s: %s", command.Text, sdl.GetError())
		}
		if command.Rect.Width != float32(width) || command.Rect.Height != float32(height) {
			return nil, fmt.Errorf("sdl3 workload: label %s dimensions differ from SDL measurement", command.Text)
		}
		text := ttf.CreateText(baseline.text.engine, font, command.Text, uint64(len(command.Text)))
		if text == nil {
			return nil, fmt.Errorf("sdl3 workload: create label %s: %s", command.Text, sdl.GetError())
		}
		baseline.labels[i] = text
		color := command.Color
		if !ttf.SetTextColor(text, color.R, color.G, color.B, color.A) || !ttf.UpdateText(text) {
			return nil, fmt.Errorf("sdl3 workload: prepare label %s: %s", command.Text, sdl.GetError())
		}
	}
	return baseline, nil
}

func (b *cachedWorkloadSDL) checkTarget(target *sdl.Texture) error {
	p := b.platform
	if target != nil {
		return b.checkTextureTarget(target)
	}
	size, err := p.WindowSize()
	if err != nil {
		return err
	}
	var width, height int32
	var mode sdl.RendererLogicalPresentation
	var sx, sy float32
	var viewport sdl.Rect
	if !sdl.GetRenderLogicalPresentation(p.renderer, nil, nil, &mode) ||
		!sdl.GetRenderOutputSize(p.renderer, &width, &height) ||
		!sdl.GetRenderScale(p.renderer, &sx, &sy) ||
		!sdl.GetRenderViewport(p.renderer, &viewport) {
		return fmt.Errorf("sdl3 workload: inspect SDL renderer: %s", sdl.GetError())
	}
	if size != (ui.Size{Width: workloadWidth, Height: workloadHeight}) || width != workloadWidth || height != workloadHeight ||
		mode != sdl.LogicalPresentationDisabled || sx != 1 || sy != 1 || sdl.GetRenderTarget(p.renderer) != nil ||
		viewport != (sdl.Rect{W: workloadWidth, H: workloadHeight}) {
		return errors.New("sdl3 workload: requires a 1920×1080 1× window renderer with a full viewport")
	}
	return nil
}

func (b *cachedWorkloadSDL) checkTextureTarget(target *sdl.Texture) error {
	renderer := b.platform.renderer
	if sdl.GetRenderTarget(renderer) != target {
		return errors.New("sdl3 workload: expected SDL texture is not the active render target")
	}
	props := sdl.GetTextureProperties(target)
	var width, height int32
	var mode sdl.RendererLogicalPresentation
	var sx, sy float32
	var viewport sdl.Rect
	if props == 0 || !sdl.GetCurrentRenderOutputSize(renderer, &width, &height) ||
		!sdl.GetRenderLogicalPresentation(renderer, nil, nil, &mode) ||
		!sdl.GetRenderScale(renderer, &sx, &sy) || !sdl.GetRenderViewport(renderer, &viewport) {
		return fmt.Errorf("sdl3 workload: inspect SDL texture target: %s", sdl.GetError())
	}
	if width != workloadWidth || height != workloadHeight ||
		sdl.GetNumberProperty(props, sdl.PropTextureWidthNumber, 0) != workloadWidth ||
		sdl.GetNumberProperty(props, sdl.PropTextureHeightNumber, 0) != workloadHeight ||
		sdl.GetNumberProperty(props, sdl.PropTextureAccessNumber, -1) != int64(sdl.TextureAccessTarget) ||
		sdl.GetNumberProperty(props, sdl.PropTextureFormatNumber, 0) != int64(sdl.PixelFormatRGBA32) ||
		mode != sdl.LogicalPresentationDisabled || sx != 1 || sy != 1 ||
		viewport != (sdl.Rect{W: workloadWidth, H: workloadHeight}) {
		return errors.New("sdl3 workload: requires a 1920×1080 1× RGBA8 SDL target texture with a full viewport")
	}
	return nil
}

// draw replays a prepared offset using the same ordered commands and clip
// state as Platform.Render. It does not present or read pixels.
func (b *cachedWorkloadSDL) draw(offset int) (err error) {
	if b.platform == nil {
		return errors.New("sdl3 workload: SDL baseline is closed")
	}
	commands, err := b.workload.commands(offset)
	if err != nil {
		return err
	}
	p := b.platform
	defer func() {
		if !sdl.SetRenderClipRect(p.renderer, nil) {
			err = errors.Join(err, fmt.Errorf("sdl3 workload: reset clip: %s", sdl.GetError()))
		}
	}()
	for i, command := range commands {
		if clip := command.RenderClip(); clip != nil {
			if err := p.applyClip(clip); err != nil {
				return err
			}
		} else if !sdl.SetRenderClipRect(p.renderer, nil) {
			return fmt.Errorf("sdl3 workload: disable clip: %s", sdl.GetError())
		}
		switch {
		case i == 0 && command.Type == ui.PaintRect:
			if err := p.renderRect(command); err != nil {
				return err
			}
		case i > 0 && command.Type == ui.PaintText:
			if !ttf.DrawRendererText(b.labels[i-1], command.Rect.X, command.Rect.Y) {
				return fmt.Errorf("sdl3 workload: draw label %s: %s", command.Text, sdl.GetError())
			}
		default:
			return fmt.Errorf("sdl3 workload: unsupported paint command %d at index %d", command.Type, i)
		}
	}
	return nil
}

func (b *cachedWorkloadSDL) present() error {
	if b.platform == nil {
		return errors.New("sdl3 workload: SDL baseline is closed")
	}
	return b.platform.Present()
}

// readback returns a Go-owned RGBA image. Read after draw and before presenting
// if both operations are needed; SDL does not preserve the backbuffer on present.
func (b *cachedWorkloadSDL) readback() (*image.RGBA, error) {
	if b.platform == nil {
		return nil, errors.New("sdl3 workload: SDL baseline is closed")
	}
	surface := sdl.RenderReadPixels(b.platform.renderer, nil)
	if surface == nil {
		return nil, fmt.Errorf("sdl3 workload: read pixels: %s", sdl.GetError())
	}
	defer sdl.DestroySurface(surface)
	converted := sdl.ConvertSurface(surface, sdl.PixelFormatRGBA32)
	if converted == nil {
		return nil, fmt.Errorf("sdl3 workload: convert pixels: %s", sdl.GetError())
	}
	if converted != surface {
		defer sdl.DestroySurface(converted)
	}
	const rowBytes = workloadWidth * 4
	if converted.W != workloadWidth || converted.H != workloadHeight || converted.Pitch < rowBytes || converted.Pixels == nil {
		return nil, errors.New("sdl3 workload: unexpected readback surface")
	}
	img := image.NewRGBA(image.Rect(0, 0, workloadWidth, workloadHeight))
	pitch := int(converted.Pitch)
	pixels := unsafe.Slice((*byte)(converted.Pixels), pitch*workloadHeight)
	for row := range workloadHeight {
		copy(img.Pix[row*img.Stride:][:rowBytes], pixels[row*pitch:][:rowBytes])
	}
	return img, nil
}

func (b *cachedWorkloadSDL) close() {
	for i, text := range b.labels {
		if text != nil {
			ttf.DestroyText(text)
			b.labels[i] = nil
		}
	}
	b.text.close()
	if b.ownsTTF {
		ttf.Quit()
		b.ownsTTF = false
	}
	b.platform = nil
	b.workload = nil
}

var _ = Describe("Cached SDL scrolling baseline", func() {
	It("matches production screenshots, preserves clipped pixels and reuses native text", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatform("scrolling workload", workloadWidth, workloadHeight)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))

		workload, err := newScrollWorkload(p.MeasureText)
		Expect(err).NotTo(HaveOccurred())
		initCount := ttf.WasInit()
		baseline, err := prepareWorkloadSDL(p, workload)
		Expect(err).NotTo(HaveOccurred())
		defer baseline.close()
		Expect(ttf.WasInit()).To(Equal(initCount), "the baseline borrows the platform session's SDL_ttf reference")
		labels := baseline.labels
		seen := make(map[*ttf.Text]bool, workloadLabels)
		for _, label := range labels {
			Expect(label).NotTo(BeNil())
			Expect(seen[label]).To(BeFalse())
			seen[label] = true
		}

		path := filepath.Join(GinkgoT().TempDir(), "production.png")
		var first *image.RGBA
		for _, offset := range []int{0, 7, workloadOffsets - 1} {
			commands, err := workload.commands(offset)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.Render(commands)).To(Succeed())
			Expect(p.Screenshot(path)).To(Succeed())
			file, err := os.Open(path)
			Expect(err).NotTo(HaveOccurred())
			shot, decodeErr := png.Decode(file)
			Expect(file.Close()).To(Succeed())
			Expect(decodeErr).NotTo(HaveOccurred())
			Expect(shot.Bounds()).To(Equal(image.Rect(0, 0, 1920, 1080)))
			want := image.NewRGBA(shot.Bounds())
			draw.Draw(want, want.Bounds(), shot, shot.Bounds().Min, draw.Src)

			// Poison the old contents so a missing background or draw cannot
			// pass by reading back the previous production frame.
			Expect(p.Clear(255, 0, 255, 255)).To(Succeed())
			Expect(baseline.draw(offset)).To(Succeed())
			Expect(sdl.RenderClipEnabled(p.renderer)).To(BeFalse())
			got, err := baseline.readback()
			Expect(err).NotTo(HaveOccurred())
			Expect(bytes.Equal(got.Pix, want.Pix)).To(BeTrue(), "offset %d differs from production screenshot", offset)
			Expect(baseline.labels == labels).To(BeTrue())
			Expect(got.RGBAAt(0, 0)).To(Equal(color.RGBA{A: 255}))
			if first == nil {
				first = got
			} else {
				Expect(bytes.Equal(got.Pix, first.Pix)).To(BeFalse(), "scroll offset %d did not change pixels", offset)
			}
			Expect(baseline.present()).To(Succeed())
		}

		// Removing a single edge label's clip must reveal ink outside the
		// intersection while leaving some of the same label visible inside.
		frame, err := workload.commands(0)
		Expect(err).NotTo(HaveOccurred())
		unclipped := frame[21] // First column, second row: label 020.
		unclipped.Clip = nil
		Expect(p.Render([]ui.PaintCommand{frame[0], unclipped})).To(Succeed())
		visible, err := baseline.readback()
		Expect(err).NotTo(HaveOccurred())
		var hidden, kept int
		for y := 60; y < 80; y++ {
			for x := 32; x < 60; x++ {
				ink := visible.RGBAAt(x, y)
				if ink.R == 0 {
					continue
				}
				if x < 44 {
					Expect(first.RGBAAt(x, y)).To(Equal(color.RGBA{A: 255}))
					hidden++
				} else {
					Expect(first.RGBAAt(x, y)).To(Equal(ink))
					kept++
				}
			}
		}
		Expect(hidden).To(BeNumerically(">", 0))
		Expect(kept).To(BeNumerically(">", 0))

		baseline.close()
		Expect(baseline.labels == [workloadLabels]*ttf.Text{}).To(BeTrue())
		Expect(baseline.text.engine).To(BeNil())
		Expect(baseline.text.fonts).To(BeEmpty())
		Expect(ttf.WasInit()).To(Equal(initCount))
		Expect(baseline.draw(0)).To(MatchError(ContainSubstring("baseline is closed")))
		Expect(baseline.present()).To(MatchError(ContainSubstring("baseline is closed")))
		_, err = baseline.readback()
		Expect(err).To(MatchError(ContainSubstring("baseline is closed")))
		Expect(p.Render(frame)).To(Succeed())
		Expect(p.Present()).To(Succeed())
	})

	It("accepts only an explicitly selected full-size 1× texture", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatform("scrolling workload target", workloadWidth, workloadHeight)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		baseline := cachedWorkloadSDL{platform: p}
		target := sdl.CreateTexture(p.renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessTarget, workloadWidth, workloadHeight)
		Expect(target).NotTo(BeNil())
		defer sdl.DestroyTexture(target)
		Expect(baseline.checkTarget(target)).To(MatchError(ContainSubstring("not the active render target")))
		Expect(sdl.SetRenderTarget(p.renderer, target)).To(BeTrue())
		Expect(baseline.checkTarget(nil)).To(MatchError(ContainSubstring("window renderer")))
		Expect(baseline.checkTarget(target)).To(Succeed())
		Expect(sdl.SetRenderScale(p.renderer, 2, 1)).To(BeTrue())
		Expect(baseline.checkTarget(target)).To(MatchError(ContainSubstring("1× RGBA8 SDL target texture")))
		small := sdl.CreateTexture(p.renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessTarget, workloadWidth-1, workloadHeight)
		Expect(small).NotTo(BeNil())
		defer sdl.DestroyTexture(small)
		Expect(sdl.SetRenderTarget(p.renderer, small)).To(BeTrue())
		Expect(baseline.checkTarget(small)).To(MatchError(ContainSubstring("1920×1080")))
	})

	It("rejects unsupported renderer state and tears down partial preparation", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, err := prepareWorkloadSDL(nil, nil)
		Expect(err).To(MatchError(ContainSubstring("missing SDL window renderer")))
		p, err := NewPlatform("scrolling workload rejection", workloadWidth, workloadHeight)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		_, err = prepareWorkloadSDL(p, nil)
		Expect(err).To(MatchError(ContainSubstring("missing prepared frame")))
		workload, err := newScrollWorkload(p.MeasureText)
		Expect(err).NotTo(HaveOccurred())
		initCount := ttf.WasInit()

		Expect(sdl.SetRenderScale(p.renderer, 2, 2)).To(BeTrue())
		_, err = prepareWorkloadSDL(p, workload)
		Expect(err).To(MatchError(ContainSubstring("1920×1080 1× window renderer")))
		Expect(sdl.SetRenderScale(p.renderer, 1, 1)).To(BeTrue())

		command := &workload.frames[1][workloadLabels]
		command.Color.A--
		_, err = prepareWorkloadSDL(p, workload)
		Expect(err).To(MatchError(ContainSubstring("inconsistent command")))
		command.Color.A++

		// Use a consistently mismeasured label across offsets to force
		// native preparation to fail after creating the previous 999 labels.
		for _, frame := range workload.frames {
			frame[workloadLabels].Rect.Width++
		}
		_, err = prepareWorkloadSDL(p, workload)
		Expect(err).To(MatchError(ContainSubstring("dimensions differ from SDL measurement")))
		Expect(ttf.WasInit()).To(Equal(initCount))
		for _, frame := range workload.frames {
			frame[workloadLabels].Rect.Width--
		}

		baseline, err := prepareWorkloadSDL(p, workload)
		Expect(err).NotTo(HaveOccurred())
		defer baseline.close()
		Expect(baseline.draw(-1)).To(MatchError(ContainSubstring("unsupported scroll offset")))
		workload.frames[1][2].Type = ui.PaintGradient
		Expect(baseline.draw(1)).To(MatchError(ContainSubstring("unsupported paint command")))
		Expect(sdl.RenderClipEnabled(p.renderer)).To(BeFalse())
	})
})
