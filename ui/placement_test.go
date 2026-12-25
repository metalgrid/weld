package ui

import (
	"errors"
	"image"
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type placementProbe struct {
	id                            ID
	intrinsic                     Size
	measureErr, layoutErr         error
	measureContext, layoutContext *LayoutContext
	measureCalls                  int
	layouts                       []Constraints
	draw                          Rect
	shadow                        bool
	paintCalls                    int
	events                        []Event
}

func (p *placementProbe) ID() ID { return p.id }

func (p *placementProbe) IntrinsicSize(context *LayoutContext) (Size, error) {
	p.measureCalls++
	p.measureContext = context
	return p.intrinsic, p.measureErr
}

func (p *placementProbe) Layout(context *LayoutContext, constraints Constraints) (Size, error) {
	p.layoutContext = context
	p.layouts = append(p.layouts, constraints)
	// Deliberately ignore constraints when reporting size.
	return p.intrinsic, p.layoutErr
}

func (p *placementProbe) Paint(context *PaintContext) {
	p.paintCalls++
	draw := p.draw
	if draw == (Rect{}) {
		size := p.layouts[len(p.layouts)-1].Max
		draw = Rect{Width: size.Width, Height: size.Height}
	}
	context.Add(PaintCommand{Type: PaintRect, Rect: draw})
	if p.shadow {
		context.Add(PaintCommand{Type: PaintShadow, Rect: draw, Shadow: Shadow{Spread: 2}})
	}
}

func (p *placementProbe) HandleEvent(_ *EventContext, event Event) bool {
	p.events = append(p.events, event)
	return true
}

var _ = Describe("Styled container placement", func() {
	var bounds Constraints
	BeforeEach(func() {
		bounds = Constraints{Max: Size{Width: 100, Height: 100}}
	})

	It("resolves the row's intrinsic size, then applies hard bounds and flex growth", func() {
		a := &placementProbe{id: "a", intrinsic: Size{Width: 10, Height: 6}}
		b := &placementProbe{id: "b", intrinsic: Size{Width: 99, Height: 80}}
		row := newStyledContainer("row", LayoutRow, compileSizing(`
			margin: 2px; padding: 3px; border-width: 1px; gap: 4px; align-items: center;
		`), styledChild{a, compileSizing("padding: 2px; border-width: 1px; margin: 1px 4px 3px 2px;")},
			styledChild{b, compileSizing("width: 20px; height: 8px; flex-grow: 1;")})
		measure := func(string, string, float32) (Size, error) { return Size{Width: 42}, nil }
		sheet, err := ParseStyleSheet(`button { padding: 9; }`)
		Expect(err).NotTo(HaveOccurred())
		shape := func(string, string, float32) (TextGeometry, error) {
			return TextGeometry{EndCaret: Rect{Height: 17}}, nil
		}
		ctx := &LayoutContext{Measure: measure, Shape: shape, StyleSheet: sheet}

		Expect(row.Layout(ctx, bounds)).To(Equal(Size{Width: 58, Height: 28}))
		Expect(row.Layout(ctx, Constraints{Min: Size{Width: 72, Height: 34}, Max: bounds.Max})).To(Equal(Size{Width: 72, Height: 34}))
		Expect(a.measureCalls).To(Equal(2))
		Expect(b.measureCalls).To(Equal(2))
		Expect(a.layouts).To(Equal([]Constraints{{Min: a.intrinsic, Max: a.intrinsic}, {Min: a.intrinsic, Max: a.intrinsic}}))
		Expect(b.layouts).To(Equal([]Constraints{
			{Min: Size{Width: 20, Height: 8}, Max: Size{Width: 20, Height: 8}},
			{Min: Size{Width: 34, Height: 8}, Max: Size{Width: 34, Height: 8}},
		}))
		Expect(a.measureContext.StyleSheet).To(BeNil())
		Expect(a.layoutContext.StyleSheet).To(BeNil())
		Expect(a.measureContext.MeasureText("", "", 1)).To(Equal(Size{Width: 42}))
		for _, childContext := range []*LayoutContext{a.measureContext, a.layoutContext} {
			Expect(childContext.ShapeText("", "", 17)).To(Equal(TextGeometry{EndCaret: Rect{Height: 17}}))
		}

		paint := NewPaintContext(Point{X: 1, Y: 2})
		row.Paint(paint)
		commands := paint.Commands()
		Expect(commands).To(HaveLen(2))
		Expect(*commands[0].Clip).To(Equal(Rect{X: 12, Y: 15, Width: 10, Height: 6}))
		Expect(*commands[1].Clip).To(Equal(Rect{X: 33, Y: 15, Width: 34, Height: 8}))
	})

	It("shrinks a column on the main axis and aligns its children on the cross axis", func() {
		a := &placementProbe{id: "a", intrinsic: Size{Height: 200}}
		b := &placementProbe{id: "b", intrinsic: Size{Width: 10, Height: 56}}
		column := newStyledContainer("column", LayoutColumn, compileSizing("width: 50px; gap: 5px; align-items: end;"),
			styledChild{a, compileSizing("height: 20px; width: 10px; margin: 1px 2px 3px 4px; flex-shrink: 2;")},
			styledChild{b, compileSizing("padding: 2px; margin: 2px;")})
		Expect(column.Layout(nil, Constraints{Max: Size{Width: 50, Height: 68}})).To(Equal(Size{Width: 50, Height: 68}))
		Expect(a.layouts).To(Equal([]Constraints{{Min: Size{Width: 10, Height: 10}, Max: Size{Width: 10, Height: 10}}}))
		Expect(b.layouts).To(Equal([]Constraints{{Min: Size{Width: 10, Height: 41}, Max: Size{Width: 10, Height: 41}}}))
		paint := NewPaintContext(Point{})
		column.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(2))
		Expect(paint.Commands()[0].Rect).To(Equal(Rect{X: 38, Y: 1, Width: 10, Height: 10}))
		Expect(paint.Commands()[1].Rect).To(Equal(Rect{X: 36, Y: 23, Width: 10, Height: 41}))
	})

	It("aligns stack children independently and routes overlapping hits to the last painted child", func() {
		bottom := &placementProbe{id: "bottom", intrinsic: Size{Width: 20, Height: 12}}
		top := &placementProbe{id: "top", intrinsic: Size{Width: 10, Height: 8}}
		stack := newStyledContainer("stack", LayoutStack, compileSizing(`
			width: 44px; height: 36px; padding: 2px; align-items: center; justify-content: end; gap: 30px;
		`), styledChild{bottom, compileSizing("margin: 1px;")}, styledChild{top, compileSizing("margin: 0 2px; flex-grow: 1;")})
		Expect(stack.Layout(nil, bounds)).To(Equal(Size{Width: 44, Height: 36}))
		paint := NewPaintContext(Point{})
		stack.Paint(paint)
		commands := paint.Commands()
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Rect).To(Equal(Rect{X: 21, Y: 12, Width: 20, Height: 12}))
		Expect(commands[1].Rect).To(Equal(Rect{X: 30, Y: 14, Width: 10, Height: 8}))
		Expect(stack.HandleEvent(nil, Event{Type: EventMouseWheel, Target: stack.ID(), Pointer: Point{X: 32, Y: 15}})).To(BeTrue())
		Expect(top.events).To(Equal([]Event{{Type: EventMouseWheel, Target: top.ID(), Pointer: Point{X: 2, Y: 1}}}))
		Expect(bottom.events).To(BeEmpty())
		Expect(stack.HandleEvent(nil, Event{Type: EventPointerDown, Target: stack.ID(), Pointer: Point{X: 40, Y: 15}})).To(BeTrue())
		Expect(bottom.events[0].Pointer).To(Equal(Point{X: 19, Y: 3}))
	})

	It("sizes an auto stack from its largest outer child and stretches only auto height", func() {
		a := &placementProbe{id: "a", intrinsic: Size{Width: 10, Height: 8}}
		b := &placementProbe{id: "b", intrinsic: Size{Width: 6, Height: 2}}
		stack := newStyledContainer("stack", LayoutStack, compileSizing("gap: 50px; align-items: stretch;"),
			styledChild{a, compileSizing("height: 8px;")}, styledChild{b, compileSizing("margin: 1px; padding: 2px;")})
		Expect(stack.Layout(nil, bounds)).To(Equal(Size{Width: 12, Height: 8}))
		bounds.Min.Height = 15
		Expect(stack.Layout(nil, bounds)).To(Equal(Size{Width: 12, Height: 15}))
		Expect(a.layouts[1].Max).To(Equal(Size{Width: 10, Height: 8}))
		Expect(b.layouts[1].Max).To(Equal(Size{Width: 6, Height: 9}))
	})

	It("measures nested leaves once per pass and charges each frame and margin once", func() {
		leaf := &placementProbe{id: "leaf", intrinsic: Size{Width: 10, Height: 8}}
		child := styledChild{leaf, compileSizing("")}
		var outer *Container
		style := compileSizing("border-width: 1px; padding: 1px; margin: 1px;")
		for _, direction := range []LayoutDirection{LayoutRow, LayoutColumn, LayoutStack, LayoutColumn, LayoutRow} {
			outer = newStyledContainer("nested", direction, style, child)
			child = styledChild{element: outer}
		}
		Expect(outer.Layout(nil, bounds)).To(Equal(Size{Width: 40, Height: 38}))
		Expect(leaf.measureCalls).To(Equal(1))
		Expect(leaf.layouts).To(Equal([]Constraints{{Min: leaf.intrinsic, Max: leaf.intrinsic}}))
		paint := NewPaintContext(Point{})
		outer.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(1))
		Expect(paint.Commands()[0].Rect).To(Equal(Rect{X: 15, Y: 15, Width: 10, Height: 8}))
		Expect(*paint.Commands()[0].Clip).To(Equal(paint.Commands()[0].Rect))
		Expect(outer.HandleEvent(nil, Event{Type: EventPointerDown, Target: outer.ID(), Pointer: Point{X: 16, Y: 17}})).To(BeTrue())
		Expect(leaf.events[0].Pointer).To(Equal(Point{X: 1, Y: 2}))
		leaf.intrinsic.Width = 12
		Expect(outer.Layout(nil, bounds)).To(Equal(Size{Width: 42, Height: 38}))
		Expect(leaf.measureCalls).To(Equal(2))
		Expect(leaf.layouts).To(HaveLen(2))
	})

	It("applies an ancestor's content clip to overflowing nested children", func() {
		leaf := &placementProbe{id: "leaf", intrinsic: Size{Width: 20, Height: 6}}
		inner := newStyledContainer("inner", LayoutRow, compileSizing("padding: 2px; margin: 1px; flex-shrink: 0;"),
			styledChild{leaf, compileSizing("")})
		outer := newStyledContainer("outer", LayoutRow, compileSizing("min-width: 20px; max-height: 5px; padding: 1px;"),
			styledChild{element: inner})
		bounds.Min.Height = 12
		bounds.Max.Width = 12
		Expect(outer.Layout(nil, bounds)).To(Equal(Size{Width: 12, Height: 12}))
		Expect(leaf.layouts).To(Equal([]Constraints{{Min: leaf.intrinsic, Max: leaf.intrinsic}}))
		paint := NewPaintContext(Point{})
		outer.Paint(paint)
		commands := paint.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Rect).To(Equal(Rect{X: 4, Y: 4, Width: 20, Height: 6}))
		Expect(*commands[0].Clip).To(Equal(Rect{X: 4, Y: 4, Width: 7, Height: 6}))
		Expect(outer.HandleEvent(nil, Event{Type: EventPointerDown, Target: outer.ID(), Pointer: Point{X: 11, Y: 5}})).To(BeFalse())
		Expect(outer.HandleEvent(nil, Event{Type: EventPointerDown, Target: outer.ID(), Pointer: Point{X: 10, Y: 5}})).To(BeTrue())
		Expect(leaf.events[0].Pointer).To(Equal(Point{X: 6, Y: 1}))
	})

	It("refuses unsupported children before making any final Layout calls", func() {
		probe := &placementProbe{id: "probe"}
		row := newStyledContainer("row", LayoutRow, compileSizing("width: 20px;"),
			styledChild{probe, compileSizing("")}, styledChild{element: NewRow("legacy")})
		_, err := row.Layout(nil, bounds)
		Expect(err).To(MatchError(ContainSubstring(`"row" child 1 (*ui.Container) does not support intrinsic measurement`)))
		Expect(probe.layouts).To(BeEmpty())
	})

	It("rejects a typed nil intrinsic child without invoking its methods", func() {
		var probe *placementProbe
		row := newStyledContainer("row", LayoutRow, compileSizing(""), styledChild{element: probe})
		_, err := row.Layout(nil, bounds)
		Expect(err).To(MatchError(ContainSubstring(`"row" child 0 (*ui.placementProbe) is nil`)))
	})

	It("wraps measurement errors and rejects unusable intrinsic sizes before final Layout", func() {
		failure := errors.New("test: measurement failed")
		probe := &placementProbe{id: "probe", measureErr: failure}
		row := newStyledContainer("row", LayoutRow, compileSizing(""), styledChild{element: probe, style: compileSizing("")})
		_, err := row.Layout(nil, bounds)
		Expect(err).To(MatchError(failure))
		Expect(err.Error()).To(ContainSubstring(`measure child "probe"`))
		probe.measureErr = nil
		probe.intrinsic.Width = float32(math.NaN())
		_, err = row.Layout(nil, bounds)
		Expect(err).To(MatchError(ContainSubstring("invalid intrinsic size")))
		Expect(probe.layouts).To(BeEmpty())
	})

	It("hides every staged rectangle after a late failure, including nested placement", func() {
		leaf := &placementProbe{id: "leaf", intrinsic: Size{Width: 10, Height: 8}}
		late := &placementProbe{id: "late", intrinsic: Size{Width: 10, Height: 8}}
		style := compileSizing("")
		nested := newStyledContainer("nested", LayoutRow, style, styledChild{leaf, style})
		row := newStyledContainer("row", LayoutRow, style, styledChild{element: nested}, styledChild{late, style})
		Expect(row.Layout(nil, bounds)).To(Equal(Size{Width: 20, Height: 8}))
		Expect(row.HandleEvent(nil, Event{Type: EventPointerDown, Target: row.ID(), Pointer: Point{X: 1, Y: 1}})).To(BeTrue())

		failure := errors.New("test: layout failed")
		late.layoutErr = failure
		_, err := row.Layout(nil, bounds)
		Expect(err).To(MatchError(failure))
		Expect(err.Error()).To(ContainSubstring(`layout child "late"`))
		Expect(leaf.layouts).To(HaveLen(2)) // Its second final layout ran, but was not published.
		for _, container := range []*Container{row, nested} {
			paint := NewPaintContext(Point{})
			container.Paint(paint)
			Expect(paint.Commands()).To(BeEmpty())
			Expect(container.HandleEvent(nil, Event{Type: EventPointerDown, Target: container.ID(), Pointer: Point{X: 1, Y: 1}})).To(BeFalse())
		}
		Expect(nested.HandleEvent(nil, Event{Type: EventKeyDown, Target: leaf.ID()})).To(BeFalse())
		Expect(leaf.events).To(HaveLen(1))
		late.layoutErr = nil
		Expect(row.Layout(nil, bounds)).To(Equal(Size{Width: 20, Height: 8}))
		Expect(row.HandleEvent(nil, Event{Type: EventPointerDown, Target: row.ID(), Pointer: Point{X: 1, Y: 1}})).To(BeTrue())
	})

	It("clips overflow and excludes margins, padding, and half-open edges from fractional-scale hits", func() {
		probe := &placementProbe{id: "probe", intrinsic: Size{Width: 99, Height: 99}, draw: Rect{X: -2, Y: -2, Width: 99, Height: 99}, shadow: true}
		row := newStyledContainer("row", LayoutRow, compileSizing("width: 10.5px; height: 8.5px; padding: 1.25px;"),
			styledChild{probe, compileSizing("width: 12px; height: 4px; margin-left: .25px; padding-left: .5px; flex-shrink: 0;")})
		Expect(row.Layout(nil, bounds)).To(Equal(Size{Width: 10.5, Height: 8.5}))
		Expect(probe.layouts).To(Equal([]Constraints{{Min: Size{Width: 11.5, Height: 4}, Max: Size{Width: 11.5, Height: 4}}}))
		paint := NewPaintContext(Point{})
		row.Paint(paint)
		commands := paint.Commands()
		Expect(commands).To(HaveLen(1)) // The legacy shadow command would expand beyond the allocation.
		clip := Rect{X: 2, Y: 1.25, Width: 7.25, Height: 4}
		Expect(*commands[0].Clip).To(Equal(clip))
		Expect(commands[0].Rect).To(Equal(Rect{Y: -.75, Width: 99, Height: 99}))
		coords, err := NewCoordinates(Size{Width: 20, Height: 12}, image.Pt(30, 18))
		Expect(err).NotTo(HaveOccurred())
		Expect(coords.PixelClip(clip)).To(Equal(image.Rect(3, 1, 14, 8)))
		for _, point := range []Point{{X: 1.75, Y: 2}, {X: 9.25, Y: 2}, {X: 9.5, Y: 2}, {X: 3, Y: 5.25}, {X: 2, Y: 1.25}} {
			physical, ok := coords.ToPhysical(point)
			Expect(ok).To(BeTrue())
			logical, ok := coords.ToLogical(physical)
			Expect(ok).To(BeTrue())
			Expect(logical).To(Equal(point))
			for _, target := range []ID{row.ID(), probe.ID()} {
				Expect(row.HandleEvent(nil, Event{Type: EventPointerDown, Target: target, Pointer: logical})).To(Equal(clip.Contains(logical)))
			}
		}
		Expect(probe.events).To(HaveLen(2))
		Expect(probe.events[0].Pointer).To(Equal(Point{}))
	})

	It("makes zero and wholly clipped allocations neither paintable nor hittable", func() {
		a := &placementProbe{id: "a", intrinsic: Size{Width: 10, Height: 10}}
		b := &placementProbe{id: "b", intrinsic: Size{Width: 10, Height: 10}}
		row := newStyledContainer("row", LayoutRow, compileSizing("width: 5px; height: 5px; gap: 10px;"),
			styledChild{a, compileSizing("width: 0;")}, styledChild{b, compileSizing("flex-shrink: 0;")})
		Expect(row.Layout(nil, bounds)).To(Equal(Size{Width: 5, Height: 5}))
		Expect(a.layouts).To(HaveLen(1))
		Expect(a.layouts[0].Max.Width).To(BeZero())
		Expect(b.layouts).To(HaveLen(1))
		Expect(b.layouts[0].Max.Width).To(Equal(float32(10)))
		paint := NewPaintContext(Point{})
		row.Paint(paint)
		Expect(paint.Commands()).To(BeEmpty())
		Expect(a.paintCalls + b.paintCalls).To(BeZero())
		Expect(row.HandleEvent(nil, Event{Type: EventPointerDown, Target: row.ID(), Pointer: Point{}})).To(BeFalse())
		Expect(row.Layout(nil, Constraints{})).To(Equal(Size{}))
		Expect(row.HandleEvent(nil, Event{Type: EventPointerDown, Target: row.ID(), Pointer: Point{X: 10}})).To(BeFalse())
	})

	It("leaves public containers and Grid on their legacy layout paths", func() {
		probe := &placementProbe{id: "probe", intrinsic: Size{Width: 20, Height: 10}}
		bounds.Max.Width = 4
		row := NewRow("row", probe)
		Expect(row.Layout(nil, bounds)).To(Equal(Size{Width: 4, Height: 10}))
		Expect(probe.measureCalls).To(BeZero())
		Expect(probe.layouts).To(Equal([]Constraints{bounds}))
		paint := NewPaintContext(Point{})
		probe.draw = Rect{Width: 20, Height: 10}
		row.Paint(paint)
		Expect(paint.Commands()[0].Rect.Width).To(Equal(float32(20)))
		Expect(paint.Commands()[0].Clip.Width).To(Equal(float32(4)))
		grid := NewGrid("grid", 1, 1, GridCell{Element: probe})
		Expect(grid.Layout(nil, bounds)).To(Equal(bounds.Max))
		Expect(probe.measureCalls).To(BeZero())
		Expect(probe.layouts).To(HaveLen(2))
	})
})
