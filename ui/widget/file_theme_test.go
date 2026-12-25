package widget

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type fileThemePaths struct{ base, light, dark string }

func newFileThemePaths(base, light, dark string) fileThemePaths {
	dir := ginkgo.GinkgoT().TempDir()
	paths := fileThemePaths{filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css")}
	writeThemeCSS(paths.base, base)
	writeThemeCSS(paths.light, light)
	writeThemeCSS(paths.dark, dark)
	return paths
}

func (p fileThemePaths) load(elements ...ui.Element) (*FileTheme, error) {
	return LoadFileTheme(p.base, p.light, p.dark, elements...)
}

func writeThemeCSS(path, contents string) {
	Expect(os.WriteFile(path, []byte(contents), 0o600)).To(Succeed())
}

var _ = ginkgo.Describe("File themes", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 150}}

	ginkgo.It("uses IDs, classes, and router state during ordinary layout", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		button.SetStyleClasses("primary")
		button.SetInlineStyle("padding: invalid")
		legacy, err := ui.ParseStyleSheet(`button { padding: invalid; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: legacy, Measure: func(_, _ string, size float32) (ui.Size, error) {
			return ui.Size{Width: size, Height: size}, nil
		}}
		paths := newFileThemePaths(`
			:root { --ink: #123; }
			button#save.primary { padding: 2px; color: var(--ink); }
			button#save.primary:hover { color: #234; }
			button#save.primary:hover:focus:active { color: #345; }
			button#save.primary:disabled { color: #456; }
		`, "", `:root { --ink: #789; }`)
		theme, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())
		check := func(red uint8, size float32) {
			Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: size, Height: size}))
			Expect(hostPaintCommands(button)).To(ContainElement(And(HaveField("Text", "Save"), HaveField("Color.R", red))))
		}
		check(0x11, 20)
		var router ui.Router
		Expect(router.Register(button)).To(Succeed())
		_, err = router.Route(ui.Event{Type: ui.EventPointerMove, Target: button.ID()})
		Expect(err).NotTo(HaveOccurred())
		check(0x22, 20)
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: button.ID()})).To(BeTrue())
		check(0x33, 20)
		Expect(router.SetDisabled(button.ID(), true)).To(Succeed())
		check(0x44, 20)
		Expect(router.SetDisabled(button.ID(), false)).To(Succeed())
		Expect(theme.SetDark(true)).To(Succeed())
		check(0x77, 20)

		// Reload keeps the dark variant and matches the original class snapshot.
		button.SetStyleClasses("secondary")
		writeThemeCSS(paths.dark, `button#save.primary { padding: 5px; color: #abc; }`)
		Expect(theme.Reload()).To(Succeed())
		check(0xaa, 26)
		Expect(theme.SetDark(false)).To(Succeed())
		check(0x11, 20)
	})

	ginkgo.It("resolves checked choices and switch parts, and rejects an invalid inactive palette", func() {
		checkboxState := NewCheckboxState()
		radioState := NewRadioGroupState()
		switchState := NewSwitchState()
		box := NewCheckbox("box", "Box", checkboxState, DefaultStyle(), nil)
		radio := NewRadio("option", radioState, "Option", DefaultStyle(), nil)
		control := NewSwitch("toggle", "Toggle", switchState, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			checkbox:checked, radio:checked { selection-color: #123; }
			switch:hover:checked::part(track) { background-color: #456; }
			switch:hover:checked::part(thumb) { background-color: #789; }
		`, `switch { color: #abc; }`, `switch { color: #def; }`)
		theme, err := paths.load(box, radio, control)
		Expect(err).NotTo(HaveOccurred())
		checkboxState.SetChecked(true)
		radioState.Select(radio.ID())
		for _, choice := range []ui.Element{box, radio} {
			Expect(choice.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(hostPaintCommands(choice)).To(ContainElement(HaveField("Color.R", uint8(0x11))))
		}
		var router ui.Router
		Expect(router.Register(control)).To(Succeed())
		_, err = router.Route(ui.Event{Type: ui.EventPointerMove, Target: control.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(control.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		unchecked := hostPaintCommands(control)
		Expect(unchecked).To(HaveLen(3))
		switchState.SetChecked(true)
		checked := hostPaintCommands(control)
		Expect(checked).To(HaveLen(3))
		Expect(checked[0].Color.R).To(Equal(uint8(0x44)))
		Expect(checked[1].Color.R).To(Equal(uint8(0x77)))
		Expect(checked[1].Rect.X).To(BeNumerically(">", unchecked[1].Rect.X))
		Expect(checked[2].Color.R).To(Equal(uint8(0xaa)))

		writeThemeCSS(paths.light, `switch { color: #222; }`)
		writeThemeCSS(paths.dark, `switch:hover:focus:active:disabled:checked { indicator-size: 130px; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("validate dark palette")))
		Expect(control.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(control)).To(Equal(checked))
		Expect(theme.SetDark(true)).To(Succeed()) // Uses the last good dark palette, not the bad file.
		Expect(control.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(control)[2].Color.R).To(Equal(uint8(0xdd)))
	})

	ginkgo.It("leaves both previous attachments in place when a replacement fails", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		control := NewSwitch("toggle", "Toggle", NewSwitchState(), DefaultStyle(), nil)
		paths := newFileThemePaths("", `button, switch { color: #111; }`, `button, switch { color: #222; }`)
		theme, err := paths.load(button, control)
		Expect(err).NotTo(HaveOccurred())
		Expect(theme.SetDark(true)).To(Succeed())
		replacement := newFileThemePaths(`button { color: #333; }`, "", `switch:checked { indicator-size: 130px; }`)
		failed, err := replacement.load(button, control)
		Expect(failed).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("validate dark palette")))
		for _, element := range []ui.Element{button, control} {
			Expect(element.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(hostPaintCommands(element)).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("Color.R", uint8(0x22)))))
		}
		Expect(theme.SetDark(false)).To(Succeed())
		for _, element := range []ui.Element{button, control} {
			Expect(element.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(hostPaintCommands(element)).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("Color.R", uint8(0x11)))))
		}
	})

	ginkgo.It("uses frozen defaults for validation and layout even after the caller changes them", func() {
		style := DefaultStyle()
		style.Background = &ui.NineTile{Path: "track.png"}
		style.Shadow = &ui.Shadow{Radius: 2}
		control := NewSwitch("toggle", "Toggle", NewSwitchState(), style, nil)
		label := NewLabel("caption", "Caption", DefaultStyle())
		paths := newFileThemePaths(`switch { indicator-size: 130px; }`, "", "")
		theme, err := paths.load(control, label)
		Expect(err).NotTo(HaveOccurred())
		style.Background.Path = ""
		style.Shadow.Radius = 0
		label.SetFont("later.ttf", 0)
		Expect(theme.Reload()).To(Succeed())
		Expect(control.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(control)).To(ContainElement(HaveField("Type", ui.PaintNineTile)))
		Expect(label.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(label)).To(ContainElement(HaveField("FontSize", DefaultStyle().FontSize)))
	})

	ginkgo.It("detaches frozen default paths from caller backing strings", func() {
		const fontPath, backgroundPath = "font.ttf", "background.png"
		style := DefaultStyle()
		style.FontPath = strings.Repeat(fontPath, 1<<16)[:len(fontPath)]
		style.Background = &ui.NineTile{Path: strings.Repeat(backgroundPath, 1<<16)[:len(backgroundPath)]}
		button := NewButton("save", "Save", style, nil)
		paths := newFileThemePaths("", "", "")
		_, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())

		frozen := button.hostBinding.defaults
		Expect(frozen.FontPath).To(Equal(fontPath))
		Expect(frozen.Background.Path).To(Equal(backgroundPath))
		Expect(unsafe.StringData(frozen.FontPath)).NotTo(BeIdenticalTo(unsafe.StringData(style.FontPath)))
		Expect(unsafe.StringData(frozen.Background.Path)).NotTo(BeIdenticalTo(unsafe.StringData(style.Background.Path)))
	})

	ginkgo.DescribeTable("refuses theme operations before loading", func(theme *FileTheme) {
		Expect(theme.Reload()).To(MatchError("widget: file theme is not loaded"))
		Expect(theme.SetDark(true)).To(MatchError("widget: file theme is not loaded"))
	},
		ginkgo.Entry("nil receiver", nil),
		ginkgo.Entry("zero receiver", new(FileTheme)),
	)

	ginkgo.DescribeTable("rejects a zero composite before reading files or measuring it", func(element ui.Element, layoutError string) {
		theme, err := LoadFileTheme("", "", "", element)
		Expect(theme).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("element ID must not be empty")))
		Expect(element.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring(layoutError)))
	},
		ginkgo.Entry("Tabs", new(Tabs), "tab state is required"),
		ginkgo.Entry("Dropdown", new(Dropdown), "dropdown state is required"),
		ginkgo.Entry("FontPicker", new(FontPicker), "selection state is required"),
		ginkgo.Entry("FontSizePicker", new(FontSizePicker), "selection state is required"),
		ginkgo.Entry("RadioGroup", new(RadioGroup), "radio group state is required"),
	)

	ginkgo.DescribeTable("rejects bad registrations before reading files", func(elements []ui.Element, reason string) {
		theme, err := LoadFileTheme("", "", "", elements...)
		Expect(theme).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring(reason)))
	},
		ginkgo.Entry("no elements", nil, "requires 1 to"),
		ginkgo.Entry("too many elements", make([]ui.Element, 4097), "requires 1 to 4096 elements, got 4097"),
		ginkgo.Entry("a nil element", []ui.Element{nil}, "nil element"),
		ginkgo.Entry("a typed nil element", []ui.Element{(*Button)(nil)}, "nil element"),
		ginkgo.Entry("an owned search field alone", []ui.Element{NewDropdown("search", nil, NewDropdownState(), DefaultStyle(), nil, true).SearchInput()}, "unsupported element type"),
		ginkgo.Entry("an empty ID", []ui.Element{NewButton("", "Save", DefaultStyle(), nil)}, "element ID must not be empty"),
		ginkgo.Entry("an oversized ID", []ui.Element{NewButton(ui.ID(strings.Repeat("x", 4097)), "Save", DefaultStyle(), nil)}, "element ID size limit exceeded"),
		ginkgo.Entry("a duplicate ID", []ui.Element{NewButton("same", "Save", DefaultStyle(), nil), NewLabel("same", "Caption", DefaultStyle())}, "duplicate element ID"),
	)
})
