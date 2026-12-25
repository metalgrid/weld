package main

import (
	"github.com/metalgrid/weld/internal/css"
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
		legacy.button(r, "primary", "primary", "Primary", 0, 0, nil)
		Expect(legacy.ctx.Commands()).To(ContainElement(HaveField("Text", label)))
		g.hits = nil
		measurements = 0
		view := newView()
		view.actionButton(r, g.buttons[0])
		Expect(view.err).NotTo(HaveOccurred())
		Expect(view.ctx.Commands()).To(Equal(legacy.ctx.Commands()))
		Expect(measurements).To(Equal(1))
		Expect(g.hits).To(ConsistOf(hit{id: "primary", rect: r, content: true, target: g.buttons[0].Button, activationKey: "Enter"}))
	},
		Entry("with the full label", float32(120.5), "Primary"),
		Entry("with an ellipsis in a narrow button", float32(45.75), "Pr…"),
	)
})
