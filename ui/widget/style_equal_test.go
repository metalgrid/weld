package widget

import (
	"testing"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func collectionTestStyle() Style {
	style := DefaultStyle()
	style.FontPath = "default-font"
	style.Margin = ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}
	style.BorderRadius = 5
	style.Background = &ui.NineTile{Path: "image.png", Slice: ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}}
	style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor, Direction: ui.GradientToBottom}
	style.Shadow = &ui.Shadow{Offset: ui.Point{X: 1, Y: 2}, Blur: 3, Spread: 4, Radius: 5}
	style.ShadowColor = ui.Color{A: 120}
	return style
}

var _ = ginkgo.Describe("Style equality", func() {
	ginkgo.It("compares optional payloads by value rather than address", func() {
		style := collectionTestStyle()
		copy := style.clone()
		Expect(copy.Background).NotTo(BeIdenticalTo(style.Background))
		Expect(copy.Gradient).NotTo(BeIdenticalTo(style.Gradient))
		Expect(copy.Shadow).NotTo(BeIdenticalTo(style.Shadow))
		Expect(style.equal(copy)).To(BeTrue())
		Expect(Style{}.equal(Style{})).To(BeTrue())
	})

	ginkgo.DescribeTable("distinguishes a change to any style field", func(change func(*Style)) {
		style := collectionTestStyle()
		changed := style.clone()
		change(&changed)
		Expect(style.equal(changed)).To(BeFalse())
		Expect(changed.equal(style)).To(BeFalse())
	},
		ginkgo.Entry("text color", func(s *Style) { s.TextColor.A-- }),
		ginkgo.Entry("background color", func(s *Style) { s.BackgroundColor.G++ }),
		ginkgo.Entry("selection color", func(s *Style) { s.SelectionColor.B++ }),
		ginkgo.Entry("font path", func(s *Style) { s.FontPath = "another-font" }),
		ginkgo.Entry("font size", func(s *Style) { s.FontSize += 0.125 }),
		ginkgo.Entry("padding", func(s *Style) { s.Padding = 0 }),
		ginkgo.Entry("top margin", func(s *Style) { s.Margin.Top++ }),
		ginkgo.Entry("right margin", func(s *Style) { s.Margin.Right++ }),
		ginkgo.Entry("bottom margin", func(s *Style) { s.Margin.Bottom++ }),
		ginkgo.Entry("left margin", func(s *Style) { s.Margin.Left++ }),
		ginkgo.Entry("indicator size", func(s *Style) { s.IndicatorSize++ }),
		ginkgo.Entry("item gap", func(s *Style) { s.ItemGap++ }),
		ginkgo.Entry("background presence", func(s *Style) { s.Background = nil }),
		ginkgo.Entry("background path", func(s *Style) { s.Background.Path = "another.png" }),
		ginkgo.Entry("top background slice", func(s *Style) { s.Background.Slice.Top++ }),
		ginkgo.Entry("right background slice", func(s *Style) { s.Background.Slice.Right++ }),
		ginkgo.Entry("bottom background slice", func(s *Style) { s.Background.Slice.Bottom++ }),
		ginkgo.Entry("left background slice", func(s *Style) { s.Background.Slice.Left++ }),
		ginkgo.Entry("border radius", func(s *Style) { s.BorderRadius++ }),
		ginkgo.Entry("gradient presence", func(s *Style) { s.Gradient = nil }),
		ginkgo.Entry("gradient start color", func(s *Style) { s.Gradient.From.R++ }),
		ginkgo.Entry("gradient end color", func(s *Style) { s.Gradient.To.G++ }),
		ginkgo.Entry("gradient direction", func(s *Style) { s.Gradient.Direction = ui.GradientToRight }),
		ginkgo.Entry("shadow presence", func(s *Style) { s.Shadow = nil }),
		ginkgo.Entry("shadow x offset", func(s *Style) { s.Shadow.Offset.X++ }),
		ginkgo.Entry("shadow y offset", func(s *Style) { s.Shadow.Offset.Y++ }),
		ginkgo.Entry("shadow blur", func(s *Style) { s.Shadow.Blur++ }),
		ginkgo.Entry("shadow spread", func(s *Style) { s.Shadow.Spread++ }),
		ginkgo.Entry("shadow radius", func(s *Style) { s.Shadow.Radius++ }),
		ginkgo.Entry("shadow color", func(s *Style) { s.ShadowColor.A++ }),
	)
})

