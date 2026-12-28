package sdl3

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const preparationResizeFailure = "injected target allocation failure"

// Stop after production preflight, before any native work. A failed resize
// leaves the old target and renderer available for another frame.
func newPreparationTestPresenter() *gpuPresenter {
	viewport := func(_ *sdl.Window, w, h *int32) bool {
		*w, *h = workloadWidth, workloadHeight
		return true
	}
	return &gpuPresenter{
		paint: &gpuPaintRenderer{frame: &gpuFrame{width: 1, height: 1, api: gpuFrameAPI{
			createTexture: func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture { return nil },
			lastError:     func() string { return preparationResizeFailure },
		}}},
		api: gpuPresentAPI{
			mainThread:  func() bool { return true },
			flags:       func(*sdl.Window) sdl.WindowFlags { return 0 },
			logicalSize: viewport, drawableSize: viewport,
		},
	}
}

var _ = Describe("Responsive GPU preparation scratch", func() {
	It("rejects invalid and excessive paths before resize and clears frame budgets", func() {
		p := newPreparationTestPresenter()
		bad := ui.PaintCommand{Type: ui.PaintPath, Clip: new(ui.Rect{})}
		_, err := p.presentResponsive(ui.Color{A: 255}, []ui.PaintCommand{bad}, false)
		Expect(err).To(MatchError(ContainSubstring("invalid path")))
		ctx := ui.NewPaintContext(ui.Point{})
		Expect(ctx.DrawLine(ui.Point{}, ui.Point{X: workloadWidth, Y: workloadHeight}, ui.Stroke{Width: 2, Color: ui.Color{A: 255}})).To(Succeed())
		frame := ctx.Commands()
		excessive := make([]ui.PaintCommand, 256)
		for i := range excessive {
			excessive[i] = frame[0]
		}
		_, err = p.presentResponsive(ui.Color{A: 255}, excessive, false)
		Expect(err).To(MatchError(ContainSubstring("work limit")))
		Expect(p.paint.preparation.paths.work).To(BeZero())
		Expect(p.paint.preparation.paths.data).To(BeEmpty())
		Expect(p.paint.pathPipeline).To(BeNil())
		_, err = p.presentResponsive(ui.Color{A: 255}, frame, false)
		Expect(err).To(MatchError(ContainSubstring(preparationResizeFailure)))
	})
	It("rejects an oversized image before resize without closing the presenter", func() {
		p := newPreparationTestPresenter()
		p.paint.imageCacheBytes = 4
		img, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
		Expect(err).NotTo(HaveOccurred())
		cmd := ui.PaintCommand{Type: ui.PaintImage, Image: &ui.ImageDraw{Image: img}, Rect: ui.Rect{Width: 2, Height: 2}}
		_, err = p.presentResponsive(ui.Color{A: 255}, []ui.PaintCommand{cmd}, false)
		Expect(err).To(MatchError(ContainSubstring("texture budget")))
		Expect(p.paint).NotTo(BeNil())
		_, err = p.paint.render([]ui.PaintCommand{cmd})
		Expect(err).To(MatchError(ContainSubstring("texture budget")))
		Expect(p.paint.frame).NotTo(BeNil())
		cmd.Clip = new(ui.Rect{})
		_, err = p.presentResponsive(ui.Color{A: 255}, []ui.PaintCommand{cmd}, false)
		Expect(err).To(MatchError(ContainSubstring(preparationResizeFailure)))
	})

	It("refuses reentry while the outer draw batch is reserved across resize", func() {
		p := newPreparationTestPresenter()
		var nested error
		p.paint.frame.api.createTexture = func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
			p.paint.frame.api.createTexture = func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture { return nil }
			_, nested = p.presentResponsive(ui.Color{A: 255}, nil, false)
			return nil
		}
		got, err := p.presentResponsive(ui.Color{A: 255}, []ui.PaintCommand{{Type: ui.PaintText, Text: "outer", FontSize: 14, Color: ui.Color{A: 255}}}, false)
		Expect(err).To(MatchError(ContainSubstring(preparationResizeFailure)))
		Expect(got).To(BeZero())
		Expect(nested).To(MatchError(ContainSubstring("paint is already in use")))
		Expect(p.paint.preparation.inUse).To(BeFalse())
	})

	It("preserves scaled clips, mixed draw order and standalone ownership across frames", func() {
		p := newPreparationTestPresenter()
		p.api.logicalSize = func(_ *sdl.Window, w, h *int32) bool {
			*w, *h = workloadWidth/2, workloadHeight/2
			return true
		}
		clip := ui.Rect{X: 2, Y: 3, Width: 20, Height: 10}
		commands := []ui.PaintCommand{
			{Type: ui.PaintRect, Rect: ui.Rect{Width: 30, Height: 20}},
			{Type: ui.PaintText, Text: "first", FontSize: 14, Color: ui.Color{A: 255}, Clip: &clip},
			{Type: ui.PaintShadow, Rect: ui.Rect{X: 5, Y: 5, Width: 10, Height: 10}, Color: ui.Color{A: 20}, Shadow: ui.Shadow{Blur: 2}},
			{Type: ui.PaintText, Text: "hidden", FontSize: 14, Color: ui.Color{A: 255}, Clip: new(ui.Rect{X: workloadWidth, Width: 3, Height: 3})},
			{Type: ui.PaintText, Text: "last", FontSize: 14, Color: ui.Color{A: 255}},
		}
		scale, err := p.windowScale()
		Expect(err).NotTo(HaveOccurred())
		standalone, err := prepareGPUPaint(commands, workloadWidth, workloadHeight, &scale)
		Expect(err).NotTo(HaveOccurred())
		var batch []gpuPaintDraw
		present := func() {
			_, err := p.presentResponsive(ui.Color{A: 255}, commands, false)
			Expect(err).To(MatchError(ContainSubstring(preparationResizeFailure)))
		}
		// Inspect the batch before returning from resize, while it is borrowed.
		p.paint.frame.api.createTexture = func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
			batch = p.paint.preparation.draws
			Expect(batch).To(Equal(standalone))
			Expect(batch).To(HaveLen(6))
			Expect([]int{batch[0].index, batch[1].index, batch[2].index, batch[3].index, batch[4].index, batch[5].index}).To(Equal([]int{0, 1, 2, 2, 2, 4}))
			Expect(*batch[1].run.clip).To(Equal(image.Rect(4, 6, 44, 26)))
			return nil
		}
		present()
		Expect(batch).To(Equal(make([]gpuPaintDraw, len(batch))))
		backing := &batch[0]

		Expect(clip).To(Equal(ui.Rect{X: 2, Y: 3, Width: 20, Height: 10}))
		clip.X++
		commands[1].Text = "changed"
		p.paint.frame.api.createTexture = func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
			batch = p.paint.preparation.draws
			Expect(&batch[0]).To(BeIdenticalTo(backing))
			Expect(batch[1].run.text).To(Equal("changed"))
			Expect(*batch[1].run.clip).To(Equal(image.Rect(6, 6, 46, 26)))
			return nil
		}
		present()
		Expect(batch).To(Equal(make([]gpuPaintDraw, len(batch))))
		Expect(standalone[1].run.text).To(Equal("first"))
		Expect(*standalone[1].run.clip).To(Equal(image.Rect(4, 6, 44, 26)))
	})

	It("clears partial batches after validation errors and panic, then skips an unavailable viewport", func() {
		p := newPreparationTestPresenter()
		p.paint.frame.api.createTexture = func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
			panic("injected resize panic")
		}
		text := ui.PaintCommand{Type: ui.PaintText, Text: "visible", FontSize: 14, Color: ui.Color{A: 255}, Clip: new(ui.Rect{Width: 20, Height: 20})}
		commands := []ui.PaintCommand{text, text}
		Expect(func() { _, _ = p.presentResponsive(ui.Color{A: 255}, commands, false) }).To(PanicWith("injected resize panic"))
		prep := &p.paint.preparation
		Expect(prep.inUse).To(BeFalse())
		Expect(prep.draws).To(BeEmpty())
		backing := prep.draws[:cap(prep.draws)]
		Expect(backing).To(HaveLen(2))
		Expect(backing).To(Equal(make([]gpuPaintDraw, len(backing))))

		commands[1] = ui.PaintCommand{Type: ui.PaintShadow, Shadow: ui.Shadow{Blur: 65}}
		_, err := p.presentResponsive(ui.Color{A: 255}, commands, false)
		Expect(err).To(MatchError(ContainSubstring("command 1: ui: shadow blur")))
		Expect(prep.inUse).To(BeFalse())
		Expect(prep.draws).To(BeEmpty())
		Expect(backing).To(Equal(make([]gpuPaintDraw, len(backing))))

		p.api.flags = func(*sdl.Window) sdl.WindowFlags { return sdl.WindowMinimized }
		got, err := p.presentResponsive(ui.Color{A: 255}, commands, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(BeZero())
		Expect(prep.draws).To(BeEmpty())
		Expect(&prep.draws[:1][0]).To(BeIdenticalTo(&backing[0]))
	})

	It("discards exceptional shadow expansion without limiting visible draws", func() {
		p := newPreparationTestPresenter()
		shadow := ui.PaintCommand{Type: ui.PaintShadow, Rect: ui.Rect{X: 100, Y: 100, Width: 16, Height: 16}, Color: ui.Color{A: 255}, Shadow: ui.Shadow{Blur: 64}}
		text := ui.PaintCommand{Type: ui.PaintText, Text: "outlier", FontSize: 14, Color: ui.Color{A: 255}}
		commands := append([]ui.PaintCommand{text}, slices.Repeat([]ui.PaintCommand{shadow}, gpuPaintMaxRetainedDraws/65+1)...)
		p.paint.frame.api.createTexture = func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
			Expect(p.paint.preparation.draws).To(HaveLen(1 + (len(commands)-1)*65))
			return nil
		}
		_, err := p.presentResponsive(ui.Color{A: 255}, commands, false)
		Expect(err).To(MatchError(ContainSubstring(preparationResizeFailure)))
		Expect(p.paint.preparation.draws).To(BeNil())
		Expect(p.paint.preparation.inUse).To(BeFalse())

		commands = append(commands, ui.PaintCommand{Type: ui.PaintText, FontSize: 0})
		_, err = p.presentResponsive(ui.Color{A: 255}, commands, false)
		Expect(err).To(MatchError(ContainSubstring("font size cannot be scaled")))
		Expect(p.paint.preparation.draws).To(BeNil())
	})

	It("releases the draw storage on a terminal frame failure and close", func() {
		p := newPreparationTestPresenter()
		paint := p.paint
		paint.frame.width, paint.frame.height = workloadWidth, workloadHeight
		paint.frame.api.createTransfer = func(*sdl.GPUDevice, *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer {
			Expect(paint.preparation.draws).To(HaveLen(1))
			return nil
		}
		commands := []ui.PaintCommand{{Type: ui.PaintText, Text: "visible", FontSize: 14, Color: ui.Color{A: 255}}}
		_, err := p.presentResponsive(ui.Color{A: 255}, commands, true)
		Expect(err).To(MatchError(ContainSubstring("create readback transfer buffer")))
		Expect(p.paint).To(BeNil())
		Expect(paint.preparation.draws).To(BeNil())
		Expect(paint.preparation.inUse).To(BeFalse())
		p.close()
	})
})

