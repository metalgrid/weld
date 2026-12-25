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
}

var _ = ginkgo.DescribeTable("layout with a complete text widget style", func(makeWidget func(Style) resolvedTextWidget) {
	defaults := DefaultStyle()
	resolved := Style{
		FontPath: "resolved-font", FontSize: 20, Padding: 4, TextColor: ui.Color{R: 220, A: 255},
		Margin: ui.Edges{Top: 1, Left: 2}, Shadow: new(ui.Shadow{Blur: 2}),
		Background: new(ui.NineTile{Slice: ui.Edges{Top: -1}}), // No image path: ignore the slice.
		Gradient:   new(ui.Gradient{From: defaults.BackgroundColor, To: defaults.SelectionColor}),
	}
	constructorStyle := resolved
	constructorStyle.Background = nil
	constructorStyle.Shadow = new(*resolved.Shadow)
	constructorStyle.Gradient = new(*resolved.Gradient)
	reference := makeWidget(constructorStyle)
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
	expectedSize, err := reference.Layout(nil, constraints)
	Expect(err).NotTo(HaveOccurred())
	expectedPaint := hostPaintCommands(reference)

	element := makeWidget(defaults)
	paths := newFileThemePaths("", `button, label { font-size: 18px; }`, "")
	theme, err := paths.load(element)
	Expect(err).NotTo(HaveOccurred())
	size, err := element.LayoutResolved(nil, constraints, resolved)
	Expect(err).NotTo(HaveOccurred())
	Expect(size).To(Equal(expectedSize))
	resolved.Gradient.Direction = ui.GradientToRight
	resolved.Shadow.Blur = 10
	Expect(hostPaintCommands(element)).To(Equal(expectedPaint))

	writeThemeCSS(paths.light, `button, label { font-size: bogus; }`)
	Expect(theme.Reload()).To(MatchError(ContainSubstring("font-size")))
	Expect(hostPaintCommands(element)).To(Equal(expectedPaint))
	Expect(paintCommandsForWidget(element)).To(ContainElement(And(
		HaveField("Text", "text"), HaveField("FontSize", float32(18)), HaveField("Color", defaults.TextColor),
	)))
	writeThemeCSS(paths.light, "")
	Expect(theme.Reload()).To(Succeed())
	Expect(paintCommandsForWidget(element)).To(ContainElement(And(
		HaveField("Text", "text"), HaveField("FontSize", defaults.FontSize), HaveField("Color", defaults.TextColor),
	)))
	Expect(element.LayoutResolved(nil, constraints, Style{})).Error().To(MatchError(ContainSubstring("font size must be positive")))
	bad := defaults
	bad.Padding = float32(math.NaN())
	Expect(element.LayoutResolved(nil, constraints, bad)).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
	failure := errors.New("test measurement failure")
	layout := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) { return ui.Size{}, failure }}
	Expect(element.LayoutResolved(layout, constraints, defaults)).Error().To(MatchError(failure))
},
	ginkgo.Entry("button", func(style Style) resolvedTextWidget { return NewButton("button", "text", style, nil) }),
	ginkgo.Entry("label", func(style Style) resolvedTextWidget { return NewLabel("label", "text", style) }),
)
