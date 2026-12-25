package ui

import (
	"errors"
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Text geometry", func() {
	// "fié" with an fi ligature. Neither the interior rune boundary of
	// the ligature nor the interior byte of é is an available caret stop.
	geometry := TextGeometry{
		Size: Size{Width: 13, Height: 10},
		Clusters: []TextCluster{
			{Start: 0, End: 2, Bounds: Rect{X: 1, Y: 2, Width: 6, Height: 8}},
			{Start: 2, End: 4, Bounds: Rect{X: 8, Y: 2, Width: 4, Height: 8}},
		},
		EndCaret: Rect{X: 14, Y: 2, Height: 8},
	}

	It("returns carets only at cluster boundaries and the native endpoint", func() {
		Expect(geometry.CaretAt(0)).To(Equal(Rect{X: 1, Y: 2, Height: 8}))
		Expect(geometry.CaretAt(2)).To(Equal(Rect{X: 8, Y: 2, Height: 8}))
		Expect(geometry.CaretAt(4)).To(Equal(geometry.EndCaret))
		for _, offset := range []int{-1, 1, 3, 5} {
			Expect(geometry.CaretAt(offset)).Error().To(MatchError(ContainSubstring("not a shaping cluster boundary")))
		}
	})

	It("hits the nearest caret, preferring the trailing stop in a tie", func() {
		for _, hit := range []struct {
			x      float32
			offset int
		}{{-100, 0}, {4.375, 0}, {4.5, 2}, {10.875, 2}, {11, 4}, {14, 4}, {100, 4}, {float32(math.NaN()), 0}} {
			Expect(geometry.HitTest(hit.x)).To(Equal(hit.offset), "x=%v", hit.x)
		}
	})

	It("handles coincident stops without producing an interior offset", func() {
		withZeroWidthCluster := TextGeometry{Clusters: []TextCluster{
			{Start: 0, End: 1}, {Start: 1, End: 3, Bounds: Rect{Width: 6}},
		}, EndCaret: Rect{X: 6}}
		Expect(withZeroWidthCluster.HitTest(-1)).To(BeZero())
		Expect(withZeroWidthCluster.HitTest(0)).To(Equal(1))
		Expect(withZeroWidthCluster.HitTest(6)).To(Equal(3))
	})

	It("has one caret for empty text", func() {
		empty := TextGeometry{EndCaret: Rect{Height: 10}}
		Expect(empty.Clusters).To(BeEmpty())
		Expect(empty.CaretAt(0)).To(Equal(empty.EndCaret))
		Expect(empty.CaretAt(1)).Error().To(HaveOccurred())
		Expect(empty.HitTest(10)).To(BeZero())
	})

	It("reports absent shaping without disabling ordinary measurement", func() {
		for _, context := range []*LayoutContext{nil, {}} {
			Expect(context.ShapeText("text", "", 10)).Error().To(MatchError(ErrTextShapeUnsupported))
			Expect(context.MeasureText("text", "", 10)).To(Equal(Size{Width: 24, Height: 12}))
		}
	})

	It("delegates the original text and font arguments and preserves errors", func() {
		shapeErr := errors.New("test font failed")
		context := &LayoutContext{Shape: func(text, path string, size float32) (TextGeometry, error) {
			Expect(text).To(Equal("fié"))
			Expect(path).To(Equal("test.ttf"))
			Expect(size).To(Equal(float32(17.5)))
			return TextGeometry{}, shapeErr
		}}
		Expect(context.ShapeText("fié", "test.ttf", 17.5)).Error().To(MatchError(shapeErr))
	})
})
