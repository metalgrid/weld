package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type resolverTestElement struct {
	styleMetadata
	id ui.ID
}

func (e *resolverTestElement) ID() ui.ID { return e.id }
func (e *resolverTestElement) Layout(*ui.LayoutContext, ui.Constraints) (ui.Size, error) {
	return ui.Size{}, nil
}
func (e *resolverTestElement) Paint(*ui.PaintContext)                      {}
func (e *resolverTestElement) HandleEvent(*ui.EventContext, ui.Event) bool { return true }

var _ = ginkgo.Describe("Widget style resolution", func() {
	ginkgo.It("resolves defaults, stylesheet rules, and inline declarations", func() {
		element := &resolverTestElement{
			id:           ui.ID("save"),
			typeName:     "button",
			defaultStyle: DefaultStyle(),
			inline:       "padding: 20; margin: 3",
		}
		sheet, err := ui.ParseStyleSheet(`button { padding: 4; font-size: 20; background-color: #112233; }`)
		Expect(err).NotTo(HaveOccurred())
		style := DefaultStyle()
		err = element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)
		Expect(err).NotTo(HaveOccurred())
		Expect(style.Padding).To(Equal(float32(20)))
		Expect(style.FontSize).To(Equal(float32(20)))
		Expect(style.Margin).To(Equal(ui.Edges{Top: 3, Right: 3, Bottom: 3, Left: 3}))
		Expect(style.BackgroundColor).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))
	})

	ginkgo.It("keeps constructor defaults when interaction styles change", func() {
		element := &resolverTestElement{id: ui.ID("save"), typeName: "button", defaultStyle: DefaultStyle()}
		sheet, err := ui.ParseStyleSheet(`button { padding: 4; } button:hover { padding: 9; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: sheet}
		style := DefaultStyle()

		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Padding).To(Equal(float32(4)))
		element.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Padding).To(Equal(float32(9)))
		element.SetStateMetadata(ui.StateMetadata{})
		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Padding).To(Equal(float32(4)))
	})

	ginkgo.It("rejects malformed, unsupported, and invalid declarations", func() {
		sheet, err := ui.ParseStyleSheet(`button { width: 10; }`)
		Expect(err).NotTo(HaveOccurred())
		element := &resolverTestElement{id: ui.ID("save"), typeName: "button", defaultStyle: DefaultStyle()}
		style := DefaultStyle()
		err = element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)
		Expect(err).To(MatchError(ContainSubstring("unsupported declaration")))

		element.inline = "padding"
		err = element.resolveStyle(nil, element, &style)
		Expect(err).To(MatchError(ContainSubstring("malformed declaration")))

		sheet, err = ui.ParseStyleSheet(`button { font-size: nope; }`)
		Expect(err).NotTo(HaveOccurred())
		element.inline = ""
		err = element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)
		Expect(err).To(MatchError(ContainSubstring("invalid number")))
	})

	ginkgo.It("maps the existing style property families", func() {
		element := &resolverTestElement{
			id:           ui.ID("save"),
			defaultStyle: DefaultStyle(),
			inline: "text-color: #010203; selection-color: #040506; font-path: custom.ttf; " +
				"indicator-size: 24; item-gap: 6; background: panel.png; background-slice: 1 2 3 4; margin-left: 5",
		}
		style := DefaultStyle()
		Expect(element.resolveStyle(nil, element, &style)).To(Succeed())
		Expect(style.TextColor).To(Equal(ui.Color{R: 1, G: 2, B: 3, A: 255}))
		Expect(style.SelectionColor).To(Equal(ui.Color{R: 4, G: 5, B: 6, A: 255}))
		Expect(style.FontPath).To(Equal("custom.ttf"))
		Expect(style.IndicatorSize).To(Equal(float32(24)))
		Expect(style.ItemGap).To(Equal(float32(6)))
		Expect(style.Margin.Left).To(Equal(float32(5)))
		Expect(style.Background).NotTo(BeNil())
		Expect(style.Background.Path).To(Equal("panel.png"))
		Expect(style.Background.Slice).To(Equal(ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}))
	})

	ginkgo.It("resolves shorthand and longhand declarations by cascade origin", func() {
		element := &resolverTestElement{id: ui.ID("save"), typeName: "button", defaultStyle: DefaultStyle()}
		sheet, err := ui.ParseStyleSheet(`button { margin-left: 2; } #save { margin: 1; }`)
		Expect(err).NotTo(HaveOccurred())
		style := DefaultStyle()
		Expect(element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)).To(Succeed())
		Expect(style.Margin).To(Equal(ui.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1}))

		element.inline = "margin: 5"
		Expect(element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)).To(Succeed())
		Expect(style.Margin).To(Equal(ui.Edges{Top: 5, Right: 5, Bottom: 5, Left: 5}))
	})

	ginkgo.It("restores constructor defaults when style inputs are removed", func() {
		element := &resolverTestElement{id: ui.ID("save"), typeName: "button", defaultStyle: DefaultStyle(), inline: "padding: 20"}
		context := &ui.LayoutContext{}
		style := DefaultStyle()
		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Padding).To(Equal(float32(20)))

		sheet, err := ui.ParseStyleSheet(`button { padding: 12; }`)
		Expect(err).NotTo(HaveOccurred())
		element.inline = ""
		context.StyleSheet = sheet
		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Padding).To(Equal(float32(12)))

		context.StyleSheet = nil
		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Padding).To(Equal(DefaultStyle().Padding))
	})

	ginkgo.It("uses declaration order within a block", func() {
		element := &resolverTestElement{id: ui.ID("save"), typeName: "button", defaultStyle: DefaultStyle()}
		style := DefaultStyle()
		sheet, err := ui.ParseStyleSheet(`button { margin-left: 9; margin: 1; }`)
		Expect(err).NotTo(HaveOccurred())
		Expect(element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)).To(Succeed())
		Expect(style.Margin).To(Equal(ui.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1}))

		sheet, err = ui.ParseStyleSheet(`button { margin: 1; margin-left: 9; }`)
		Expect(err).NotTo(HaveOccurred())
		Expect(element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)).To(Succeed())
		Expect(style.Margin).To(Equal(ui.Edges{Top: 1, Right: 1, Bottom: 1, Left: 9}))
	})

	ginkgo.It("validates overridden declaration occurrences", func() {
		element := &resolverTestElement{id: ui.ID("save"), typeName: "button", defaultStyle: DefaultStyle(), inline: "padding: nope; padding: 8"}
		style := DefaultStyle()
		err := element.resolveStyle(nil, element, &style)
		Expect(err).To(MatchError(ContainSubstring("invalid number")))

		sheet, parseErr := ui.ParseStyleSheet(`button { padding: nope; padding: 8; }`)
		Expect(parseErr).NotTo(HaveOccurred())
		element.inline = ""
		err = element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)
		Expect(err).To(MatchError(ContainSubstring("invalid number")))
	})

	ginkgo.It("clears a nine-tile background when its path is removed", func() {
		defaults := DefaultStyle()
		defaults.Background = &ui.NineTile{Path: "panel.png", Slice: ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}}
		element := &resolverTestElement{id: ui.ID("save"), defaultStyle: defaults, inline: "background: none"}
		style := defaults
		Expect(element.resolveStyle(nil, element, &style)).To(Succeed())
		Expect(style.Background).To(BeNil())
	})

	ginkgo.It("validates declarations independently of overridden defaults", func() {
		element := &resolverTestElement{id: ui.ID("save"), defaultStyle: Style{}, inline: "font-size: 20; padding: 8"}
		style := Style{}
		Expect(element.resolveStyle(nil, element, &style)).To(Succeed())
		Expect(style.FontSize).To(Equal(float32(20)))
		Expect(style.Padding).To(Equal(float32(8)))
	})
})

