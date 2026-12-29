package window

import (
	"testing"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ScrollView focus routing", func() {
	It("tabs to a static document only while it overflows", func() {
		size := ui.Size{Width: 200, Height: 100}
		p := &fakePlatform{size: size, focus: true}
		height := float32(500)
		doc := &testElement{id: "doc", layout: func(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
			return ui.Size{Width: 100, Height: height}.Constrain(c), nil
		}}
		v := widget.NewScrollView("view", doc, widget.DefaultStyle())
		w, err := newWindow(p, v)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.draw(size)).To(BeTrue())
		Expect(w.moveTabFocus(false)).To(Succeed())
		Expect(w.router.Focused()).To(Equal(v.ID()))
		height = 10
		Expect(w.applyFocusRequest("", true)).To(Succeed())
		Expect(w.draw(size)).To(BeTrue())
		Expect(w.moveTabFocus(false)).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty())
	})
	It("reveals a focused descendant once and lets the user scroll away", func() {
		size := ui.Size{Width: 200, Height: 100}
		p := &fakePlatform{size: size, focus: true}
		block := func(id ui.ID, height float32) ui.Element {
			return &testElement{id: id, layout: func(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
				return ui.Size{Width: 100, Height: height}.Constrain(c), nil
			}}
		}
		target := block("target", 30)
		root := widget.NewScrollView("view", ui.NewColumn("column", block("top", 200), ui.NewSpaced(target, ui.Edges{Top: 4}, ui.Edges{}), block("bottom", 200)), widget.DefaultStyle())
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.applyFocusRequest("target", false)).To(Succeed())
		Expect(w.draw(size)).To(BeTrue())
		Expect(root.Offset().Y).To(Equal(float32(150)))
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "PageUp"}})).To(Succeed())
		Expect(root.Offset().Y).To(Equal(float32(66)))
		Expect(w.draw(size)).To(BeTrue())
		Expect(root.Offset().Y).To(Equal(float32(66)))
		Expect(w.router.Focused()).To(Equal(ui.ID("target")))
	})
})

type scrollBenchPlatform struct{ fakePlatform }

func (*scrollBenchPlatform) DrawFrame(ui.Color, []ui.PaintCommand, bool) (sdl3.FrameResult, error) {
	return sdl3.FrameResult{}, nil
}

func BenchmarkScrollViewFrame(b *testing.B) {
	size := ui.Size{Width: 400, Height: 260}
	doc := &testElement{id: "doc", layout: func(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
		return ui.Size{Width: 380, Height: 1000}.Constrain(c), nil
	}, paint: func(ctx *ui.PaintContext) {
		for i := range 40 {
			ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Y: float32(i * 25), Width: 340, Height: 20}, Color: ui.Color{A: 255}})
		}
	}}
	view := widget.NewScrollView("view", doc, widget.DefaultStyle())
	p := &scrollBenchPlatform{fakePlatform{size: size, focus: true}}
	w, err := newWindow(p, view)
	if err != nil {
		b.Fatal(err)
	}
	e := sdl3.EventResult{Event: ui.Event{Type: ui.EventMouseWheel, Pointer: ui.Point{X: 30, Y: 30}, Wheel: ui.Point{Y: 1}}}
	b.ReportAllocs()
	for b.Loop() {
		e.Event.Wheel.Y = -e.Event.Wheel.Y
		before := view.Offset()
		if err := w.routeNative(e); err != nil {
			b.Fatal(err)
		}
		if view.Offset() == before {
			b.Fatal("no movement")
		}
		if _, err := w.draw(size); err != nil {
			b.Fatal(err)
		}
	}
}
