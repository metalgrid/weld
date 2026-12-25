package ui

import (
	"math"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Single-line flex allocation", func() {
	It("charges margins and one gap and distributes growth on border-box bases", func() {
		container := compileSizing("gap: 4px; padding: 100px;")
		items := []flexItem{
			{style: compileSizing("padding: 2px; border-width: 1px; margin: 1px 3px 2px 5px; flex-grow: .25;"), intrinsic: Size{Width: 10, Height: 6}},
			{style: compileSizing("width: 20px; margin: 0 1px; flex-grow: .5;"), intrinsic: Size{Width: 200, Height: 10}},
		}
		placements := flexHorizontal.allocate(container, Size{Width: 80, Height: 40}, items)
		Expect(placements).To(Equal([]flexPlacement{
			{border: Rect{X: 5, Y: 1, Width: 26, Height: 12}, content: Rect{X: 8, Y: 4, Width: 20, Height: 6}},
			{border: Rect{X: 39, Width: 40, Height: 10}, content: Rect{X: 39, Width: 40, Height: 10}},
		}))
	})

	It("scales shrink weights by the pre-flex border-box basis in a column", func() {
		container := compileSizing("gap: 5px; align-items: flex-end;")
		items := []flexItem{
			{style: compileSizing("height: 20px; width: 10px; margin: 1px 2px 3px 4px; flex-shrink: 2;"), intrinsic: Size{Height: 200}},
			{style: compileSizing("padding: 2px; margin: 2px;"), intrinsic: Size{Width: 10, Height: 56}},
		}
		placements := flexVertical.allocate(container, Size{Width: 50, Height: 68}, items)
		Expect(placements).To(Equal([]flexPlacement{
			{border: Rect{X: 38, Y: 1, Width: 10, Height: 10}, content: Rect{X: 38, Y: 1, Width: 10, Height: 10}},
			{border: Rect{X: 34, Y: 21, Width: 14, Height: 45}, content: Rect{X: 36, Y: 23, Width: 10, Height: 41}},
		}))
	})

	It("freezes a maximum before retrying a simultaneous minimum violation", func() {
		items := []flexItem{
			{style: compileSizing("width: 10px; min-width: 28px; flex-grow: 1;")},
			{style: compileSizing("width: 20px; max-width: 22px; flex-grow: 1;")},
			{style: compileSizing("width: 20px; flex-grow: 1;")},
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 100}, items)
		Expect(placements[0].border).To(Equal(Rect{Width: 34}))
		Expect(placements[1].border).To(Equal(Rect{X: 34, Width: 22}))
		Expect(placements[2].border).To(Equal(Rect{X: 56, Width: 44}))
	})

	It("redistributes shrink after freezing a CSS minimum", func() {
		items := []flexItem{
			{style: compileSizing("width: 60px; min-width: 50px; max-width: 45px;")},
			{style: compileSizing("width: 40px;")},
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 70}, items)
		Expect(placements[0].border).To(Equal(Rect{Width: 50}))
		Expect(placements[1].border).To(Equal(Rect{X: 50, Width: 20}))
	})

	It("retries a maximum violation after freezing a larger minimum violation", func() {
		items := []flexItem{
			{style: compileSizing("width: 60px; min-width: 50px;")},
			{style: compileSizing("width: 60px; max-width: 43px;")},
			{style: compileSizing("width: 60px;")},
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 135}, items)
		Expect(placements[0].border).To(Equal(Rect{Width: 50}))
		Expect(placements[1].border).To(Equal(Rect{X: 50, Width: 42.5}))
		Expect(placements[2].border).To(Equal(Rect{X: 92.5, Width: 42.5}))
	})

	It("anchors an overfull line at start without shrinking fixed or minimum boxes", func() {
		container := compileSizing("gap: 8px; justify-content: flex-end; align-items: center;")
		items := []flexItem{
			{style: compileSizing("width: 20px; height: 40px; margin: 2px; flex-shrink: 0;")},
			{style: compileSizing("width: 12px; min-width: 5px;")},
			{style: compileSizing("width: 10px;")},
		}
		placements := flexHorizontal.allocate(container, Size{Height: 6}, items)
		Expect(placements[0].border).To(Equal(Rect{X: 2, Y: 2, Width: 20, Height: 40}))
		Expect(placements[1].border).To(Equal(Rect{X: 32, Y: 3, Width: 5}))
		Expect(placements[2].border).To(Equal(Rect{X: 45, Y: 3}))
	})

	It("does not give a zero-basis item shrink weight or grow a zero-factor item", func() {
		container := compileSizing("justify-content: end;")
		items := []flexItem{
			{style: compileSizing("width: 0; min-width: 4px; flex-shrink: 3;")},
			{style: compileSizing("width: 10px; max-width: 12px; flex-grow: 1;")},
		}
		tight := flexHorizontal.allocate(container, Size{Width: 10}, items)
		Expect(tight[0].border).To(Equal(Rect{Width: 4}))
		Expect(tight[1].border).To(Equal(Rect{X: 4, Width: 6}))
		exact := flexHorizontal.allocate(container, Size{Width: 14}, items)
		Expect(exact[0].border).To(Equal(Rect{Width: 4}))
		Expect(exact[1].border).To(Equal(Rect{X: 4, Width: 10}))
		loose := flexHorizontal.allocate(container, Size{Width: 30}, items)
		Expect(loose[0].border).To(Equal(Rect{X: 14, Width: 4}))
		Expect(loose[1].border).To(Equal(Rect{X: 18, Width: 12}))
	})

	DescribeTable("positions residual space in addition to the declared gap", func(justify string, first, second float32) {
		container := compileSizing("gap: 4px; justify-content: " + justify + ";")
		item := flexItem{style: compileSizing("width: 10px;")}
		placements := flexHorizontal.allocate(container, Size{Width: 60}, []flexItem{item, item})
		Expect(placements[0].border.X).To(Equal(first))
		Expect(placements[1].border.X).To(Equal(second))
	},
		Entry("start", "flex-start", float32(0), float32(14)),
		Entry("end", "end", float32(36), float32(50)),
		Entry("center", "center", float32(18), float32(32)),
		Entry("space-between", "space-between", float32(0), float32(50)),
		Entry("space-around", "space-around", float32(9), float32(41)),
		Entry("space-evenly", "space-evenly", float32(12), float32(38)),
	)

	DescribeTable("places one item without charging a gap", func(justify string, x float32) {
		container := compileSizing("gap: 300px; justify-content: " + justify + ";")
		item := flexItem{style: compileSizing("width: 10px;")}
		Expect(flexHorizontal.allocate(container, Size{Width: 40}, []flexItem{item})[0].border).To(Equal(Rect{X: x, Width: 10}))
	},
		Entry("space-between starts", "space-between", float32(0)),
		Entry("space-around centers", "space-around", float32(15)),
		Entry("space-evenly centers", "space-evenly", float32(15)),
	)

	It("returns no placements for an empty line", func() {
		container := compileSizing("justify-content: space-evenly; gap: 4px;")
		Expect(flexHorizontal.allocate(container, Size{}, nil)).To(BeEmpty())
	})

	It("centers the cross margin box, not the border box", func() {
		container := compileSizing("align-items: center;")
		item := flexItem{style: compileSizing("height: 10px; margin-top: 2px; margin-bottom: 6px;")}
		Expect(flexHorizontal.allocate(container, Size{Height: 30}, []flexItem{item})[0].border).To(Equal(Rect{Y: 8, Height: 10}))
	})

	It("stretches only absent or automatic cross dimensions, respecting CSS bounds and margins", func() {
		container := compileSizing("align-items: stretch;")
		items := []flexItem{
			{style: compileSizing("width: auto; max-width: 20px; margin: 0 3px; height: 4px;")},
			{style: compileSizing("min-width: 32px; margin: 0 2px; height: 4px;")},
			{style: compileSizing("width: 0; padding: 1px; height: 4px;"), intrinsic: Size{Width: 9}},
			{style: compileSizing("margin: 0 2px; padding: 1px; height: 4px;")},
		}
		placements := flexVertical.allocate(container, Size{Width: 30, Height: 16}, items)
		Expect(placements[0].border).To(Equal(Rect{X: 3, Width: 20, Height: 4}))
		Expect(placements[1].border).To(Equal(Rect{X: 2, Y: 4, Width: 32, Height: 4}))
		Expect(placements[2].border).To(Equal(Rect{Y: 8, Height: 4}))
		Expect(placements[3].border).To(Equal(Rect{X: 2, Y: 12, Width: 26, Height: 4}))
	})

	It("retains a tiny singleton allocation next to an extreme intrinsic basis", func() {
		item := flexItem{style: compileSizing("flex-shrink: 3.402823466e38;"), intrinsic: Size{Width: math.MaxFloat32}}
		Expect(flexHorizontal.allocate(compileSizing(""), Size{Width: 5}, []flexItem{item})[0].border).To(Equal(Rect{Width: 5}))
	})

	It("divides a tiny budget proportionally between extreme bases with equal shrink factors", func() {
		items := []flexItem{
			{style: compileSizing("width: 1e38px;")},
			{style: compileSizing("width: 1.3e38px;")},
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 23}, items)
		Expect(placements[0].border).To(Equal(Rect{Width: 10}))
		Expect(placements[1].border).To(Equal(Rect{X: 10, Width: 13}))
	})

	DescribeTable("retains the weighted split for extreme uneven shrink bases", func(minimum string, reverse bool, largeWidth float32) {
		large := flexItem{style: compileSizing("width: 1e38px; flex-shrink: 2;" + minimum)}
		small := flexItem{style: compileSizing("width: 20px; flex-shrink: 1;")}
		smallWidth := 100 - largeWidth
		items := []flexItem{large, small}
		want := []Rect{{Width: largeWidth}, {X: largeWidth, Width: smallWidth}}
		if reverse {
			items = []flexItem{small, large}
			want = []Rect{{Width: smallWidth}, {X: smallWidth, Width: largeWidth}}
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 100}, items)
		Expect([]Rect{placements[0].border, placements[1].border}).To(Equal(want))
	},
		Entry("without a minimum", "", false, float32(90)),
		Entry("without a minimum in reverse order", "", true, float32(90)),
		Entry("with a minimum below the true target", "min-width: 2px;", false, float32(90)),
		Entry("with a minimum below the true target in reverse order", "min-width: 2px;", true, float32(90)),
		Entry("with a minimum above the true target", "min-width: 95px;", false, float32(95)),
	)

	It("freezes only the smaller basis when its higher factor exhausts it", func() {
		items := []flexItem{
			{style: compileSizing("width: 1e38px; min-width: 2px; flex-shrink: 1;")},
			{style: compileSizing("width: 20px; flex-shrink: 2;")},
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 100}, items)
		Expect(placements[0].border).To(Equal(Rect{Width: 100}))
		Expect(placements[1].border).To(Equal(Rect{X: 100}))
	})

	DescribeTable("uses the clamped total for opposing extreme shrink violations", func(basis, maxWidth string, reverse bool, firstWidth float32) {
		first := flexItem{style: compileSizing("width: " + basis + "; flex-shrink: 2;")}
		second := flexItem{style: compileSizing("width: " + basis + "; flex-shrink: 1; max-width: " + maxWidth + ";")}
		secondWidth := 100 - firstWidth
		items := []flexItem{first, second}
		want := []Rect{{Width: firstWidth}, {X: firstWidth, Width: secondWidth}}
		if reverse {
			items = []flexItem{second, first}
			want = []Rect{{Width: secondWidth}, {X: secondWidth, Width: firstWidth}}
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 100}, items)
		Expect([]Rect{placements[0].border, placements[1].border}).To(Equal(want))
	},
		Entry("freezes the maximum when clamping leaves space", "1e38px", "10px", false, float32(90)),
		Entry("freezes the maximum in reversed item order", "1e38px", "10px", true, float32(90)),
		Entry("freezes the maximum when rounded violations cancel exactly", "9.999998666165212e37px", "10px", false, float32(90)),
		Entry("freezes the maximum after exact cancellation in reversed order", "9.999998666165212e37px", "10px", true, float32(90)),
		Entry("freezes the minimum when clamping leaves a deficit", "1e38px", "120px", false, float32(0)),
		Entry("keeps both clamps when they fit exactly", "1e38px", "100px", false, float32(0)),
	)

	It("keeps an exact zero proposal without redistributing the other target", func() {
		items := []flexItem{
			{style: compileSizing("width: 100px; flex-shrink: 2;")},
			{style: compileSizing("width: 100px; flex-shrink: 1;")},
		}
		placements := flexHorizontal.allocate(compileSizing(""), Size{Width: 50}, items)
		Expect([]Rect{placements[0].border, placements[1].border}).To(Equal([]Rect{{}, {Width: 50}}))
	})

	It("saturates extreme overflow coordinates without corrupting border dimensions", func() {
		container := compileSizing("gap: 3.402823466e38px; justify-content: center; align-items: stretch;")
		item := flexItem{style: compileSizing(`
			width: 3.402823466e38px; padding: 3.402823466e38px;
			border-width: 3.402823466e38px; margin: 3.402823466e38px; flex-shrink: 0;
		`)}
		placements := flexHorizontal.allocate(container, Size{Width: math.MaxFloat32, Height: math.MaxFloat32}, []flexItem{item, item, item})
		Expect(placements).To(HaveLen(3))
		for _, placement := range placements {
			Expect(placement.border).To(Equal(Rect{X: math.MaxFloat32, Y: math.MaxFloat32, Width: math.MaxFloat32}))
			Expect(placement.content).To(Equal(Rect{X: math.MaxFloat32, Y: math.MaxFloat32}))
		}
	})
})

func BenchmarkFlexUnequalShrink(b *testing.B) {
	items := []flexItem{
		{style: sizingStyle{shrink: 2}, intrinsic: Size{Width: 100}},
		{style: sizingStyle{shrink: 1}, intrinsic: Size{Width: 100}},
	}
	for _, tc := range []struct {
		name  string
		width float32
	}{
		{name: "Ordinary", width: 125},
		{name: "ExactZero", width: 50},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				flexHorizontal.allocate(sizingStyle{}, Size{Width: tc.width}, items)
			}
		})
	}
}
