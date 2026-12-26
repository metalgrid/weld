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

func hostPaintCommands(element ui.Element) []ui.PaintCommand {
	context := ui.NewPaintContext(ui.Point{})
	element.Paint(context)
	return context.Commands()
}

var _ = ginkgo.Describe("Compiled host layout", func() {
	const key = "registered-host"
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}

	ginkgo.DescribeTable("uses compiled layout and paint, then restores typed defaults when detached",
		func(typeName string, makeWidget func(Style) (ui.Element, *styleMetadata)) {
			defaults := DefaultStyle()
			defaults.FontPath = "default-font"
			element, meta := makeWidget(defaults)
			meta.SetStyleClasses("primary")
			context := &ui.LayoutContext{Measure: func(_, _ string, size float32) (ui.Size, error) {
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

			// Publish a nonempty snapshot before detaching to distinguish the two paths.
			Expect(bindings.Reload(base, nil, nil)).To(Succeed())
			Expect(element.Layout(context, constraints)).To(Equal(ui.Size{Width: 18, Height: 28}))
			meta.hostBinding = nil
			Expect(element.Layout(context, constraints)).To(Equal(ui.Size{Width: 24, Height: 32}))
			Expect(hostPaintCommands(element)).To(ContainElement(And(
				HaveField("Text", "Save"), HaveField("FontSize", defaults.FontSize), HaveField("Color", defaults.TextColor),
				HaveField("FontPath", defaults.FontPath), HaveField("Rect", ui.Rect{X: 8, Y: 8, Width: 8, Height: 16}),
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

	ginkgo.It("uses attached defaults without changing the detached defaults", func() {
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
				presentation.Checked,
				presentation.Pressed | presentation.Disabled,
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
		choice.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(choice.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("no registered state")))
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
		context := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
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
		Expect(choice.Layout(context, constraints)).To(Equal(ui.Size{Width: 50, Height: 32}))
	})

	ginkgo.It("requires the inactive state even for a plain checked choice", func() {
		checked := NewCheckboxState()
		checked.SetChecked(true)
		group := NewRadioGroupState()
		group.Select("choice")
		checkbox := NewCheckbox("choice", "On", checked, DefaultStyle(), nil)
		radio := NewRadio("choice", group, "On", DefaultStyle(), nil)
		for _, choice := range []struct {
			ui.Element
			*styleMetadata
		}{{checkbox, &checkbox.styleMetadata}, {radio, &radio.styleMetadata}} {
			bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
				Key: key, Type: choice.typeName, States: []presentation.State{presentation.Focused | presentation.Checked},
			}}, css.ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
			Expect(choice.attachHostCSS(bindings, key)).To(Succeed())
			choice.SetStateMetadata(ui.StateMetadata{Focus: true})
			Expect(choice.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring("no registered state 0x2")))
		}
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
		Expect(bindings.Reload([]css.Source{{Name: "invalid.css", Text: `button { font-size: 0px; }`}}, nil, nil)).To(Succeed())
		Expect(button.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring("font size must be positive")))
		Expect(hostPaintCommands(button)).To(Equal(previous))
	})
})

func BenchmarkCheckedChoiceHostLayout(b *testing.B) {
	const state = presentation.Focused | presentation.Checked
	bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{
		{Key: "checkbox", Type: "checkbox", States: []presentation.State{presentation.Focused, state}},
		{Key: "radio", Type: "radio", States: []presentation.State{presentation.Focused, state}},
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
	bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
		Key: "host", Type: "button", ID: "save", Classes: []string{"primary"},
	}}, css.ThemeLight)
	if err != nil {
		b.Fatal(err)
	}
	if err := bindings.Reload([]css.Source{{Name: "host.css", Text: rules}}, nil, nil); err != nil {
		b.Fatal(err)
	}

	style := DefaultStyle()
	style.FontSize, style.Padding, style.BorderRadius = 20, 2, 3
	style.TextColor = ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
	style.BackgroundColor = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
	style.Margin = ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}
	typed := NewButton("save", "Save", style, nil)
	compiled := NewButton("save", "Save", DefaultStyle(), nil)
	if err := compiled.attachHostCSS(bindings, "host"); err != nil {
		b.Fatal(err)
	}

	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
	want, err := typed.Layout(nil, constraints)
	if err != nil {
		b.Fatal(err)
	}
	got, err := compiled.Layout(nil, constraints)
	if err != nil {
		b.Fatal(err)
	}
	if got != want || !reflect.DeepEqual(hostPaintCommands(compiled), hostPaintCommands(typed)) {
		b.Fatal("compiled CSS and typed defaults produce different geometry or commands")
	}
	for _, tc := range []struct {
		name   string
		button *Button
	}{
		{"TypedDefaults", typed},
		{"CompiledSnapshot", compiled},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := tc.button.Layout(nil, constraints); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

var _ = ginkgo.Describe("Widget style resolution", func() {
	ginkgo.It("combines file declarations, selector specificity, and typed constructor fields", func() {
		defaults := DefaultStyle()
		defaults.FontPath = "custom.ttf"
		defaults.Background = &ui.NineTile{Path: "panel.png", Slice: ui.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}}
		button := NewButton("save", "Save", defaults, nil)
		theme, err := newFileThemePaths(`
			button {
				padding: 4px; font-size: 20px; background-color: #123;
				color: #010203; selection-color: #040506; indicator-size: 24px; gap: 6px;
				margin-left: 2px;
			}
			#save { padding: 20px; margin: 3px; }
			#save:hover { padding: 9px; }
		`, "", "").load(button)
		Expect(err).NotTo(HaveOccurred())

		want := defaults
		want.Padding, want.FontSize, want.IndicatorSize, want.ItemGap = 20, 20, 24, 6
		want.TextColor = ui.Color{R: 1, G: 2, B: 3, A: 255}
		want.SelectionColor = ui.Color{R: 4, G: 5, B: 6, A: 255}
		want.BackgroundColor = ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
		want.Margin = ui.Edges{Top: 3, Right: 3, Bottom: 3, Left: 3}
		Expect(theme.HostStyle(button)).To(Equal(want))
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		want.Padding = 9
		Expect(theme.HostStyle(button)).To(Equal(want))
		button.SetStateMetadata(ui.StateMetadata{})
		want.Padding = 20
		Expect(theme.HostStyle(button)).To(Equal(want))
	})

	ginkgo.DescribeTable("applies declaration order within a block",
		func(declarations string, left float32) {
			button := NewButton("save", "Save", DefaultStyle(), nil)
			theme, err := newFileThemePaths("button { "+declarations+" }", "", "").load(button)
			Expect(err).NotTo(HaveOccurred())
			Expect(theme.HostStyle(button)).To(HaveField("Margin", ui.Edges{Top: 1, Right: 1, Bottom: 1, Left: left}))
		},
		ginkgo.Entry("shorthand wins", "margin-left: 9px; margin: 1px;", float32(1)),
		ginkgo.Entry("longhand wins", "margin: 1px; margin-left: 9px;", float32(9)),
	)

	ginkgo.It("validates the effective style after CSS replaces constructor fields", func() {
		button := NewButton("save", "Save", Style{}, nil)
		theme, err := newFileThemePaths(`button { font-size: 20px; padding: 8px; }`, "", "").load(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(theme.HostStyle(button)).To(And(HaveField("FontSize", float32(20)), HaveField("Padding", float32(8))))
	})

	ginkgo.It("applies bounded radius, gradient, and shadow declarations", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		theme, err := newFileThemePaths(`
			button {
				border-radius: 64px;
				gradient: linear-gradient(to right, #01020304, #05060708);
				shadow: -128px 128px 64px 0 #09080706;
			}
		`, "", "").load(button)
		Expect(err).NotTo(HaveOccurred())
		style, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(style.BorderRadius).To(Equal(float32(64)))
		Expect(style.Gradient).To(Equal(&ui.Gradient{
			From:      ui.Color{R: 1, G: 2, B: 3, A: 4},
			To:        ui.Color{R: 5, G: 6, B: 7, A: 8},
			Direction: ui.GradientToRight,
		}))
		Expect(style.Shadow).To(Equal(&ui.Shadow{Offset: ui.Point{X: -128, Y: 128}, Blur: 64}))
		Expect(style.ShadowColor).To(Equal(ui.Color{R: 9, G: 8, B: 7, A: 6}))
	})

	ginkgo.DescribeTable("validates typed shadow radii before replacing the paint style", func(radius float32) {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		style := DefaultStyle()
		style.Shadow = &ui.Shadow{Radius: 64}
		Expect(button.LayoutResolved(nil, constraints, style)).Error().NotTo(HaveOccurred())
		before := hostPaintCommands(button)
		Expect(before).To(ContainElement(And(HaveField("Type", ui.PaintShadow), HaveField("Shadow.Radius", float32(64)))))

		style.Shadow.Radius = radius
		Expect(button.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("shadow radius")))
		Expect(hostPaintCommands(button)).To(Equal(before))
	},
		ginkgo.Entry("radius above range", float32(65)),
		ginkgo.Entry("radius below range", float32(-1)),
	)

	ginkgo.DescribeTable("rejects malformed, unsupported, or invalid CSS before attachment",
		func(declarations, message string) {
			button := NewButton("save", "Save", DefaultStyle(), nil)
			theme, err := newFileThemePaths("button { "+declarations+" }", "", "").load(button)
			Expect(theme).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(button.hostBinding).To(BeNil())
		},
		ginkgo.Entry("missing colon", "padding", "expected ':'"),
		ginkgo.Entry("unknown property", "unknown-width: 10px;", `unknown property "unknown-width"`),
		ginkgo.Entry("invalid number", "font-size: nope;", `invalid value for property "font-size"`),
		ginkgo.Entry("overridden invalid value", "padding: nope; padding: 8px;", `invalid value for property "padding"`),
		ginkgo.Entry("radius above range", "border-radius: 65px;", "invalid border radius"),
		ginkgo.Entry("radius below range", "border-radius: -1px;", `invalid value for property "border-radius"`),
		ginkgo.Entry("unknown gradient direction", "gradient: linear-gradient(to left, #000, #fff);", `invalid value for property "gradient"`),
		ginkgo.Entry("missing gradient stop", "gradient: linear-gradient(to bottom, #000);", `invalid value for property "gradient"`),
		ginkgo.Entry("shadow offset above range", "shadow: 129 0 0 0 #000;", `invalid value for property "shadow"`),
		ginkgo.Entry("shadow offset below range", "shadow: 0 -129 0 0 #000;", `invalid value for property "shadow"`),
		ginkgo.Entry("shadow blur above range", "shadow: 0 0 65 0 #000;", `invalid value for property "shadow"`),
		ginkgo.Entry("shadow blur below range", "shadow: 0 0 -1 0 #000;", `invalid value for property "shadow"`),
		ginkgo.Entry("shadow spread below range", "shadow: 0 0 0 -1 #000;", `invalid value for property "shadow"`),
		ginkgo.Entry("shadow spread above range", "shadow: 0 0 0 65 #000;", `invalid value for property "shadow"`),
		ginkgo.Entry("malformed shadow", "shadow: 0 nope #000;", `invalid value for property "shadow"`),
		ginkgo.Entry("shadow radius in shorthand", "shadow: 0 0 0 0 64 #000;", `invalid value for property "shadow"`),
	)
})