type resolvedCollection interface {
	LayoutResolved(*ui.LayoutContext, ui.Constraints, Style) (ui.Size, error)
}

// Both collections show two rows and stay expanded throughout the test and benchmark.
func newStyleTestList(style Style) resolvedCollection {
	return NewList("list", []string{"Parent", "Child"}, NewListState(), style, nil)
}

func newStyleTestTree(style Style) resolvedCollection {
	state := NewTreeState()
	state.SetExpanded("parent", true)
	root := &TreeNode{ID: "parent", Label: "Parent", Children: []*TreeNode{{ID: "child", Label: "Child"}}}
	return NewTree("tree", root, state, style, nil)
}

var _ = ginkgo.DescribeTable("Collection layout reuses equivalent styles and remeasures changes",
	func(newCollection func(Style) resolvedCollection) {
		style := collectionTestStyle()
		collection := newCollection(style)
		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 500}}
		measurements := 0
		context := &ui.LayoutContext{Measure: func(_, _ string, size float32) (ui.Size, error) {
			measurements++
			return ui.Size{Width: size, Height: size}, nil
		}}
		initial, err := collection.LayoutResolved(context, constraints, style)
		Expect(err).NotTo(HaveOccurred())
		Expect(measurements).To(Equal(2))
		Expect(collection.LayoutResolved(context, constraints, style.clone())).To(Equal(initial))
		Expect(measurements).To(Equal(2))

		style.FontSize += 0.125
		largerFont := ui.Size{Width: initial.Width + 0.125, Height: initial.Height + 0.25}
		Expect(collection.LayoutResolved(context, constraints, style)).To(Equal(largerFont))
		Expect(measurements).To(Equal(4))

		style.Padding++
		morePadding := ui.Size{Width: largerFont.Width + 2, Height: largerFont.Height + 6}
		Expect(collection.LayoutResolved(context, constraints, style)).To(Equal(morePadding))
		Expect(measurements).To(Equal(6))

		// Mutating the caller's payload must not also change the cached style.
		style.Shadow.Spread++
		moreShadow := ui.Size{Width: morePadding.Width + 2, Height: morePadding.Height + 2}
		Expect(collection.LayoutResolved(context, constraints, style)).To(Equal(moreShadow))
		Expect(measurements).To(Equal(8))
		Expect(collection.LayoutResolved(context, constraints, style.clone())).To(Equal(moreShadow))
		Expect(measurements).To(Equal(8))
	},
	ginkgo.Entry("list", newStyleTestList),
	ginkgo.Entry("tree", newStyleTestTree),
)

func BenchmarkCollectionSteadyLayout(b *testing.B) {
	b.Run("List", func(b *testing.B) { benchmarkCollectionSteadyLayout(b, newStyleTestList) })
	b.Run("Tree", func(b *testing.B) { benchmarkCollectionSteadyLayout(b, newStyleTestTree) })
}

func benchmarkCollectionSteadyLayout(b *testing.B, newCollection func(Style) resolvedCollection) {
	style := collectionTestStyle()
	collection := newCollection(style)
	constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 500}}
	context := &ui.LayoutContext{Measure: func(_, _ string, size float32) (ui.Size, error) {
		return ui.Size{Width: size, Height: size}, nil
	}}
	if _, err := collection.LayoutResolved(context, constraints, style); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := collection.LayoutResolved(context, constraints, style); err != nil {
			b.Fatal(err)
		}
	}
}