func BenchmarkGPUResponsivePreparation(b *testing.B) {
	b.Run("Mixed", func(b *testing.B) {
		var commands []ui.PaintCommand
		for i := range 120 {
			x, y := float32(12*i), float32(3*i)
			commands = append(commands,
				ui.PaintCommand{Type: ui.PaintShadow, Rect: ui.Rect{X: x, Y: y, Width: 100, Height: 20}, Color: ui.Color{A: 32}, Shadow: ui.Shadow{Blur: 2}},
				ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: x, Y: y, Width: 100, Height: 20}, Color: ui.Color{A: 255}, RoundedRect: ui.RoundedRect{Radius: 2}},
				ui.PaintCommand{Type: ui.PaintText, Rect: ui.Rect{X: x, Y: y}, Color: ui.Color{A: 255}, Text: "Label", FontSize: 14},
			)
		}
		benchmarkGPUResponsivePreparation(b, [][]ui.PaintCommand{commands})
	})
	for _, changing := range []bool{false, true} {
		name := "Scroll1000/warm"
		if changing {
			name = "Scroll1000/changing"
		}
		b.Run(name, func(b *testing.B) {
			workload, err := newScrollWorkload(func(string, string, float32) (ui.Size, error) {
				return ui.Size{Width: 24, Height: 16}, nil
			})
			if err != nil {
				b.Fatal(err)
			}
			if changing {
				for offset, frame := range workload.frames {
					for i := range frame[1:] {
						frame[i+1].Text = fmt.Sprintf("%04x", offset*workloadLabels+i)
					}
				}
			}
			benchmarkGPUResponsivePreparation(b, workload.frames[:])
		})
	}
}

func benchmarkGPUResponsivePreparation(b *testing.B, frames [][]ui.PaintCommand) {
	p := newPreparationTestPresenter()
	// Warm the renderer outside the timed loop. No text shaping, uploads,
	// SDL calls or waiting for the GPU are included on either revision.
	if _, err := p.presentResponsive(ui.Color{A: 255}, frames[0], false); err == nil || err.Error() != "sdl3 gpu: create offscreen RGBA8 target: "+preparationResizeFailure {
		b.Fatalf("expected the injected resize error, got %v", err)
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if _, err := p.presentResponsive(ui.Color{A: 255}, frames[i], false); err == nil {
			b.Fatal("expected the injected resize error")
		}
		i = (i + 1) % len(frames)
	}
}
