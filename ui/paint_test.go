package ui

import (
	"math"
	"strconv"
	"testing"

	"github.com/metalgrid/weld/internal/paintclip"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("PaintContext", func() {
	It("attaches absolute clip rectangles to commands", func() {
		context := NewPaintContext(Point{X: 10, Y: 20})
		context.SetClip(Rect{X: 1, Y: 2, Width: 30, Height: 40})
		child := context.Child(Point{X: 5, Y: 5})
		child.Add(PaintCommand{
			Type: PaintRect,
			Rect: Rect{X: 1, Y: 1, Width: 10, Height: 10},
		})
		commands := child.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Rect.X).To(Equal(float32(16)))
		Expect(commands[0].Rect.Y).To(Equal(float32(26)))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(*commands[0].Clip).To(Equal(Rect{X: 11, Y: 22, Width: 30, Height: 40}))
	})

	It("returns the effective clip by value in local coordinates", func() {
		root := NewPaintContext(Point{X: 10.25, Y: 20.5})
		unclipped, ok := root.Child(Point{X: 2.5}).LocalClip()
		Expect(ok).To(BeFalse())
		Expect(unclipped).To(BeZero())
		root.SetClip(Rect{X: 1.5, Y: 2.25, Width: 30, Height: 40})
		viewport := root.Child(Point{X: 4.5, Y: -2})
		viewport.SetClip(Rect{Y: 3, Width: 40, Height: 30})
		child := viewport.Child(Point{X: 2.25, Y: 5.5})
		clip, ok := child.LocalClip()
		Expect(ok).To(BeTrue())
		Expect(clip).To(Equal(Rect{X: -2.25, Y: -1.25, Width: 27, Height: 28.75}))
		clip.X = 100
		child.Add(PaintCommand{Type: PaintRect})
		Expect(child.Commands()[0].Clip).To(Equal(new(Rect{X: 14.75, Y: 22.75, Width: 27, Height: 28.75})))

		child.SetClip(Rect{X: 50, Width: 1, Height: 10})
		empty, ok := child.LocalClip()
		Expect(ok).To(BeTrue())
		Expect(empty).To(Equal(Rect{X: 50, Width: 0, Height: 10}))
	})

	It("clips appended commands without rewriting the source or exposing its command slice", func() {
		context := NewPaintContext(Point{X: 10, Y: 20})
		context.SetClip(Rect{Width: 20, Height: 20})
		context.Add(PaintCommand{Type: PaintRect})
		source := []PaintCommand{{
			Type: PaintText, Rect: Rect{X: 15, Y: 25, Width: 12, Height: 5}, Text: "caption",
			Clip: new(Rect{X: 12, Y: 24, Width: 30, Height: 14}),
		}}
		original := source[0]
		context.Append(source)
		Expect(source[0]).To(Equal(original))
		source[0].Text = "changed source"

		commands := context.Commands()
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Clip).To(Equal(new(Rect{X: 10, Y: 20, Width: 20, Height: 20})))
		Expect(commands[1].Rect).To(Equal(original.Rect))
		Expect(commands[1].Clip).To(Equal(new(Rect{X: 12, Y: 24, Width: 18, Height: 14})))
		commands[1].Text = "changed snapshot"
		Expect(context.Commands()[1].Text).To(Equal(original.Text))
	})

	It("keeps batched intersections independently mutable across commands and appends", func() {
		context := NewPaintContext(Point{})
		context.SetClip(Rect{Width: 10, Height: 10})
		clip := Rect{X: 2, Y: 3, Width: 20, Height: 20}
		source := make([]PaintCommand, 40)
		for i := range source {
			source[i].Clip = &clip
		}
		context.Append(source)
		first := context.Commands()
		context.Append(source)
		clip.Width = 4
		first[0].Clip.Width = 1
		Expect(clip.Width).To(Equal(float32(4)))
		Expect(context.Commands()[0].Clip.Width).To(Equal(float32(1)))
		for _, command := range context.Commands()[1:] {
			Expect(command.Clip).To(HaveValue(Equal(Rect{X: 2, Y: 3, Width: 8, Height: 7})))
		}
		Expect(source[0].Clip).To(BeIdenticalTo(&clip))
	})

	DescribeTable("preserves clip and shadow geometry in mixed appends",
		func(clip Rect) {
			parent := NewPaintContext(Point{X: 1.5, Y: 2.25})
			parent.SetClip(Rect{Width: 10.5, Height: 12.75})
			context := parent.Child(Point{X: 2.25, Y: 3.5})
			context.SetClip(Rect{Width: 9.5, Height: 11.25})
			source := []PaintCommand{
				{Clip: &clip},
				{Type: PaintShadow, Rect: Rect{X: 10, Y: 11, Width: 4, Height: 7}, Shadow: Shadow{Blur: 1}, Clip: &clip},
				{Type: PaintText},
				{Type: PaintText, Clip: &clip},
				{Type: PaintShadow, Rect: Rect{X: 5, Y: 8, Width: 3, Height: 4}, Shadow: Shadow{Spread: 2}},
			}
			context.Append(source)
			for i, command := range context.Commands() {
				// The single append uses the legacy clip and shadow path.
				single := context.Child(Point{})
				single.Append(source[i : i+1])
				want := single.Commands()[0]
				Expect(command.Rect).To(Equal(want.Rect))
				Expect(command.Type).To(Equal(want.Type))
				Expect(clipBits(*command.Clip)).To(Equal(clipBits(*want.Clip)))
			}
			Expect(context.Commands()[2].Clip).To(BeIdenticalTo(context.clip))
		},
		Entry("fractional edges", Rect{X: 4.5, Y: 2.25, Width: 20, Height: 8.5}),
		Entry("empty intersection", Rect{X: 50, Y: 60, Width: 3, Height: 7}),
		Entry("infinite extent", Rect{Width: float32(math.Inf(1)), Height: 20}),
		Entry("NaN edge", Rect{X: float32(math.NaN()), Width: 15, Height: 20}),
	)

	DescribeTable("does not add allocations for empty, unclipped, or single-intersection appends",
		func(parentClip bool, count, intersections, allocations int) {
			context := &PaintContext{commands: make([]PaintCommand, 0, count)}
			clip := Rect{Width: 10, Height: 10}
			if parentClip {
				context.SetClip(clip)
			}
			source := make([]PaintCommand, count)
			for i := range intersections {
				source[count-1-i].Clip = &clip
			}
			Expect(testing.AllocsPerRun(25, func() {
				context.commands = context.commands[:0]
				context.Append(source)
			})).To(Equal(float64(allocations)))
			if !parentClip && intersections != 0 {
				Expect(context.Commands()[count-1].Clip).To(BeIdenticalTo(&clip))
			}
		},
		Entry("empty", true, 0, 0, 0),
		Entry("no destination clip", false, 40, 40, 0),
		Entry("destination clip only", true, 40, 0, 0),
		Entry("single item", true, 1, 1, 1),
		Entry("one intersection among many commands", true, 40, 1, 1),
	)

	It("allocates bounded blocks for many intersections", func() {
		const count = 128
		context := &PaintContext{commands: make([]PaintCommand, 0, count)}
		context.SetClip(Rect{Width: 10, Height: 10})
		source := make([]PaintCommand, count)
		clip := Rect{Width: 20, Height: 20}
		for i := range source {
			source[i].Clip = &clip
		}
		// Destination command storage is already reserved. A single clip
		// must not keep one Append's full backing store alive.
		Expect(testing.AllocsPerRun(25, func() {
			context.commands = context.commands[:0]
			context.Append(source)
		})).To(Equal(float64(8)), "one block for each group of 16 intersections")
	})

	It("composes a spaced child without allocating an intermediate snapshot", func() {
		child := NewSpaced(&fixedElement{size: Size{Width: 1, Height: 1}}, Edges{}, Edges{})
		context := &PaintContext{commands: make([]PaintCommand, 0, 1)}
		allocations := testing.AllocsPerRun(30, func() {
			context.commands = context.commands[:0]
			child.Paint(context)
		})
		// The warmed parent has room for the result. Only the child context
		// and its own commands need storage.
		Expect(allocations).To(BeNumerically("<=", 2))
	})

	It("preserves nested clips and an element's retained child context", func() {
		frame := NewPaintContext(Point{X: 10, Y: 20})
		frame.SetClip(Rect{Width: 20, Height: 20})
		var leaf *PaintContext
		tile := &NineTile{Path: "panel.png"}
		probe := &paintContextProbe{paint: func(context *PaintContext) {
			leaf = context
			leaf.SetClip(Rect{X: 1, Y: 2, Width: 20, Height: 20})
			leaf.Add(PaintCommand{Type: PaintNineTile, Rect: Rect{Width: 20, Height: 20}, NineTile: tile})
			leaf.Add(PaintCommand{Type: PaintRect})
		}}
		inner := NewSpaced(probe, Edges{}, Edges{Left: 2, Top: 1})
		outer := NewSpaced(inner, Edges{}, Edges{Left: 3, Top: 4})
		_, err := outer.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		outer.Paint(frame)

		commands := frame.Commands()
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Type).To(Equal(PaintNineTile))
		Expect(commands[0].Rect).To(Equal(Rect{X: 15, Y: 25, Width: 20, Height: 20}))
		Expect(commands[0].NineTile).To(BeIdenticalTo(tile))
		Expect(commands[1].Type).To(Equal(PaintRect))
		clip := Rect{X: 16, Y: 27, Width: 14, Height: 13}
		Expect(commands[0].Clip).To(HaveValue(Equal(clip)))
		commands[0].Clip.Width = 1
		Expect(commands[1].Clip).To(HaveValue(Equal(clip)))
		Expect(leaf.Commands()[0].Clip).To(HaveValue(Equal(clip)))
		Expect(frame.Commands()[0].Clip.Width).To(Equal(float32(1)))

		leaf.Add(PaintCommand{Type: PaintText, Text: "later"})
		Expect(leaf.Commands()).To(HaveLen(3))
		Expect(frame.Commands()).To(HaveLen(2))
	})

	It("rounds only the command origin after applying all parent offsets", func() {
		context := NewPaintContext(Point{X: 0.25, Y: -2.25})
		context.SetClip(Rect{Width: 9.5, Height: 7.5})
		child := context.Child(Point{X: 0.5, Y: 0.5})
		child.AddPixelAligned(PaintCommand{Type: PaintText, Rect: Rect{X: 0.5, Y: 0.25, Width: 3.75, Height: 2.5}})
		Expect(child.Commands()).To(Equal([]PaintCommand{{
			Type: PaintText,
			Rect: Rect{X: 1, Y: -2, Width: 3.75, Height: 2.5},
			Clip: new(Rect{X: 0.25, Y: -2.25, Width: 9.5, Height: 7.5}),
		}}))
	})
})

