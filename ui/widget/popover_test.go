package widget

import (
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type wrappingPopoverDocument struct{ scrollDocument }

func (d *wrappingPopoverDocument) Layout(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	d.size = ui.Size{Width: c.Max.Width, Height: 80}
	if c.Max.Width < 90 {
		d.size.Height = 120
	}
	return d.size, nil
}

var _ = ginkgo.Describe("Popover", func() {
	ginkgo.It("fits short content without reserving a scrollbar", func() {
		style := DefaultStyle()
		style.Padding = 4
		style.Margin = ui.Edges{Top: 1, Right: 5, Bottom: 2, Left: 3}
		doc := &scrollDocument{size: ui.Size{Width: 60, Height: 54}}
		panel := NewPopover("panel", doc, style)
		bounds := ui.Constraints{Max: ui.Size{Width: 200, Height: 120}}
		Expect(panel.Layout(nil, bounds)).To(Equal(ui.Size{Width: 76, Height: 65}))
		Expect(panel.TabStop()).To(BeFalse())
		Expect(panel.ID()).To(Equal(ui.ID("panel")))
		Expect(panel.StyleMetadata().Type).To(Equal("popover"))

		paint := ui.NewPaintContext(ui.Point{})
		panel.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(Satisfy(func(cmd ui.PaintCommand) bool {
			return cmd.Type == ui.PaintRect && cmd.Color == style.BackgroundColor && cmd.Rect == (ui.Rect{X: 3, Y: 1, Width: 68, Height: 62})
		})))
		Expect(paint.Commands()).NotTo(ContainElement(Satisfy(func(cmd ui.PaintCommand) bool {
			return cmd.Color == style.SelectionColor
		})))
	})

	ginkgo.It("limits the panel to both CSS and window bounds and styles its scrollbar parts", func() {
		doc := &scrollDocument{size: ui.Size{Width: 140, Height: 180}}
		panel := NewPopover("panel", doc, DefaultStyle())
		paths := newFileThemePaths(`
			popover { max-width: 90px; max-height: 72px; padding: 4px; margin: 2px; background-color: #112233; }
			popover::part(track) { width: 10px; background-color: #445566; }
			popover::part(thumb) { height: 22px; background-color: #778899; cursor: ns-resize; }`, "", "")
		theme, err := paths.load(panel)
		Expect(err).NotTo(HaveOccurred())
		style, err := theme.HostStyle(panel)
		Expect(err).NotTo(HaveOccurred())
		Expect(style.BackgroundColor).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))

		bounds := ui.Constraints{Max: ui.Size{Width: 100, Height: 64}}
		Expect(panel.Layout(nil, bounds)).To(Equal(ui.Size{Width: 94, Height: 64}))
		Expect(panel.TabStop()).To(BeTrue())
		Expect(panel.CursorAt(ui.Point{X: 80, Y: 12})).To(Equal(ui.CursorNSResize))

		paint := ui.NewPaintContext(ui.Point{})
		panel.Paint(paint)
		Expect(paint.Commands()).To(ContainElements(
			Satisfy(func(cmd ui.PaintCommand) bool {
				return cmd.Color == (ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}) && cmd.Rect == (ui.Rect{X: 78, Y: 6, Width: 10, Height: 52})
			}),
			Satisfy(func(cmd ui.PaintCommand) bool {
				return cmd.Color == (ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}) && cmd.Rect == (ui.Rect{X: 78, Y: 6, Width: 10, Height: 22})
			}),
		))
		Expect(paint.Commands()).To(ContainElement(Satisfy(func(cmd ui.PaintCommand) bool {
			clip := cmd.RenderClip()
			return clip != nil && *clip == (ui.Rect{X: 6, Y: 6, Width: 72, Height: 52})
		})))
	})

	ginkgo.It("honors explicit CSS sizes and minimum dimensions without filling unused space", func() {
		doc := &scrollDocument{size: ui.Size{Width: 50, Height: 20}}
		panel := NewPopover("panel", doc, DefaultStyle())
		paths := newFileThemePaths(`popover { width: 80px; min-width: 90px; min-height: 60px; max-height: 100px; }`, "", "")
		Expect(paths.load(panel)).Error().NotTo(HaveOccurred())
		Expect(panel.Layout(nil, ui.Constraints{Max: ui.Size{Width: 125, Height: 125}})).To(Equal(ui.Size{Width: 90, Height: 60}))
		Expect(panel.Layout(nil, ui.Constraints{Max: ui.Size{Width: 85, Height: 55}})).To(Equal(ui.Size{Width: 85, Height: 55}))
	})

	ginkgo.It("routes wheel, cursor, child hits and focus reveal through the same scroll offset", func() {
		doc := &scrollDocument{size: ui.Size{Width: 60, Height: 180}}
		style := DefaultStyle()
		style.Padding = 4
		panel := NewPopover("panel", doc, style)
		Expect(panel.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 70}})).To(Equal(ui.Size{Width: 84, Height: 70}))
		var children []ui.Element
		panel.InputChildren(func(child ui.Element, visible bool) bool {
			Expect(visible).To(BeTrue())
			children = append(children, child)
			return true
		})
		Expect(children).To(Equal([]ui.Element{doc}))

		var router ui.Router
		Expect(router.Register(panel)).To(Succeed())
		Expect(router.Register(doc)).To(Succeed())
		point := ui.Point{X: 12, Y: 10}
		wheel := ui.Event{Type: ui.EventMouseWheel, Target: panel.ID(), Pointer: point, Wheel: ui.Point{Y: -1}}
		Expect(router.Route(wheel)).To(BeTrue())
		Expect(panel.CursorAt(point)).To(Equal(ui.CursorText))
		Expect(doc.hit).To(Equal(ui.Point{X: 8, Y: 6 + max(20, 2*style.FontSize)}))
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: panel.ID(), Pointer: point})).To(BeTrue())
		Expect(doc.hit).To(Equal(ui.Point{X: 8, Y: 6 + max(20, 2*style.FontSize)}))

		target := ui.Rect{X: 3, Y: 150, Width: 10, Height: 10}
		Expect(viewport.Reveal(panel, string(doc.ID()), target)).To(Equal(ui.Rect{X: 7, Y: 56, Width: 10, Height: 10}))
		Expect(viewport.Key[ui.Rect](panel, "End")).To(BeTrue())
		Expect(router.Route(wheel)).To(BeFalse())
	})

	ginkgo.It("lays out wrapping content at the width left by the scrollbar", func() {
		doc := &wrappingPopoverDocument{}
		style := DefaultStyle()
		style.Padding = 0
		panel := NewPopover("panel", doc, style)
		bounds := ui.Constraints{Max: ui.Size{Width: 100, Height: 40}}
		Expect(panel.Layout(nil, bounds)).To(Equal(bounds.Max))
		Expect(doc.size).To(Equal(ui.Size{Width: 84, Height: 120}))
		Expect(viewport.Key[ui.Rect](panel, "End")).To(BeTrue())
		Expect(panel.CursorAt(ui.Point{X: 12, Y: 10})).To(Equal(ui.CursorText))
		Expect(doc.hit).To(Equal(ui.Point{X: 12, Y: 90}))
	})

	ginkgo.It("rejects layout without a child", func() {
		panel := NewPopover("panel", nil, DefaultStyle())
		Expect(panel.Layout(nil, ui.Constraints{})).Error().To(MatchError("widget: popover requires a child"))
	})
})
