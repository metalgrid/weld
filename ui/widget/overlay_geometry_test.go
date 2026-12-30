package widget

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type overlayProbe struct {
	id     ui.ID
	size   ui.Size
	color  ui.Color
	events []ui.Event
	cursor ui.Point
	paints int
}

func (p *overlayProbe) ID() ui.ID { return p.id }

func (p *overlayProbe) Layout(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	return p.size.Constrain(c), nil
}

func (p *overlayProbe) Paint(ctx *ui.PaintContext) {
	p.paints++
	ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: p.size.Width, Height: p.size.Height}, Color: p.color})
}

func (p *overlayProbe) HandleEvent(_ *ui.EventContext, e ui.Event) bool {
	p.events = append(p.events, e)
	return true
}

func (p *overlayProbe) CursorAt(at ui.Point) ui.Cursor {
	p.cursor = at
	return ui.CursorText
}

func overlayLayout(host *OverlayHost, width, height float32) {
	ginkgo.GinkgoHelper()
	size := ui.Size{Width: width, Height: height}
	Expect(host.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
}

func overlayPaint(host *OverlayHost, origin ui.Point) []ui.PaintCommand {
	frame := ui.NewPaintContext(origin)
	host.Paint(frame)
	return frame.Commands()
}

func overlayRoute(router *ui.Router, id ui.ID, kind ui.EventType, at ui.Point) bool {
	ginkgo.GinkgoHelper()
	handled, err := router.Route(ui.Event{Target: id, Type: kind, Pointer: at})
	Expect(err).NotTo(HaveOccurred())
	return handled
}

type silentAnchorChild struct{ *overlayProbe }

func (*silentAnchorChild) Paint(*ui.PaintContext) {}

type lateClipBase struct {
	*Anchor
	height float32
}

func (b *lateClipBase) Paint(ctx *ui.PaintContext) {
	child := ctx.Child(ui.Point{Y: 40})
	b.Anchor.Paint(child)
	ctx.SetClip(ui.Rect{Width: 100, Height: b.height})
	ctx.Append(child.Commands())
}

var _ = ginkgo.Describe("Overlay geometry and routing", func() {
	var base, lower, upper *overlayProbe
	ginkgo.BeforeEach(func() {
		base = &overlayProbe{id: "base", size: ui.Size{Width: 100, Height: 80}, color: ui.Color{R: 1, A: 255}}
		lower = &overlayProbe{id: "lower", size: ui.Size{Width: 20, Height: 12}, color: ui.Color{R: 2, A: 255}}
		upper = &overlayProbe{id: "upper", size: ui.Size{Width: 18, Height: 10}, color: ui.Color{R: 3, A: 255}}
	})

	ginkgo.It("centers and dims a dialog but not a point layer, clamping the point in window coordinates", func() {
		unpaintedAnchor := NewAnchor("unpainted", upper)
		host := NewOverlayHost("host", base,
			Overlay{ID: "dialog", Content: lower},
			Overlay{ID: "menu", Content: upper, Anchor: unpaintedAnchor},
		)
		Expect(host.Show("dialog")).Error().NotTo(HaveOccurred())
		Expect(host.ShowAt("menu", ui.Point{X: 108, Y: 15})).Error().NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		origin := ui.Point{X: 10, Y: 5}
		commands := overlayPaint(host, origin)
		Expect(commands).To(HaveLen(4))
		Expect(commands[0].Color).To(Equal(base.color))
		Expect(commands[1].Rect).To(Equal(ui.Rect{X: 10, Y: 5, Width: 100, Height: 80}))
		Expect(commands[1].Color.A).To(BeNumerically(">", 0))
		Expect(commands[2].Rect).To(Equal(ui.Rect{X: 50, Y: 39, Width: 20, Height: 12}))
		Expect(commands[3].Rect).To(Equal(ui.Rect{X: 92, Y: 15, Width: 18, Height: 10}))
		Expect(host.retireMissing()).To(BeFalse())
	})

	ginkgo.DescribeTable("applies clips introduced when an ancestor appends the anchor", func(silent bool) {
		var child ui.Element = lower
		if silent {
			child = &silentAnchorChild{lower}
		}
		anchor := NewAnchor("anchor", child)
		b := &lateClipBase{Anchor: anchor, height: 45}
		host := NewOverlayHost("host", b, Overlay{ID: "menu", Content: upper, Anchor: anchor})
		h, err := host.Show("menu")
		Expect(err).NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		overlayPaint(host, ui.Point{})
		Expect(host.top().rect.Y).To(Equal(float32(45)))
		b.height = 20
		overlayPaint(host, ui.Point{})
		Expect(host.retireMissing()).To(BeTrue())
		Expect(h.Open()).To(BeFalse())
	}, ginkgo.Entry("with paint commands", false), ginkgo.Entry("without paint commands", true))
	ginkgo.It("projects a scrolled anchor from the current clipped frame and flips when needed", func() {
		anchor := NewAnchor("anchor", lower)
		scrolled := ui.NewColumn("document", &overlayProbe{id: "before", size: ui.Size{Height: 85.25}}, anchor,
			&overlayProbe{id: "after", size: ui.Size{Height: 60}})
		style := DefaultStyle()
		style.Padding = 0
		scroll := NewScrollView("scroll", scrolled, style)
		dismissals := 0
		host := NewOverlayHost("host", scroll, Overlay{ID: "menu", Content: upper, Anchor: anchor,
			CanDismiss: func() bool { ginkgo.Fail("anchor loss must bypass CanDismiss"); return false },
			OnDismiss:  func() { dismissals++ },
		})
		handle, err := host.Show("menu")
		Expect(err).NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		scroll.SetOffset(ui.Point{Y: 10.5}) // The anchor ends beyond the viewport.
		commands := overlayPaint(host, ui.Point{X: 0.25, Y: 2})
		Expect(commands[len(commands)-1].Rect).To(Equal(ui.Rect{X: 0.25, Y: 66.75, Width: 18, Height: 10}))
		scroll.SetOffset(ui.Point{Y: 40.5})
		commands = overlayPaint(host, ui.Point{X: 0.25, Y: 2})
		Expect(commands[len(commands)-1].Rect).To(Equal(ui.Rect{X: 0.25, Y: 58.75, Width: 18, Height: 10}))
		scroll.SetOffset(ui.Point{})
		overlayPaint(host, ui.Point{})
		Expect(upper.paints).To(Equal(2))
		Expect(handle.Open()).To(BeTrue())
		Expect(dismissals).To(BeZero())
		Expect(host.retireMissing()).To(BeTrue())
		Expect(handle.Open()).To(BeFalse())
		Expect(host.retireMissing()).To(BeFalse())
		Expect(dismissals).To(Equal(1))
	})

	ginkgo.It("places below the visible anchor edge rather than its edge outside a nested viewport", func() {
		anchor := NewAnchor("anchor", lower)
		before := &overlayProbe{id: "before", size: ui.Size{Height: 38.5}}
		after := &overlayProbe{id: "after", size: ui.Size{Height: 60}}
		doc := ui.NewColumn("document", before, anchor, after)
		style := DefaultStyle()
		style.Padding = 0
		scroll := NewScrollView("scroll", doc, style)
		base := ui.NewSpaced(scroll, ui.Edges{Top: 16, Bottom: 20, Left: 7}, ui.Edges{})
		host := NewOverlayHost("host", base, Overlay{ID: "menu", Content: upper, Anchor: anchor})
		Expect(host.Show("menu")).Error().NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		commands := overlayPaint(host, ui.Point{})
		Expect(commands[len(commands)-1].Rect).To(Equal(ui.Rect{X: 7, Y: 60, Width: 18, Height: 10}))
	})

	ginkgo.It("retires an unavailable covered layer without using an anchor painted later by the top", func() {
		anchor := NewAnchor("top-anchor", upper)
		dismissals := 0
		host := NewOverlayHost("host", base,
			Overlay{ID: "lower", Content: lower, Anchor: anchor, OnDismiss: func() { dismissals++ }},
			Overlay{ID: "upper", Content: anchor},
		)
		covered, err := host.Show("lower")
		Expect(err).NotTo(HaveOccurred())
		top, err := host.Show("upper")
		Expect(err).NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		for range 2 {
			Expect(overlayPaint(host, ui.Point{})).To(HaveLen(3))
		}
		Expect(lower.paints).To(BeZero())
		Expect(dismissals).To(BeZero())
		Expect(host.retireMissing()).To(BeTrue())
		Expect(top.Open()).To(BeTrue())
		Expect(covered.Open()).To(BeFalse())
		Expect(dismissals).To(Equal(1))
	})

	ginkgo.It("uses a lower layer's translated anchor and never a closed layer's old paint", func() {
		anchor := NewAnchor("lower-anchor", lower)
		box := ui.NewSpaced(anchor, ui.Edges{Left: 3.25, Top: 4.5}, ui.Edges{})
		host := NewOverlayHost("host", base,
			Overlay{ID: "dialog", Content: box},
			Overlay{ID: "menu", Content: upper, Anchor: anchor},
		)
		lowerHandle, err := host.Show("dialog")
		Expect(err).NotTo(HaveOccurred())
		upperHandle, err := host.Show("menu")
		Expect(err).NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		commands := overlayPaint(host, ui.Point{})
		Expect(commands).To(HaveLen(4))
		Expect(commands[3].Rect).To(Equal(ui.Rect{X: 41.625, Y: 48.25, Width: 18, Height: 10}))

		Expect(upperHandle.Close()).To(BeTrue())
		Expect(lowerHandle.Close()).To(BeTrue())
		upperHandle, err = host.Show("menu")
		Expect(err).NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		Expect(overlayPaint(host, ui.Point{})).To(HaveLen(1))
		Expect(upperHandle.Open()).To(BeTrue())
		Expect(host.retireMissing()).To(BeTrue())
		Expect(upperHandle.Open()).To(BeFalse())
	})

	ginkgo.It("routes wheel, cursor and hit events only to the top layer in the child's local space", func() {
		anchor := NewAnchor("wrapped", upper)
		box := ui.NewSpaced(anchor, ui.Edges{Left: 3.5, Top: 2.25}, ui.Edges{})
		host := NewOverlayHost("host", base,
			Overlay{ID: "dialog", Content: lower},
			Overlay{ID: "menu", Content: box},
		)
		Expect(host.Show("dialog")).Error().NotTo(HaveOccurred())
		Expect(host.ShowAt("menu", ui.Point{X: 10.5, Y: 13.25})).Error().NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		overlayPaint(host, ui.Point{})
		var router ui.Router
		for _, child := range []ui.Element{host, base, lower, box, upper} {
			Expect(router.Register(child)).To(Succeed())
		}
		p := ui.Point{X: 16, Y: 18.5}
		Expect(host.CursorAt(p)).To(Equal(ui.CursorText))
		Expect(upper.cursor).To(Equal(ui.Point{X: 2, Y: 3}))
		Expect(host.CursorAt(ui.Point{X: 45, Y: 35})).To(Equal(ui.CursorDefault))
		for _, kind := range []ui.EventType{ui.EventMouseWheel, ui.EventPointerDown, ui.EventPointerUp} {
			Expect(overlayRoute(&router, host.ID(), kind, p)).To(BeTrue())
			Expect(upper.events[len(upper.events)-1]).To(Equal(ui.Event{Type: kind, Target: upper.ID(), Pointer: ui.Point{X: 2, Y: 3}}))
		}
		Expect(overlayRoute(&router, host.ID(), ui.EventMouseWheel, ui.Point{X: 45, Y: 35})).To(BeTrue())
		Expect(base.events).To(BeEmpty())
		Expect(lower.events).To(BeEmpty())
		Expect(overlayRoute(&router, host.ID(), ui.EventKeyDown, p)).To(BeFalse())
		Expect(router.Focus(upper.ID())).To(Succeed())
		Expect(overlayRoute(&router, "", ui.EventKeyDown, p)).To(BeTrue())
	})

	ginkgo.It("consumes an outside down even on veto, and never delivers its release to the uncovered base", func() {
		allow := false
		guards, dismissals := 0, 0
		host := NewOverlayHost("host", base, Overlay{ID: "menu", Content: upper,
			CanDismiss: func() bool { guards++; return allow },
			OnDismiss:  func() { dismissals++ },
		})
		handle, err := host.ShowAt("menu", ui.Point{X: 50, Y: 40})
		Expect(err).NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		overlayPaint(host, ui.Point{})
		var router ui.Router
		for _, child := range []ui.Element{host, base, upper} {
			Expect(router.Register(child)).To(Succeed())
		}
		outside := ui.Point{X: 5, Y: 5}
		inside := ui.Point{X: 51, Y: 41}
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerDown, outside)).To(BeTrue())
		Expect(handle.Open()).To(BeTrue())
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerUp, inside)).To(BeFalse())
		Expect(upper.events).To(BeEmpty())
		allow = true
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerDown, outside)).To(BeTrue())
		Expect(handle.Open()).To(BeFalse())
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerUp, outside)).To(BeFalse())
		Expect(base.events).To(BeEmpty())
		Expect(guards).To(Equal(2))
		Expect(dismissals).To(Equal(1))
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerDown, outside)).To(BeTrue())
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerUp, outside)).To(BeTrue())
		Expect(base.events).To(HaveLen(2))
	})

	ginkgo.It("does not leave an obsolete scrollbar capture when the layer's painted origin moves", func() {
		doc := &overlayProbe{id: "doc", size: ui.Size{Width: 10, Height: 300}}
		style := DefaultStyle()
		style.Padding = 0
		view := NewScrollView("scroll", doc, style)
		host := NewOverlayHost("host", base, Overlay{ID: "dialog", Content: view})
		Expect(host.Show("dialog")).Error().NotTo(HaveOccurred())
		overlayLayout(host, 100, 80)
		origin := ui.Point{}
		overlayPaint(host, origin)
		bar, _ := view.bars()
		var router ui.Router
		for _, child := range []ui.Element{host, base, view, doc} {
			Expect(router.Register(child)).To(Succeed())
		}
		p := ui.Point{X: bar.thumb.X + 1, Y: bar.thumb.Y + 1}
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerDown, p)).To(BeTrue())
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorGrabbing))
		frame := ui.NewPaintContext(origin)
		frame.SetClip(ui.Rect{X: 5, Width: 95, Height: 80})
		host.Paint(frame)
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerUp, p)).To(BeFalse())
	})
})
