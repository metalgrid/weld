package widget

import (
	"reflect"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// attachHostCSS replaces the attachment only after validating the new host.
func (m *styleMetadata) attachHostCSS(bindings *presentation.Bindings, key string) error {
	binding, err := newHostCSSBinding(bindings, key, m.typeName)
	if err != nil {
		return err
	}
	m.hostBinding = binding
	return nil
}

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

func hostPaintCommands(element ui.Element) []ui.PaintCommand {
	context := ui.NewPaintContext(ui.Point{})
	element.Paint(context)
	return context.Commands()
}

var _ = ginkgo.Describe("Compiled host layout", func() {
	const key = "registered-host"
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}

	ginkgo.DescribeTable("uses compiled layout and paint, then restores legacy declarations when detached",
		func(typeName string, makeWidget func(Style) (ui.Element, *styleMetadata)) {
			defaults := DefaultStyle()
			defaults.FontPath = "default-font"
			element, meta := makeWidget(defaults)
			meta.SetStyleClasses("primary")
			meta.SetInlineStyle("font-size: bogus")
			badSheet, err := ui.ParseStyleSheet(`button, label { padding: bogus; }`)
			Expect(err).NotTo(HaveOccurred())
			context := &ui.LayoutContext{StyleSheet: badSheet, Measure: func(_, _ string, size float32) (ui.Size, error) {
				return ui.Size{Width: size / 2, Height: size}, nil
			}}
			bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
				Key: key, Type: typeName, ID: "save", Classes: []string{"primary"},
				States: []presentation.State{presentation.Hovered | presentation.Focused},
			}}, css.ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			base := []css.Source{{Name: "host.css", Text: `
				#save.primary { font-size: 20px; padding: 2px; margin: 1px 2px 3px 4px; color: #123; }
				#save.primary:hover:focus { font-size: 24px; padding: 0; color: transparent; }
			`}}
			Expect(bindings.Reload(base, nil, nil)).To(Succeed())
			Expect(meta.attachHostCSS(bindings, key)).To(Succeed())
			Expect(element.Layout(context, constraints)).To(Equal(ui.Size{Width: 20, Height: 28}))
			Expect(hostPaintCommands(element)).To(ContainElement(And(
				HaveField("Text", "Save"), HaveField("FontSize", float32(20)), HaveField("FontPath", defaults.FontPath),
				HaveField("Color", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}),
				HaveField("Rect", ui.Rect{X: 6, Y: 3, Width: 10, Height: 20}),
			)))

			meta.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true})
			Expect(element.Layout(context, constraints)).To(Equal(ui.Size{Width: 18, Height: 28}))
			Expect(hostPaintCommands(element)).To(ContainElement(And(
				HaveField("Text", "Save"), HaveField("FontSize", float32(24)), HaveField("Color", ui.Color{}),
				HaveField("Rect", ui.Rect{X: 4, Y: 1, Width: 12, Height: 24}),
			)))

			Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
			Expect(element.Layout(context, constraints)).To(Equal(ui.Size{Width: 24, Height: 32}))
			Expect(hostPaintCommands(element)).To(ContainElement(And(
				HaveField("Text", "Save"), HaveField("FontSize", defaults.FontSize), HaveField("Color", defaults.TextColor),
			)))
			Expect(meta.StyleMetadata()).To(Equal(ui.StyleMetadata{Type: typeName, Classes: []string{"primary"}}))
			Expect(meta.InlineStyle()).To(Equal("font-size: bogus"))

			meta.hostBinding = nil
			Expect(element.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("invalid stylesheet")))
			legacy, err := ui.ParseStyleSheet(`#save { font-size: 18; padding: 3; color: #456; }`)
			Expect(err).NotTo(HaveOccurred())
			context.StyleSheet = legacy
			Expect(element.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("invalid inline style")))
			meta.SetInlineStyle("font-size: 14")
			Expect(element.Layout(context, constraints)).To(Equal(ui.Size{Width: 13, Height: 20}))
			Expect(hostPaintCommands(element)).To(ContainElement(And(
				HaveField("Text", "Save"), HaveField("FontSize", float32(14)),
				HaveField("Color", ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}),
			)))
		},
		ginkgo.Entry("button", "button", func(style Style) (ui.Element, *styleMetadata) {
			button := NewButton("save", "Save", style, nil)
			return button, &button.styleMetadata
		}),
		ginkgo.Entry("label", "label", func(style Style) (ui.Element, *styleMetadata) {
			label := NewLabel("save", "Save", style)
			return label, &label.styleMetadata
		}),
	)

	ginkgo.It("uses attached defaults without changing the legacy defaults", func() {
		label := NewLabel("caption", "Caption", DefaultStyle())
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: key, Type: "label"}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		Expect(label.attachHostCSS(bindings, key)).To(Succeed())
		label.hostBinding.defaults = new(label.defaultStyle)

		label.SetFont("updated-font", 20)
		Expect(label.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(label)).To(ContainElement(HaveField("FontSize", DefaultStyle().FontSize)))

		label.hostBinding = nil
		Expect(label.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(label)).To(ContainElement(And(HaveField("FontSize", float32(20)), HaveField("FontPath", "updated-font"))))
	})

	ginkgo.It("lays out and paints a choice indicator with compiled host values", func() {
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
			Key: key, Type: "checkbox", ID: "choice", States: []presentation.State{
				presentation.Pressed | presentation.Disabled | presentation.Checked,
			},
		}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		base := []css.Source{{Name: "choice.css", Text: `
			#choice { indicator-size: 20px; gap: 5px; padding: 0; background-color: #123; }
			#choice:active:disabled:checked { indicator-size: 24px; gap: 0; selection-color: transparent; border-radius: 3px; }
		`}}
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		state := NewCheckboxState()
		choice := NewCheckbox("choice", "On", state, DefaultStyle(), nil)
		Expect(choice.attachHostCSS(bindings, key)).To(Succeed())
		context := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 10, Height: 12}, nil
		}}
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 35, Height: 20}))
		commands := hostPaintCommands(choice)
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Color).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))
		Expect(commands[1].Rect.X).To(Equal(float32(25)))

		state.SetChecked(true)
		Expect(choice.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("no registered state 0x8")))
		choice.SetStateMetadata(ui.StateMetadata{Active: true, Disabled: true})
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 34, Height: 24}))
		commands = hostPaintCommands(choice)
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Type).To(Equal(ui.PaintRoundedRect))
		Expect(commands[0].RoundedRect.Radius).To(Equal(float32(3)))
		Expect(commands[0].Color).To(BeZero())
		Expect(commands[1].Text).To(Equal("x"))
		Expect(commands[2].Rect.X).To(Equal(float32(24)))
	})

	ginkgo.It("uses :checked rather than :selected for the externally selected radio", func() {
		const interaction = presentation.Hovered | presentation.Focused
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
			Key: key, Type: "radio", ID: "choice",
			States: []presentation.State{interaction, interaction | presentation.Checked, interaction | presentation.Selected, presentation.Hovered | presentation.Selected},
		}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "radio.css", Text: `
			#choice { indicator-size: 20px; gap: 3px; padding: 0; }
			#choice:hover:focus:checked { indicator-size: 26px; gap: 0; selection-color: #abc; }
			#choice:hover:focus:selected { indicator-size: 60px; }
		`}}, nil, nil)).To(Succeed())
		legacy, err := ui.ParseStyleSheet(`#choice { indicator-size: 15; item-gap: 2; padding: 1; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: legacy, Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 10, Height: 12}, nil
		}}
		group := NewRadioGroupState()
		choice := NewRadio("choice", group, "On", DefaultStyle(), nil)
		Expect(choice.attachHostCSS(bindings, key)).To(Succeed())
		choice.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true})
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 33, Height: 20}))
		Expect(hostPaintCommands(choice)[0].Text).To(Equal("○"))

		group.Select(choice.ID())
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 36, Height: 26}))
		checked := hostPaintCommands(choice)
		Expect(checked[0].Text).To(Equal("●"))
		Expect(checked[0].Color).To(Equal(ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}))

		choice.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(choice.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("no registered state 0x9")))
		Expect(hostPaintCommands(choice)).To(Equal(checked))
		Expect(choice.LayoutResolved(context, constraints, DefaultStyle())).To(Equal(ui.Size{Width: 50, Height: 32}))
		Expect(hostPaintCommands(choice)[0].Color).To(Equal(DefaultStyle().SelectionColor))
		choice.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true})
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 36, Height: 26}))
		Expect(hostPaintCommands(choice)).To(Equal(checked))

		group.Select("other")
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 33, Height: 20}))
		Expect(hostPaintCommands(choice)[0].Text).To(Equal("○"))
		choice.hostBinding = nil
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 29, Height: 17}))
	})

	ginkgo.It("reports binding and projection failures without falling back or replacing the last paint style", func() {
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: key, Type: "button"}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		button := NewButton("save", "Save", DefaultStyle(), nil)
		Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		previous := hostPaintCommands(button)
		Expect(button.attachHostCSS(nil, key)).To(MatchError(ContainSubstring("requires presentation bindings")))
		Expect(button.attachHostCSS(bindings, key)).To(MatchError(ContainSubstring("published CSS snapshot")))
		Expect(button.hostBinding).To(BeNil())
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		Expect(button.attachHostCSS(bindings, key)).To(Succeed())
		Expect(button.attachHostCSS(bindings, "unregistered")).To(MatchError(ContainSubstring(`"unregistered" is not registered`)))
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(button.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring(`"registered-host" has no registered state 0x1`)))
		button.SetStateMetadata(ui.StateMetadata{})
		Expect(bindings.Reload([]css.Source{{Name: "asymmetric.css", Text: `button { padding: 1px 2px; }`}}, nil, nil)).To(Succeed())
		Expect(button.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring("nonuniform effective padding")))
		Expect(hostPaintCommands(button)).To(Equal(previous))
	})
})

func BenchmarkCheckedChoiceHostLayout(b *testing.B) {
	const state = presentation.Focused | presentation.Checked
	bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{
		{Key: "checkbox", Type: "checkbox", States: []presentation.State{state}},
		{Key: "radio", Type: "radio", States: []presentation.State{state}},
	}, css.ThemeLight)
	if err != nil {
		b.Fatal(err)
	}
	if err := bindings.Reload([]css.Source{{Name: "choices.css", Text: `:checked:focus { indicator-size: 20px; }`}}, nil, nil); err != nil {
		b.Fatal(err)
	}
	checked := NewCheckboxState()
	checked.SetChecked(true)
	group := NewRadioGroupState()
	group.Select("radio")
	checkbox := NewCheckbox("checkbox", "On", checked, DefaultStyle(), nil)
	radio := NewRadio("radio", group, "On", DefaultStyle(), nil)
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
	for _, choice := range []struct {
		ui.Element
		*styleMetadata
	}{{checkbox, &checkbox.styleMetadata}, {radio, &radio.styleMetadata}} {
		b.Run(choice.typeName, func(b *testing.B) {
			choice.SetStateMetadata(ui.StateMetadata{Focus: true})
			if err := choice.attachHostCSS(bindings, choice.typeName); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := choice.Layout(nil, constraints); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkButtonHostLayout(b *testing.B) {
	const rules = `button#save.primary { font-size: 20px; padding: 2px; color: #123; background-color: #456; border-radius: 3px; margin: 1px 2px 3px 4px; }`
	sheet, err := ui.ParseStyleSheet(rules)
	if err != nil {
		b.Fatal(err)
	}
	bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
		Key: "host", Type: "button", ID: "save", Classes: []string{"primary"},
	}}, css.ThemeLight)
	if err != nil {
		b.Fatal(err)
	}
	if err := bindings.Reload([]css.Source{{Name: "host.css", Text: rules}}, nil, nil); err != nil {
		b.Fatal(err)
	}
	legacy := NewButton("save", "Save", DefaultStyle(), nil)
	compiled := NewButton("save", "Save", DefaultStyle(), nil)
	legacy.SetStyleClasses("primary")
	compiled.SetStyleClasses("primary")
	if err := compiled.attachHostCSS(bindings, "host"); err != nil {
		b.Fatal(err)
	}
	context := &ui.LayoutContext{StyleSheet: sheet}
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
	want, err := legacy.Layout(context, constraints)
	if err != nil {
		b.Fatal(err)
	}
	got, err := compiled.Layout(context, constraints)
	if err != nil {
		b.Fatal(err)
	}
	if got != want || !reflect.DeepEqual(hostPaintCommands(compiled), hostPaintCommands(legacy)) {
		b.Fatal("compiled and legacy paths produce different geometry or commands")
	}
	for _, tc := range []struct {
		name   string
		button *Button
	}{
		{"LegacyStylesheet", legacy},
		{"CompiledSnapshot", compiled},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := tc.button.Layout(context, constraints); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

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