var _ = Describe("Hard paint clips", func() {
	It("keeps viewport shadows clipped without clipping ordinary or earlier shadows", func() {
		root := NewPaintContext(Point{})
		root.SetClip(Rect{Width: 100, Height: 100})
		viewport := root.Child(Point{X: 10, Y: 15})
		viewport.SetClip(Rect{Width: 20, Height: 20})
		shadow := PaintCommand{Type: PaintShadow, Rect: Rect{Width: 5, Height: 5}, Shadow: Shadow{Blur: 2}}
		viewport.Add(shadow)
		paintclip.Seal(viewport)
		child := viewport.Child(Point{X: 18, Y: 4})
		child.SetClip(Rect{Width: 5, Height: 5})
		child.AddPixelAligned(shadow)

		want := Rect{X: 26, Y: 17, Width: 4, Height: 9}
		inChild := child.Commands()[0]
		Expect(inChild.Clip).To(HaveValue(Equal(want)))
		Expect(inChild.RenderClip()).To(HaveValue(Equal(want)))
		viewport.Append(child.Commands())
		root.Append(viewport.Commands())
		commands := root.Commands()
		Expect(commands[0].RenderClip()).To(HaveValue(Equal(Rect{X: 8, Y: 13, Width: 22, Height: 22})))
		Expect(commands[1].Clip).To(HaveValue(Equal(want)))
		Expect(commands[1].RenderClip()).To(HaveValue(Equal(want)))
	})

	It("keeps nested boundaries when appending into wider contexts or another sealed viewport", func() {
		outer := NewPaintContext(Point{})
		outer.SetClip(Rect{X: 10, Y: 10, Width: 20, Height: 20})
		paintclip.Seal(outer)
		inner := outer.Child(Point{X: 22, Y: 4})
		inner.SetClip(Rect{Width: 20, Height: 20})
		paintclip.Seal(inner)
		leaf := inner.Child(Point{X: -22, Y: -4})
		shadow := PaintCommand{Type: PaintShadow, Rect: Rect{X: 8, Y: 8, Width: 25, Height: 25}, Shadow: Shadow{Blur: 2}}
		leaf.Add(shadow)

		outer.Append(leaf.Commands())
		outer.Add(shadow)
		root := NewPaintContext(Point{})
		root.Append(outer.Commands())
		commands := root.Commands()
		Expect(commands[0].RenderClip()).To(HaveValue(Equal(Rect{X: 22, Y: 10, Width: 8, Height: 14})))
		Expect(commands[1].RenderClip()).To(HaveValue(Equal(Rect{X: 10, Y: 10, Width: 20, Height: 20})))

		other := NewPaintContext(Point{})
		other.SetClip(Rect{X: 15, Y: 14, Width: 10, Height: 18})
		paintclip.Seal(other)
		other.Append(commands[:1])
		Expect(other.Commands()[0].RenderClip()).To(HaveValue(Equal(Rect{X: 22, Y: 14, Width: 3, Height: 10})))
		Expect(commands[0].RenderClip()).To(HaveValue(Equal(Rect{X: 22, Y: 10, Width: 8, Height: 14})))
	})

	It("applies a destination boundary to raw commands and keeps a disjoint sealed child empty", func() {
		viewport := NewPaintContext(Point{})
		viewport.SetClip(Rect{Width: 10, Height: 10})
		paintclip.Seal(viewport)
		outside := PaintCommand{Type: PaintShadow, Rect: Rect{X: 30, Width: 10, Height: 10}, Shadow: Shadow{Blur: 3}}
		viewport.Append([]PaintCommand{outside, {Type: PaintRect, Rect: outside.Rect}})
		for _, command := range viewport.Commands() {
			Expect(command.RenderClip()).To(HaveValue(Equal(Rect{Width: 10, Height: 10})))
		}

		inner := viewport.Child(Point{X: 20})
		inner.SetClip(Rect{Width: 10, Height: 10})
		paintclip.Seal(inner)
		inner.Add(outside)
		viewport.Append(inner.Commands())
		Expect(viewport.Commands()[2].RenderClip()).NotTo(BeNil())
		Expect(viewport.Commands()[2].RenderClip().Width).To(BeZero())
	})
})

