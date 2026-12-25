package widget

import (
	"testing"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("FileTheme.HostStyle", func() {
	ginkgo.It("reads the current palette using frozen selectors without updating layout or paint", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		button.SetStyleClasses("primary")
		button.SetInlineStyle("font-size: invalid")
		paths := newFileThemePaths(`
			button { background-color: #000; }
			button#save.primary { background-color: var(--surface); }
			button#save.primary:hover:focus:active { font-size: 19px; }
			button#save.primary:hover:focus:active:disabled { font-size: 21px; }
		`, `:root { --surface: #123; }`, `:root { --surface: #456; }`)
		theme, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())

		light, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(light.BackgroundColor).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))
		Expect(light.FontSize).To(Equal(DefaultStyle().FontSize))
		Expect(button.width).To(BeZero())
		Expect(button.style).To(Equal(DefaultStyle()))

		constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 150}}
		preview := light
		preview.FontSize = 25
		Expect(button.LayoutResolved(nil, constraints, preview)).Error().NotTo(HaveOccurred())
		paint := hostPaintCommands(button)
		Expect(paint).To(ContainElement(HaveField("FontSize", float32(25))))
		Expect(theme.HostStyle(button)).To(Equal(light))

		button.SetStyleClasses("secondary")
		button.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true, Active: true})
		Expect(theme.HostStyle(button)).To(HaveField("FontSize", float32(19)))
		button.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true, Active: true, Disabled: true})
		Expect(theme.SetDark(true)).To(Succeed())
		dark, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(dark.BackgroundColor).To(Equal(ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}))
		Expect(dark.FontSize).To(Equal(float32(21)))
		writeThemeCSS(paths.dark, `:root { --surface: #abc; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(theme.HostStyle(button)).To(HaveField("BackgroundColor.R", uint8(0xaa)))
		Expect(hostPaintCommands(button)).To(Equal(paint))
		Expect(light.BackgroundColor.R).To(Equal(uint8(0x11)))
		Expect(dark.BackgroundColor.R).To(Equal(uint8(0x44)))
		Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(button)).To(ContainElement(HaveField("FontSize", float32(21))))
	})

	ginkgo.It("owns the constructor and compiled pointer fields", func() {
		defaults := DefaultStyle()
		defaults.Background = &ui.NineTile{Path: "constructor.png"}
		defaults.Gradient = &ui.Gradient{From: ui.Color{R: 9}, Direction: ui.GradientToBottom}
		defaults.Shadow = &ui.Shadow{Blur: 9}
		button := NewButton("save", "Save", defaults, nil)
		paths := newFileThemePaths("", `
			button { gradient: linear-gradient(to bottom, #123, #456); shadow: 0 1 3 1 #abc; }
		`, "")
		theme, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())
		defaults.Background.Path = "later.png"
		defaults.Gradient.From.R = 8
		defaults.Shadow.Blur = 8

		light, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		light.Background.Path = "preview.png"
		light.Gradient.From.R = 99
		light.Shadow.Blur = 99
		Expect(theme.HostStyle(button)).To(And(
			HaveField("Background.Path", "constructor.png"),
			HaveField("Gradient.From.R", uint8(0x11)),
			HaveField("Shadow.Blur", float32(3)),
		))
		Expect(theme.SetDark(true)).To(Succeed())
		dark, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(dark).To(And(
			HaveField("Background.Path", "constructor.png"),
			HaveField("Gradient.From.R", uint8(9)),
			HaveField("Shadow.Blur", float32(9)),
		))
		dark.Gradient.From.R = 88
		dark.Shadow.Blur = 88
		Expect(theme.HostStyle(button)).To(And(
			HaveField("Gradient.From.R", uint8(9)),
			HaveField("Shadow.Blur", float32(9)),
		))
	})

	ginkgo.It("combines the live interaction and checked selectors but excludes Switch parts", func() {
		check, group, toggle := NewCheckboxState(), NewRadioGroupState(), NewSwitchState()
		box := NewCheckbox("box", "Box", check, DefaultStyle(), nil)
		radio := NewRadio("option", group, "Option", DefaultStyle(), nil)
		control := NewSwitch("toggle", "Toggle", toggle, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			checkbox:checked, radio:checked, switch:checked { background-color: #111; }
			checkbox:hover:focus:active:disabled:checked,
			radio:hover:focus:active:disabled:checked,
			switch:hover:focus:active:disabled:checked { background-color: #222; }
			switch:hover:focus:active:disabled:checked::part(track) { background-color: #333; }
			switch:hover:focus:active:disabled:checked::part(thumb) { background-color: #444; }
		`, "", "")
		theme, err := paths.load(box, radio, control)
		Expect(err).NotTo(HaveOccurred())
		state := ui.StateMetadata{Hover: true, Focus: true, Active: true, Disabled: true}
		for _, choice := range []interface {
			ui.Element
			SetStateMetadata(ui.StateMetadata)
		}{box, radio, control} {
			choice.SetStateMetadata(state)
			Expect(theme.HostStyle(choice)).To(HaveField("BackgroundColor", DefaultStyle().BackgroundColor))
		}
		check.SetChecked(true)
		group.Select(radio.ID())
		toggle.SetChecked(true)
		for _, choice := range []ui.Element{box, radio, control} {
			Expect(theme.HostStyle(choice)).To(HaveField("BackgroundColor.R", uint8(0x22)))
		}
		group.Select("another-option")
		Expect(theme.HostStyle(radio)).To(HaveField("BackgroundColor", DefaultStyle().BackgroundColor))
		control.SetStateMetadata(ui.StateMetadata{})
		Expect(theme.HostStyle(control)).To(HaveField("BackgroundColor.R", uint8(0x11)))
	})

	ginkgo.It("rejects unloaded themes, invalid elements and old attachments", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		paths := newFileThemePaths("", "", "")
		first, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())
		for _, unloaded := range []*FileTheme{nil, new(FileTheme)} {
			Expect(unloaded.HostStyle(button)).Error().To(MatchError(ContainSubstring("not loaded")))
		}
		Expect(first.HostStyle(nil)).Error().To(MatchError(ContainSubstring("nil element")))
		Expect(first.HostStyle((*Button)(nil))).Error().To(MatchError(ContainSubstring("nil element")))
		search := NewDropdown("search", nil, NewDropdownState(), DefaultStyle(), nil, true).SearchInput()
		Expect(first.HostStyle(search)).Error().To(MatchError(ContainSubstring("unsupported element type")))
		detached := NewButton(button.ID(), "Detached", DefaultStyle(), nil)
		Expect(first.HostStyle(detached)).Error().To(MatchError(ContainSubstring("not attached")))

		second, err := paths.load(detached)
		Expect(err).NotTo(HaveOccurred())
		Expect(second.HostStyle(button)).Error().To(MatchError(ContainSubstring("different theme")))
		replacement, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(first.HostStyle(button)).Error().To(MatchError(ContainSubstring("different theme")))
		Expect(replacement.HostStyle(button)).To(Equal(DefaultStyle()))
	})

	ginkgo.DescribeTable("rejects a missing checked-selector state",
		func(element ui.Element, reason string) {
			theme, err := newFileThemePaths("", "", "").load(element)
			Expect(err).NotTo(HaveOccurred())
			Expect(theme.HostStyle(element)).Error().To(MatchError(ContainSubstring(reason)))
		},
		ginkgo.Entry("checkbox", NewCheckbox("box", "Box", nil, DefaultStyle(), nil), "checkbox state is required"),
		ginkgo.Entry("radio", NewRadio("option", nil, "Option", DefaultStyle(), nil), "radio group state is required"),
		ginkgo.Entry("switch", NewSwitch("toggle", "Toggle", nil, DefaultStyle(), nil), "switch state is required"),
	)

	ginkgo.It("does not allocate when the resolved style has no pointer fields", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		control := NewSwitch("toggle", "Toggle", NewSwitchState(), DefaultStyle(), nil)
		theme, err := newFileThemePaths(`button, switch { padding: 3px; }`, "", "").load(button, control)
		Expect(err).NotTo(HaveOccurred())
		for _, element := range []ui.Element{button, control} {
			var style Style
			allocs := testing.AllocsPerRun(100, func() {
				style, err = theme.HostStyle(element)
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(style.Padding).To(Equal(float32(3)))
			Expect(allocs).To(BeZero(), "%T", element)
		}
	})
})
