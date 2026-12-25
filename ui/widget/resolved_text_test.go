package widget

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type resolvedTextWidget interface {
	ui.Element
	LayoutResolved(*ui.LayoutContext, ui.Constraints, Style) (ui.Size, error)
	InlineStyle() string
	SetInlineStyle(string)
}

var _ = ginkgo.DescribeTable("layout with a complete text widget style", func(makeWidget func(Style) resolvedTextWidget) {
	const invalidInline = "font-size: bogus;"
	defaults := DefaultStyle()
	resolved := Style{
		FontPath: "resolved-font", FontSize: 20, Padding: 4, TextColor: ui.Color{R: 220, A: 255},
		Margin: ui.Edges{Top: 1, Left: 2}, Shadow: new(ui.Shadow{Blur: 2}),
		Background: new(ui.NineTile{Slice: ui.Edges{Top: -1}}), // No image path: ignore the slice.
		Gradient:   new(ui.Gradient{From: defaults.BackgroundColor, To: defaults.SelectionColor}),
	}
	styleForLegacy := resolved
	styleForLegacy.Background = nil
	styleForLegacy.Shadow = new(*resolved.Shadow)
	styleForLegacy.Gradient = new(*resolved.Gradient)
	legacy := makeWidget(styleForLegacy)
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
	expectedSize, err := legacy.Layout(nil, constraints)
	Expect(err).NotTo(HaveOccurred())
	expectedPaint := ui.NewPaintContext(ui.Point{})
	legacy.Paint(expectedPaint)

	element := makeWidget(defaults)
	element.SetInlineStyle(invalidInline)
	sheet, err := ui.ParseStyleSheet(`button, label { font-size: bogus; }`)
	Expect(err).NotTo(HaveOccurred())
	layout := &ui.LayoutContext{StyleSheet: sheet}
	size, err := element.LayoutResolved(layout, constraints, resolved)
	Expect(err).NotTo(HaveOccurred())
	Expect(size).To(Equal(expectedSize))
	resolved.Gradient.Direction = ui.GradientToRight
	resolved.Shadow.Blur = 10
	paint := ui.NewPaintContext(ui.Point{})
	element.Paint(paint)
	Expect(paint.Commands()).To(Equal(expectedPaint.Commands()))
	Expect(element.InlineStyle()).To(Equal(invalidInline))
	Expect(element.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring("invalid inline style")))

	element.SetInlineStyle("")
	Expect(paintCommandsForWidget(element)).To(ContainElement(And(
		HaveField("Text", "text"), HaveField("FontSize", defaults.FontSize), HaveField("Color", defaults.TextColor),
	)))
	Expect(element.LayoutResolved(nil, constraints, Style{})).Error().To(MatchError(ContainSubstring("font size must be positive")))
	bad := defaults
	bad.Padding = float32(math.NaN())
	Expect(element.LayoutResolved(nil, constraints, bad)).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
	failure := errors.New("test measurement failure")
	layout.Measure = func(string, string, float32) (ui.Size, error) { return ui.Size{}, failure }
	Expect(element.LayoutResolved(layout, constraints, defaults)).Error().To(MatchError(failure))
},
	ginkgo.Entry("button", func(style Style) resolvedTextWidget { return NewButton("button", "text", style, nil) }),
	ginkgo.Entry("label", func(style Style) resolvedTextWidget { return NewLabel("label", "text", style) }),
)