func clipBits(rect Rect) [4]uint32 {
	return [4]uint32{math.Float32bits(rect.X), math.Float32bits(rect.Y), math.Float32bits(rect.Width), math.Float32bits(rect.Height)}
}

func BenchmarkNestedClipAppend(b *testing.B) {
	for _, count := range []int{1, 8, 128} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			root := &PaintContext{commands: make([]PaintCommand, 0, count)}
			root.SetClip(Rect{Width: 280, Height: 220})
			viewport := root.Child(Point{X: 4.25, Y: 6.5})
			viewport.SetClip(Rect{Width: 200, Height: 190})
			viewport.commands = make([]PaintCommand, 0, count)
			child := viewport.Child(Point{X: 2, Y: 3})
			child.SetClip(Rect{Width: 160, Height: 150})
			for i := range count {
				child.Add(PaintCommand{Rect: Rect{Y: float32(i * 2), Width: 80, Height: 12}})
			}
			b.ReportAllocs()
			for b.Loop() {
				viewport.commands = viewport.commands[:0]
				viewport.Append(child.commands)
				root.commands = root.commands[:0]
				root.Append(viewport.commands)
			}
		})
	}
}

type paintContextProbe struct {
	fixedElement
	paint func(*PaintContext)
}

func (p *paintContextProbe) Paint(context *PaintContext) { p.paint(context) }