var _ = ginkgo.Describe("Widget visual declarations", func() {
	ginkgo.It("applies bounded radius, gradient, and shadow declarations", func() {
		element := &resolverTestElement{
			id:           ui.ID("save"),
			defaultStyle: DefaultStyle(),
			inline:       "border-radius: 64; gradient: linear-gradient(to right, #01020304, #05060708); shadow: -128 128 64 0 #09080706; shadow-radius: 64",
		}
		style := DefaultStyle()
		Expect(element.resolveStyle(nil, element, &style)).To(Succeed())
		Expect(style.BorderRadius).To(Equal(float32(64)))
		Expect(style.Gradient).To(Equal(&ui.Gradient{
			From:      ui.Color{R: 1, G: 2, B: 3, A: 4},
			To:        ui.Color{R: 5, G: 6, B: 7, A: 8},
			Direction: ui.GradientToRight,
		}))
		Expect(style.Shadow).To(Equal(&ui.Shadow{
			Offset: ui.Point{X: -128, Y: 128},
			Blur:   64,
			Spread: 0,
			Radius: 64,
		}))
		Expect(style.ShadowColor).To(Equal(ui.Color{R: 9, G: 8, B: 7, A: 6}))
	})

	ginkgo.DescribeTable("rejects malformed or out-of-range declarations",
		func(declaration, message string) {
			element := &resolverTestElement{id: ui.ID("save"), defaultStyle: DefaultStyle(), inline: declaration}
			style := DefaultStyle()
			err := element.resolveStyle(nil, element, &style)
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		ginkgo.Entry("radius above range", "border-radius: 65", "between 0 and 64"),
		ginkgo.Entry("radius below range", "border-radius: -1", "between 0 and 64"),
		ginkgo.Entry("unknown gradient direction", "gradient: linear-gradient(to left, #000000, #ffffff)", "invalid gradient direction"),
		ginkgo.Entry("missing gradient stop", "gradient: linear-gradient(to bottom, #000000)", "expected two stops"),
		ginkgo.Entry("shadow offset above range", "shadow: 129 0 0 0 #000000", "x offset"),
		ginkgo.Entry("shadow offset below range", "shadow: 0 -129 0 0 0 #000000", "y offset"),
		ginkgo.Entry("shadow blur above range", "shadow: 0 0 65 0 #000000", "blur"),
		ginkgo.Entry("shadow blur below range", "shadow: 0 0 -1 0 #000000", "blur"),
		ginkgo.Entry("shadow spread below range", "shadow: 0 0 0 -1 #000000", "spread"),
		ginkgo.Entry("shadow spread above range", "shadow: 0 0 0 65 #000000", "spread"),
		ginkgo.Entry("shadow radius above range", "shadow: 0 0 0 0 65 #000000", "radius"),
		ginkgo.Entry("shadow radius below range", "shadow: 0 0 0 0 -1 #000000", "radius"),
		ginkgo.Entry("malformed shadow", "shadow: 0 nope #000000", "invalid shadow"),
	)
})

var _ = ginkgo.Describe("Widget visual cascade origins", func() {
	ginkgo.It("keeps theme gradients behind constructor nine-tiles until inline background clears both", func() {
		defaults := DefaultStyle()
		defaults.Background = &ui.NineTile{Path: "default.png"}
		element := &resolverTestElement{id: ui.ID("save"), typeName: "button", defaultStyle: defaults}
		sheet, err := ui.ParseStyleSheet(`button { gradient: linear-gradient(to right, #01020304, #05060708); }`)
		Expect(err).NotTo(HaveOccurred())
		style := defaults
		context := &ui.LayoutContext{StyleSheet: sheet}
		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Background).NotTo(BeNil())
		Expect(style.Gradient).NotTo(BeNil())

		element.inline = "background: none"
		Expect(element.resolveStyle(context, element, &style)).To(Succeed())
		Expect(style.Background).To(BeNil())
		Expect(style.Gradient).To(BeNil())
	})

	ginkgo.It("allows an inline gradient after a theme clears the background", func() {
		defaults := DefaultStyle()
		defaults.Background = &ui.NineTile{Path: "default.png"}
		element := &resolverTestElement{
			id:           ui.ID("save"),
			typeName:     "button",
			defaultStyle: defaults,
			inline:       "gradient: linear-gradient(to right, #01020304, #05060708)",
		}
		sheet, err := ui.ParseStyleSheet(`button { background: none; }`)
		Expect(err).NotTo(HaveOccurred())
		style := defaults
		Expect(element.resolveStyle(&ui.LayoutContext{StyleSheet: sheet}, element, &style)).To(Succeed())
		Expect(style.Background).To(BeNil())
		Expect(style.Gradient).NotTo(BeNil())
	})
})
