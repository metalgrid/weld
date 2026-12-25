package ui

import (
	"math"

	"github.com/metalgrid/weld/internal/css"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func compileSizing(declarations string) sizingStyle {
	GinkgoHelper()
	registry, err := css.NewRegistry([]css.Subject{{Root: true}})
	Expect(err).NotTo(HaveOccurred())
	styles, err := css.Compile(registry, []css.Source{{Name: "sizing.css", Text: ":root {" + declarations + "}"}}, nil)
	Expect(err).NotTo(HaveOccurred())
	style, ok := styles.Style(0)
	Expect(ok).To(BeTrue())
	return sizingFromStyle(style)
}

var _ = Describe("CSS sizing", func() {
	It("keeps numeric zero, auto, and missing dimensions distinct", func() {
		sizing := compileSizing(`
			width: 0; min-width: auto; max-width: 90px;
			height: auto; max-height: 0;
		`)
		Expect(sizing.width).To(Equal(sizingAxis{
			preferred: sizingLength{kind: sizingPixels},
			min:       sizingLength{kind: sizingAuto},
			max:       sizingLength{kind: sizingPixels, px: 90},
		}))
		Expect(sizing.height).To(Equal(sizingAxis{
			preferred: sizingLength{kind: sizingAuto},
			min:       sizingLength{kind: sizingAbsent},
			max:       sizingLength{kind: sizingPixels},
		}))
		parent := Constraints{Max: Size{Width: 100, Height: 100}}
		Expect(sizing.resolve(Size{Width: 30, Height: 40}, parent)).To(Equal(resolvedSizing{}))
	})

	It("defaults only the missing flex and placement values", func() {
		defaults := compileSizing("")
		Expect(defaults.grow).To(BeZero())
		Expect(defaults.shrink).To(Equal(float32(1)))
		Expect(defaults.gap).To(BeZero())
		Expect(defaults.alignItems).To(BeEmpty())
		Expect(defaults.justifyContent).To(BeEmpty())

		sizing := compileSizing(`
			flex-grow: 2.5; flex-shrink: 0;
			item-gap: 3px; align-items: flex-end; justify-content: space-evenly;
		`)
		Expect(sizing.grow).To(Equal(float32(2.5)))
		Expect(sizing.shrink).To(BeZero())
		Expect(sizing.gap).To(Equal(float32(3)))
		Expect(sizing.alignItems).To(Equal("end"))
		Expect(sizing.justifyContent).To(Equal("space-evenly"))
	})

	It("adds padding and border to intrinsic content and keeps margin outside the border box", func() {
		sizing := compileSizing(`
			height: auto; min-height: 0; max-width: auto;
			padding: 1px 2px 3px 4px; padding-left: 5px;
			border-width: 3px; margin: 4px 5px 6px 7px;
		`)
		Expect(sizing.box).To(Equal(boxMetrics{
			padding: Edges{Top: 1, Right: 2, Bottom: 3, Left: 5},
			border:  3,
			margin:  Edges{Top: 4, Right: 5, Bottom: 6, Left: 7},
		}))
		intrinsic := Size{Width: 10, Height: 20}
		Expect(sizing.resolve(intrinsic, Constraints{Max: Size{Width: 100, Height: 100}})).To(Equal(resolvedSizing{
			outer:   Size{Width: 35, Height: 40},
			border:  Size{Width: 23, Height: 30},
			content: intrinsic,
		}))
	})

	It("replaces intrinsic border-box dimensions without adding padding or border again", func() {
		sizing := compileSizing("width: 0; height: 24px; padding: 3px; border-width: 1px; margin: 2px;")
		parent := Constraints{Max: Size{Width: 100, Height: 100}}
		Expect(sizing.resolve(Size{Width: 80, Height: 90}, parent)).To(Equal(resolvedSizing{
			outer:   Size{Width: 4, Height: 28},
			border:  Size{Height: 24},
			content: Size{Height: 16},
		}))
	})

	It("applies CSS min after CSS max on the border box", func() {
		sizing := compileSizing("width: 10px; min-width: 40px; max-width: 20px; max-height: 15px; margin: 3px;")
		parent := Constraints{Max: Size{Width: 100, Height: 100}}
		Expect(sizing.resolve(Size{Width: 5, Height: 80}, parent)).To(Equal(resolvedSizing{
			outer:   Size{Width: 46, Height: 21},
			border:  Size{Width: 40, Height: 15},
			content: Size{Width: 40, Height: 15},
		}))
	})

	It("lets hard parent bounds override CSS bounds after charging margin", func() {
		sizing := compileSizing("min-width: 40px; max-height: 5px; margin: 2px 3px; padding: 1px;")
		parent := Constraints{
			Min: Size{Height: 30},
			Max: Size{Width: 20, Height: 100},
		}
		Expect(sizing.resolve(Size{}, parent)).To(Equal(resolvedSizing{
			outer:   Size{Width: 20, Height: 30},
			border:  Size{Width: 14, Height: 26},
			content: Size{Width: 12, Height: 24},
		}))
	})

	It("keeps the border box empty when margin consumes a tiny or zero parent allocation", func() {
		sizing := compileSizing("width: 20px; height: 20px; margin: 5px;")
		parent := Constraints{Min: Size{Width: 20}, Max: Size{Width: 3}}
		Expect(sizing.resolve(Size{}, parent)).To(Equal(resolvedSizing{outer: Size{Width: 3}}))
	})

	It("keeps extreme compiled values finite even when edge sums exceed the UI size range", func() {
		sizing := compileSizing(`
			padding: 3.402823466e38px; border-width: 3.402823466e38px;
			margin: 0 1e38px; flex-grow: 3.402823466e38; item-gap: 3.402823466e38px;
		`)
		Expect(sizing.grow).To(Equal(float32(math.MaxFloat32)))
		Expect(sizing.gap).To(Equal(float32(math.MaxFloat32)))
		parent := Constraints{Max: Size{Width: math.MaxFloat32, Height: float32(math.Inf(1))}}
		intrinsic := Size{Width: math.MaxFloat32, Height: math.MaxFloat32}
		remaining := float32(float64(math.MaxFloat32) - 2*float64(sizing.box.margin.Left))
		Expect(sizing.resolve(intrinsic, parent)).To(Equal(resolvedSizing{
			outer:  Size{Width: math.MaxFloat32, Height: math.MaxFloat32},
			border: Size{Width: remaining, Height: math.MaxFloat32},
		}))
	})

	It("treats unusable legacy geometry inputs as empty without changing legacy constraints", func() {
		sizing := compileSizing("")
		intrinsic := Size{Width: -5, Height: float32(math.NaN())}
		parent := Constraints{Max: Size{Width: float32(math.Inf(1)), Height: float32(math.NaN())}}
		Expect(sizing.resolve(intrinsic, parent)).To(Equal(resolvedSizing{}))
	})
})