var _ = Describe("Paint command payloads", func() {
	It("preserves existing command values and generation", func() {
		Expect([]PaintCommandType{PaintRect, PaintText, PaintNineTile}).To(Equal([]PaintCommandType{0, 1, 2}))

		tile := &NineTile{Path: "panel.png", Slice: Edges{Left: 3, Right: 3, Top: 3, Bottom: 3}}
		context := NewPaintContext(Point{X: 10, Y: 20})
		context.Add(PaintCommand{Type: PaintRect, Rect: Rect{X: 1, Y: 2, Width: 3, Height: 4}})
		context.Add(PaintCommand{Type: PaintText, Rect: Rect{X: 2, Y: 3, Width: 20, Height: 10}, Text: "Hello", FontSize: 16})
		context.Add(PaintCommand{Type: PaintNineTile, Rect: Rect{Width: 30, Height: 30}, NineTile: tile})

		commands := context.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Rect).To(Equal(Rect{X: 11, Y: 22, Width: 3, Height: 4}))
		Expect(commands[1].Rect.X).To(Equal(float32(12)))
		Expect(commands[1].Text).To(Equal("Hello"))
		Expect(commands[2].Rect.X).To(Equal(float32(10)))
		Expect(commands[2].NineTile).To(BeIdenticalTo(tile))
	})

	It("generates rounded rectangle and gradient commands with translated coordinates", func() {
		context := NewPaintContext(Point{X: 5, Y: 7})
		context.Add(PaintCommand{
			Type:        PaintRoundedRect,
			Rect:        Rect{X: 1, Y: 2, Width: 20, Height: 10},
			RoundedRect: RoundedRect{Radius: 4},
		})
		context.Add(PaintCommand{
			Type: PaintGradient,
			Rect: Rect{X: 3, Y: 4, Width: 30, Height: 20},
			Gradient: Gradient{
				From: Color{R: 255, A: 255}, To: Color{B: 255, A: 255}, Direction: GradientToRight,
			},
		})
		context.Add(PaintCommand{
			Type:   PaintShadow,
			Rect:   Rect{X: 5, Y: 6, Width: 7, Height: 8},
			Shadow: Shadow{Offset: Point{X: 1, Y: 2}, Blur: 3},
		})

		commands := context.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Type).To(Equal(PaintRoundedRect))
		Expect(commands[0].Rect).To(Equal(Rect{X: 6, Y: 9, Width: 20, Height: 10}))
		Expect(commands[0].RoundedRect.Radius).To(Equal(float32(4)))
		Expect(commands[1].Type).To(Equal(PaintGradient))
		Expect(commands[1].Rect).To(Equal(Rect{X: 8, Y: 11, Width: 30, Height: 20}))
		Expect(commands[1].Gradient.Direction).To(Equal(GradientToRight))
		Expect(commands[2].Type).To(Equal(PaintShadow))
		Expect(commands[2].Rect).To(Equal(Rect{X: 10, Y: 13, Width: 7, Height: 8}))
		Expect(commands[2].Shadow.Blur).To(Equal(float32(3)))
	})

	It("validates new payloads and accepts their zero values", func() {
		Expect((RoundedRect{}).Validate()).To(Succeed())
		Expect((RoundedRect{Radius: 64}).Validate()).To(Succeed())
		Expect((Gradient{}).Validate()).To(Succeed())
		Expect((Gradient{Direction: GradientToRight}).Validate()).To(Succeed())
		Expect((Shadow{}).Validate()).To(Succeed())
		Expect((Shadow{Offset: Point{X: -128, Y: 128}, Blur: 64, Spread: 64, Radius: 64}).Validate()).To(Succeed())
		Expect((RoundedRect{Radius: -1}).Validate()).To(MatchError(ContainSubstring("between 0 and 64")))
		Expect((RoundedRect{Radius: 65}).Validate()).To(HaveOccurred())
		Expect((Gradient{Direction: GradientDirection(9)}).Validate()).To(MatchError(ContainSubstring("unknown gradient direction")))

		err := (Shadow{Offset: Point{X: 129, Y: -129}, Blur: 65, Spread: -1, Radius: 65}).Validate()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("x offset"))
		Expect(err.Error()).To(ContainSubstring("y offset"))
		Expect(err.Error()).To(ContainSubstring("blur"))
		Expect(err.Error()).To(ContainSubstring("spread"))
		Expect(err.Error()).To(ContainSubstring("radius"))
	})

	It("expands outward shadow bounds and clips", func() {
		command := PaintCommand{
			Type:   PaintShadow,
			Rect:   Rect{X: 10, Y: 20, Width: 30, Height: 40},
			Shadow: Shadow{Offset: Point{X: 5, Y: -7}, Blur: 4, Spread: 3},
		}
		Expect(command.Bounds()).To(Equal(Rect{X: 8, Y: 6, Width: 44, Height: 54}))

		context := NewPaintContext(Point{})
		context.SetClip(Rect{Width: 20, Height: 20})
		context.Add(PaintCommand{
			Type:   PaintShadow,
			Rect:   Rect{Width: 20, Height: 20},
			Shadow: Shadow{Blur: 2, Spread: 1},
		})
		commands := context.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(*commands[0].Clip).To(Equal(Rect{X: -3, Y: -3, Width: 26, Height: 26}))
	})
})
