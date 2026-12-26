package main

import (
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism action buttons", func() {
	It("routes only captured releases and focused keys to the same widget instances", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		buttons := g.buttons
		size := ui.Size{Width: 960, Height: 684}
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		point := func(id ui.ID) ui.Point {
			h, ok := g.find(id)
			Expect(ok).To(BeTrue())
			return ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}
		}
		pointer := func(t ui.EventType, id ui.ID) bool {
			return g.event(ui.Event{Type: t, Pointer: point(id)})
		}
		key := func(key ui.Key) bool { return g.event(ui.Event{Type: ui.EventKeyDown, Key: key}) }

		Expect(pointer(ui.EventPointerUp, "primary")).To(BeFalse())
		pointer(ui.EventPointerDown, "primary")
		pointer(ui.EventPointerUp, "secondary")
		pointer(ui.EventPointerDown, "primary")
		g.event(ui.Event{Type: ui.EventPointerCancel})
		pointer(ui.EventPointerUp, "primary")
		Expect(g.activations).To(BeZero())
		Expect(g.slider.Value()).To(BeEquivalentTo(68))

		pointer(ui.EventPointerDown, "primary")
		pointer(ui.EventPointerMove, "secondary")
		pointer(ui.EventPointerMove, "primary")
		Expect(pointer(ui.EventPointerUp, "primary")).To(BeTrue())
		Expect(g.activations).To(Equal(1))
		Expect(key("Tab")).To(BeTrue())
		Expect(g.focus).To(Equal(ui.ID("secondary")))
		Expect(key("Enter")).To(BeTrue())
		Expect(g.slider.Value()).To(BeEquivalentTo(25))
		Expect(key("Tab")).To(BeTrue())
		Expect(g.focus).To(Equal(ui.ID("latched")))
		Expect(key("Space")).To(BeTrue())
		Expect(g.latched).To(BeTrue())

		// A changed state also refuses dispatch before the next layout removes
		// the hit from traversal, even though its callback is still registered.
		g.setFocus("primary", true)
		buttons[0].SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(key("Enter")).To(BeFalse())
		pointer(ui.EventPointerDown, "primary")
		pointer(ui.EventPointerUp, "primary")
		Expect(g.activations).To(Equal(1))
		buttons[0].SetStateMetadata(ui.StateMetadata{})

		g.switchTheme()
		g.selectTab(states)
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		for _, b := range buttons {
			h, found := g.find(b.ID())
			if b.StateMetadata().Disabled {
				Expect(found).To(BeFalse())
				continue
			}
			Expect(found).To(BeTrue())
			Expect(h.target).To(BeIdenticalTo(b.Button))
		}
		g.setFocus("latched", true)
		Expect(key("Enter")).To(BeTrue())
		Expect(g.latched).To(BeFalse())
	})

	It("emits neither paint nor a hit when fixed-cell layout rejects a binding", func() {
		// Bypass the gallery's publication validator to exercise the runtime guard.
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{
			{Key: "primary", Classes: []string{"primary"}},
		}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "unchecked", Text: `.primary { margin: 20px; }`}}, nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		bounds := rect(0, 0, 120, 38)
		g := &gallery{body: bounds}
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.EnableAccessibilityBounds()
		v := galleryView{g: g, content: true, painter: &painter{styledFrame: styledFrame{frame}, ctx: ctx, measured: make(map[textKey]ui.Size)}}
		button := newActionButton("primary", "primary", "Primary", nil)
		v.actionButton(bounds, button, false)
		Expect(v.err).To(MatchError(ContainSubstring("fixed border box")))
		Expect(ctx.Commands()).To(BeEmpty())
		_, visible := ctx.AccessibilityBounds(button.ID())
		Expect(visible).To(BeFalse())
		Expect(g.hits).To(BeEmpty())
	})

	It("uses the frame font limits, measurement cache, and window text fallback", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(g.theme.Reload([]css.Source{{Name: "button-fonts", Text: `
			.window { color: #123456; }
			.primary { font-size: 90px; }
			.button { font-size: 1px; }
			.button:disabled { color: transparent; }
		`}}, nil, nil)).To(Succeed())
		var sizes []float32
		view := galleryView{g: g, painter: &painter{
			styledFrame: g.theme.current(), ctx: ui.NewPaintContext(ui.Point{}), measured: make(map[textKey]ui.Size),
			layout: ui.LayoutContext{Measure: func(_ string, font string, size float32) (ui.Size, error) {
				Expect(font).To(BeEmpty())
				sizes = append(sizes, size)
				return ui.Size{Width: 30, Height: 20}, nil
			}},
		}}
		bounds := rect(0, 0, 120, 40)
		view.actionButton(bounds, g.buttons[0], false)
		view.actionButton(bounds, g.buttons[0], false) // As on a redraw after a scroll clamp.
		view.actionButton(bounds, g.buttons[1], false)
		Expect(sizes).To(Equal([]float32{64, 6}))
		Expect(view.ctx.Commands()).To(ContainElement(And(HaveField("Text", "Primary"), HaveField("FontSize", float32(64)),
			HaveField("Color", ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 0xff}))))
		view.actionButton(bounds, g.buttons[2], false)
		Expect(view.ctx.Commands()).NotTo(ContainElement(HaveField("Text", "Disabled")))

		// With a full key budget, a Button uses the nearest already used size
		// for both measurement and paint instead of introducing a seventeenth key.
		view.ctx = ui.NewPaintContext(ui.Point{})
		view.fontCount = 0
		for size := float32(15); size <= 28; size++ {
			view.fontSize("", size)
		}
		view.actionButton(bounds, g.buttons[0], false)
		Expect(view.err).NotTo(HaveOccurred())
		Expect(view.fontCount).To(Equal(16))
		Expect(sizes[len(sizes)-1]).To(Equal(float32(28)))
		Expect(view.ctx.Commands()).To(ContainElement(And(HaveField("Text", "Primary"), HaveField("FontSize", float32(28)))))
	})

	DescribeTable("matches the existing CSS label and surface paint at the same hit geometry", func(width float32, label string) {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		var measurements int
		newView := func() *galleryView {
			ctx := ui.NewPaintContext(ui.Point{})
			ctx.SetClip(rect(3.125, 10.375, 190, 25))
			return &galleryView{g: g, content: true, painter: &painter{
				styledFrame: g.theme.current(), ctx: ctx, measured: make(map[textKey]ui.Size),
				layout: ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
					if text == "Primary" {
						measurements++
					}
					return ui.Size{Width: 10 * float32(len([]rune(text))), Height: 21}, nil
				}},
			}}
		}
		r := rect(2.375, 3.75, width, 38)
		legacy := newView()
		legacy.referenceButton(r, "primary", "primary", "Primary", 0, 0, nil)
		Expect(legacy.ctx.Commands()).To(ContainElement(HaveField("Text", label)))
		g.hits = nil
		measurements = 0
		view := newView()
		view.actionButton(r, g.buttons[0], false)
		Expect(view.err).NotTo(HaveOccurred())
		Expect(view.ctx.Commands()).To(Equal(legacy.ctx.Commands()))
		Expect(measurements).To(Equal(1))
		Expect(g.hits).To(ConsistOf(hit{id: "primary", rect: r, content: true, target: g.buttons[0].Button, activationKey: "Enter"}))
	},
		Entry("with the full label", float32(120.5), "Primary"),
		Entry("with an ellipsis in a narrow button", float32(45.75), "Pr…"),
	)
})
