package widget_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const allStyleSubjectStates = widget.StyleHover | widget.StyleFocus | widget.StyleActive |
	widget.StyleChecked | widget.StyleDisabled | widget.StyleSelected

type styleSubjectFS struct {
	files  fstest.MapFS
	sealed bool
}

func (source *styleSubjectFS) Open(name string) (fs.File, error) {
	if source.sealed {
		ginkgo.Fail(fmt.Sprintf("style lookup or palette switch opened %q", name))
	}
	return source.files.Open(name)
}

func newStyleSubjectFiles(base, light, dark string) fstest.MapFS {
	return fstest.MapFS{
		"base.css":  {Data: []byte(base)},
		"light.css": {Data: []byte(light)},
		"dark.css":  {Data: []byte(dark)},
	}
}

func expectStyleSubjectValue[T any](get func() (T, bool), want T) {
	ginkgo.GinkgoHelper()
	got, present := get()
	Expect(present).To(BeTrue(), "expected a declared property with value %v", want)
	Expect(got).To(Equal(want))
}

var _ = ginkgo.Describe("Public custom style subjects", func() {
	const mixedCSS = `
		button#save, shell#panel { background-color: var(--surface); }
		shell#panel::part(rim) { border-color: var(--surface); }
	`
	const (
		lightCSS = `:root { --surface: #123456; }`
		darkCSS  = `:root { --surface: #abcdef; }`
	)
	lightFill := ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 255}
	darkFill := ui.Color{R: 0xab, G: 0xcd, B: 0xef, A: 255}

	expectMixed := func(theme *widget.FileTheme, button *widget.Button, frame widget.StyleFrame, want ui.Color) {
		ginkgo.GinkgoHelper()
		host, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(host.BackgroundColor).To(Equal(want))
		_, err = button.Layout(nil, ui.Constraints{Max: ui.Size{Width: 200, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		button.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(
			HaveField("Type", Or(Equal(ui.PaintRect), Equal(ui.PaintRoundedRect))),
			HaveField("Color", want),
		)))
		style, ok := frame.Lookup("0", 0)
		Expect(ok).To(BeTrue(), "custom keys do not collide with widget keys")
		expectStyleSubjectValue(style.Fill, want)
		rim, ok := frame.Part("0", "rim", 0)
		Expect(ok).To(BeTrue())
		expectStyleSubjectValue(rim.BorderColor, want)
	}

	ginkgo.It("loads retained widgets and non-widget subjects from the same local files", func() {
		dir := ginkgo.GinkgoT().TempDir()
		for name, file := range newStyleSubjectFiles(mixedCSS, lightCSS, darkCSS) {
			Expect(os.WriteFile(filepath.Join(dir, name), file.Data, 0o600)).To(Succeed())
		}
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
		options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
			{Key: "0", Type: "shell", ID: "panel", Parts: []string{"rim"}},
		}}
		theme, err := options.LoadFileTheme(filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css"), button)
		Expect(err).NotTo(HaveOccurred())
		expectMixed(theme, button, theme.Styles(), lightFill)
		Expect(theme.SetDark(true)).To(Succeed())
		expectMixed(theme, button, theme.Styles(), darkFill)
	})

	ginkgo.It("exposes typed declarations for standalone subjects, preserving alpha, auto, zero and explicit none", func() {
		files := newStyleSubjectFiles(`
			panel#main.notice {
				color: #0102037f;
				background-color: transparent;
				border-color: #04050680;
				border-width: 0;
				border-radius: 6.5px;
				font-size: 15px;
				padding: 0 2px 3px 4px;
				width: auto;
				height: 0px;
				min-width: 8px;
				max-width: 128px;
				min-height: 7px;
				max-height: 96px;
				gradient: linear-gradient(to right, #11223344, #55667700);
				shadow: -2px 3px 4px 1px #00000011;
				shadow-color: #8899aabb;
			}
			panel#main.notice::part(clear-effects) { gradient: none; shadow: none; }
		`, "", "")
		options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
			{Key: "dialog", Type: "panel", ID: "main", Classes: []string{"notice"}, Parts: []string{"clear-effects", "empty"}},
			{Key: "untargeted", Type: "panel", ID: "other", Classes: []string{"notice"}},
		}}
		theme, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css")
		Expect(err).NotTo(HaveOccurred())
		frame := theme.Styles()
		style, ok := frame.Lookup("dialog", 0)
		Expect(ok).To(BeTrue())
		expectStyleSubjectValue(style.Foreground, ui.Color{R: 1, G: 2, B: 3, A: 0x7f})
		expectStyleSubjectValue(style.Fill, ui.Color{})
		expectStyleSubjectValue(style.BorderColor, ui.Color{R: 4, G: 5, B: 6, A: 0x80})
		expectStyleSubjectValue(style.ShadowColor, ui.Color{R: 0x88, G: 0x99, B: 0xaa, A: 0xbb})
		expectStyleSubjectValue(style.Radius, float32(6.5))
		expectStyleSubjectValue(style.BorderWidth, float32(0))
		expectStyleSubjectValue(style.FontSize, float32(15))
		expectStyleSubjectValue(style.PaddingTop, float32(0))
		expectStyleSubjectValue(style.PaddingRight, float32(2))
		expectStyleSubjectValue(style.PaddingBottom, float32(3))
		expectStyleSubjectValue(style.PaddingLeft, float32(4))
		expectStyleSubjectValue(style.Width, widget.StyleLength{Auto: true})
		expectStyleSubjectValue(style.Height, widget.StyleLength{PX: 0})
		expectStyleSubjectValue(style.MinWidth, widget.StyleLength{PX: 8})
		expectStyleSubjectValue(style.MaxWidth, widget.StyleLength{PX: 128})
		expectStyleSubjectValue(style.MinHeight, widget.StyleLength{PX: 7})
		expectStyleSubjectValue(style.MaxHeight, widget.StyleLength{PX: 96})

		wantGradient := ui.Gradient{
			From:      ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 0x44},
			To:        ui.Color{R: 0x55, G: 0x66, B: 0x77, A: 0},
			Direction: ui.GradientToRight,
		}
		expectShadow := func(style widget.ResolvedStyle) *ui.Shadow {
			ginkgo.GinkgoHelper()
			shadow, present := style.Shadow()
			Expect(present).To(BeTrue())
			Expect(shadow).To(And(
				HaveField("Offset", ui.Point{X: -2, Y: 3}),
				HaveField("Blur", float32(4)),
				HaveField("Spread", float32(1)),
			))
			return shadow
		}
		expectStyleSubjectValue(style.Gradient, new(wantGradient))
		gradient, _ := style.Gradient()
		shadow := expectShadow(style)
		*gradient, *shadow = ui.Gradient{}, ui.Shadow{}
		expectStyleSubjectValue(style.Gradient, new(wantGradient))
		expectShadow(style)
		again, ok := frame.Lookup("dialog", 0)
		Expect(ok).To(BeTrue())
		expectStyleSubjectValue(again.Gradient, new(wantGradient))
		expectShadow(again)

		cleared, ok := frame.Part("dialog", "clear-effects", 0)
		Expect(ok).To(BeTrue())
		gradient, ok = cleared.Gradient()
		Expect(ok).To(BeTrue())
		Expect(gradient).To(BeNil())
		shadow, ok = cleared.Shadow()
		Expect(ok).To(BeTrue())
		Expect(shadow).To(BeNil())
		_, ok = cleared.Foreground()
		Expect(ok).To(BeFalse(), "a targeted part does not inherit the host's foreground")
		_, ok = cleared.ShadowColor()
		Expect(ok).To(BeFalse(), "a part does not inherit the host's shadow color")

		untargetedHost, ok := frame.Lookup("untargeted", 0)
		Expect(ok).To(BeTrue())
		untargetedPart, ok := frame.Part("dialog", "empty", 0)
		Expect(ok).To(BeTrue())
		for _, empty := range []widget.ResolvedStyle{untargetedHost, untargetedPart} {
			_, ok = empty.Fill()
			Expect(ok).To(BeFalse(), "missing fill is not transparent fill")
			_, ok = empty.BorderWidth()
			Expect(ok).To(BeFalse(), "missing width is not explicit zero")
			_, ok = empty.Width()
			Expect(ok).To(BeFalse(), "missing size is not auto")
			_, ok = empty.Gradient()
			Expect(ok).To(BeFalse(), "missing gradient is not explicit none")
			_, ok = empty.Shadow()
			Expect(ok).To(BeFalse(), "missing shadow is not explicit none")
		}
	})

	ginkgo.It("cascades every supported state subset and resolves parts by their registered names", func() {
		files := newStyleSubjectFiles(`
			panel { font-size: 10px; }
			panel.notice { font-size: 11px; }
			panel#main { font-size: 12px; }
			#main:hover { padding-top: 1px; }
			#main:focus { padding-right: 2px; }
			#main:active { padding-bottom: 3px; }
			#main:checked { padding-left: 4px; }
			#main:disabled { border-width: 5px; }
			#main:selected { border-radius: 6px; }
			#main::part(rim) { border-width: 7px; }
			#main:hover:selected::part(rim) { border-width: 8px; }
		`, `panel { font-size: 99px; }`, "")
		options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
			{Key: "panel", Type: "panel", ID: "main", Classes: []string{"notice"}, States: allStyleSubjectStates, Parts: []string{"rim"}},
			{Key: "passive", Type: "badge", States: widget.StyleFocus, Parts: []string{"rim"}},
		}}
		theme, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css")
		Expect(err).NotTo(HaveOccurred())
		frame := theme.Styles()
		flags := [...]widget.StyleState{widget.StyleHover, widget.StyleFocus, widget.StyleActive, widget.StyleChecked, widget.StyleDisabled, widget.StyleSelected}
		for subset := range 1 << len(flags) {
			var state widget.StyleState
			for bit, flag := range flags {
				if subset&(1<<bit) != 0 {
					state |= flag
				}
			}
			style, ok := frame.Lookup("panel", state)
			Expect(ok).To(BeTrue(), "state subset %06b", subset)
			expectStyleSubjectValue(style.FontSize, float32(12))
			for bit, get := range [...]func() (float32, bool){
				style.PaddingTop, style.PaddingRight, style.PaddingBottom, style.PaddingLeft, style.BorderWidth, style.Radius,
			} {
				value, present := get()
				wantPresent := subset&(1<<bit) != 0
				Expect(present).To(Equal(wantPresent), "state subset %06b, property bit %d", subset, bit)
				if wantPresent {
					Expect(value).To(Equal(float32(bit+1)), "state subset %06b, property bit %d", subset, bit)
				}
			}
			rim, ok := frame.Part("panel", "rim", state)
			Expect(ok).To(BeTrue(), "part state subset %06b", subset)
			wantWidth := float32(7)
			if state&(widget.StyleHover|widget.StyleSelected) == widget.StyleHover|widget.StyleSelected {
				wantWidth = 8
			}
			expectStyleSubjectValue(rim.BorderWidth, wantWidth)
		}
		for _, query := range []struct {
			key   string
			state widget.StyleState
		}{
			{key: "main"}, // The CSS ID is not a lookup key.
			{key: "panel", state: ^allStyleSubjectStates},
			{key: "passive", state: widget.StyleFocus | widget.StyleHover},
		} {
			_, ok := frame.Lookup(query.key, query.state)
			Expect(ok).To(BeFalse(), "invalid lookup: %+v", query)
			_, ok = frame.Part(query.key, "rim", query.state)
			Expect(ok).To(BeFalse(), "invalid part lookup: %+v", query)
		}
		for _, name := range []string{"", "missing", "top"} {
			_, ok := frame.Part("panel", name, 0)
			Expect(ok).To(BeFalse(), "unregistered part %q", name)
		}
	})

	ginkgo.It("snapshots caller-owned registration data and never opens files during frame reads or palette switches", func() {
		source := new(styleSubjectFS{files: newStyleSubjectFiles(`
			panel#main.original { background-color: var(--surface); }
			panel#main.original:focus::part(rim) { border-color: var(--surface); }
		`, lightCSS, darkCSS)})
		classes, parts := []string{"original"}, []string{"rim"}
		options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
			{Key: "panel", Type: "panel", ID: "main", Classes: classes, States: widget.StyleFocus, Parts: parts},
		}}
		theme, err := options.LoadThemeFS(source, "base.css", "light.css", "dark.css")
		Expect(err).NotTo(HaveOccurred())
		classes[0], parts[0] = "replacement", "new-rim"
		options.Subjects[0] = widget.StyleSubject{Key: "replacement", Type: "badge"}
		expectFrame := func(frame widget.StyleFrame, want ui.Color) {
			ginkgo.GinkgoHelper()
			host, ok := frame.Lookup("panel", 0)
			Expect(ok).To(BeTrue())
			expectStyleSubjectValue(host.Fill, want)
			rim, ok := frame.Part("panel", "rim", widget.StyleFocus)
			Expect(ok).To(BeTrue())
			expectStyleSubjectValue(rim.BorderColor, want)
			_, ok = frame.Part("panel", "new-rim", widget.StyleFocus)
			Expect(ok).To(BeFalse())
			_, ok = frame.Lookup("replacement", 0)
			Expect(ok).To(BeFalse())
		}
		source.sealed = true
		light := theme.Styles()
		Expect(theme.SetDark(true)).To(Succeed())
		dark := theme.Styles()
		expectFrame(light, lightFill)
		expectFrame(dark, darkFill)

		source.sealed = false
		source.files["dark.css"].Data = []byte(`
			:root { --surface: #789; }
			panel#main.original:focus { color: #fed; }
		`)
		Expect(theme.Reload()).To(Succeed())
		source.sealed = true
		latest := theme.Styles()
		expectFrame(latest, ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255})
		focused, ok := latest.Lookup("panel", widget.StyleFocus)
		Expect(ok).To(BeTrue())
		expectStyleSubjectValue(focused.Foreground, ui.Color{R: 0xff, G: 0xee, B: 0xdd, A: 255})
		expectFrame(dark, darkFill)
		expectFrame(light, lightFill)
		previouslyFocused, ok := dark.Lookup("panel", widget.StyleFocus)
		Expect(ok).To(BeTrue())
		_, ok = previouslyFocused.Foreground()
		Expect(ok).To(BeFalse(), "an old frame does not see selectors added by reload")
	})

	ginkgo.DescribeTable("keeps both palettes and their attached widgets when the inactive palette is invalid",
		func(badPalette string, activeDark bool) {
			files := newStyleSubjectFiles(mixedCSS, lightCSS, darkCSS)
			button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
			options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
				{Key: "0", Type: "shell", ID: "panel", Parts: []string{"rim"}},
			}}
			theme, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css", button)
			Expect(err).NotTo(HaveOccurred())
			Expect(theme.SetDark(activeDark)).To(Succeed())
			wantActive := lightFill
			if activeDark {
				wantActive = darkFill
			}
			old := theme.Styles()
			files["light.css"].Data = []byte(`:root { --surface: #456; }`)
			files["dark.css"].Data = []byte(`:root { --surface: #789; }`)
			files[badPalette].Data = append(files[badPalette].Data, ` shell#panel::part(rim) { border-color: var(--undefined-ink); }`...)
			Expect(theme.Reload()).To(MatchError(ContainSubstring(badPalette)))
			expectMixed(theme, button, theme.Styles(), wantActive)
			Expect(theme.SetDark(false)).To(Succeed())
			expectMixed(theme, button, theme.Styles(), lightFill)
			Expect(theme.SetDark(true)).To(Succeed())
			expectMixed(theme, button, theme.Styles(), darkFill)

			files["light.css"].Data = []byte(`:root { --surface: #456; }`)
			files["dark.css"].Data = []byte(`:root { --surface: #789; }`)
			Expect(theme.Reload()).To(Succeed())
			expectMixed(theme, button, theme.Styles(), ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255})
			Expect(theme.SetDark(false)).To(Succeed())
			expectMixed(theme, button, theme.Styles(), ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255})
			style, ok := old.Lookup("0", 0)
			Expect(ok).To(BeTrue())
			expectStyleSubjectValue(style.Fill, wantActive)
		},
		ginkgo.Entry("bad dark while light is active", "dark.css", false),
		ginkgo.Entry("bad light while dark is active", "light.css", true),
	)

	ginkgo.It("rejects a custom CSS identity that duplicates a retained widget without replacing its attachment", func() {
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
		files := newStyleSubjectFiles(mixedCSS, lightCSS, darkCSS)
		options := widget.ThemeOptions{Subjects: []widget.StyleSubject{
			{Key: "0", Type: "shell", ID: "panel", Parts: []string{"rim"}},
		}}
		theme, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css", button)
		Expect(err).NotTo(HaveOccurred())
		options.Subjects[0] = widget.StyleSubject{Key: "copy", Type: "button", ID: "save"}
		replacement, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css", button)
		Expect(err).To(MatchError(MatchRegexp("identity|duplicate.*ID")))
		Expect(replacement).To(BeNil())
		expectMixed(theme, button, theme.Styles(), lightFill)
	})

	ginkgo.DescribeTable("rejects invalid custom registrations",
		func(subjects []widget.StyleSubject, message string) {
			options := widget.ThemeOptions{Subjects: subjects}
			theme, err := options.LoadThemeFS(newStyleSubjectFiles("", "", ""), "base.css", "light.css", "dark.css")
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(theme).To(BeNil())
		},
		ginkgo.Entry("missing key", []widget.StyleSubject{{Type: "panel"}}, "key"),
		ginkgo.Entry("missing type", []widget.StyleSubject{{Key: "panel"}}, "type"),
		ginkgo.Entry("unknown state", []widget.StyleSubject{{Key: "panel", Type: "panel", States: ^allStyleSubjectStates}}, "state"),
		ginkgo.Entry("duplicate key with distinct CSS identities", []widget.StyleSubject{
			{Key: "panel", Type: "panel"}, {Key: "panel", Type: "badge"},
		}, "key"),
		ginkgo.Entry("duplicate CSS identity with reordered classes", []widget.StyleSubject{
			{Key: "panel", Type: "panel", ID: "main", Classes: []string{"a", "b"}, States: widget.StyleHover},
			{Key: "other", Type: "panel", ID: "main", Classes: []string{"b", "a"}, States: widget.StyleFocus},
		}, "identity"),
		ginkgo.Entry("duplicate part", []widget.StyleSubject{{Key: "panel", Type: "panel", Parts: []string{"rim", "rim"}}}, "part"),
		ginkgo.Entry("empty part", []widget.StyleSubject{{Key: "panel", Type: "panel", Parts: []string{""}}}, "part"),
		ginkgo.Entry("empty class", []widget.StyleSubject{{Key: "panel", Type: "panel", Classes: []string{""}}}, "class"),
	)

	ginkgo.It("rejects each built-in decoration name when used as a custom part", func() {
		files := newStyleSubjectFiles("", "", "")
		for _, name := range []string{"top", "highlight", "shadow", "glow", "fill", "mark"} {
			options := widget.ThemeOptions{Subjects: []widget.StyleSubject{{Key: "panel", Type: "panel", Parts: []string{name}}}}
			theme, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css")
			Expect(err).To(MatchError(ContainSubstring(name)))
			Expect(theme).To(BeNil())
		}
	})

	ginkgo.It("preserves source and registration budgets for standalone subjects", func() {
		files := newStyleSubjectFiles("", "", "")
		const maxSourceBytes = 256 << 10
		files["base.css"].Data = []byte(strings.Repeat(" ", maxSourceBytes))
		options := widget.ThemeOptions{Subjects: []widget.StyleSubject{{Key: "panel", Type: "panel"}}}
		_, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css")
		Expect(err).NotTo(HaveOccurred())
		files["base.css"].Data = append(files["base.css"].Data, ' ')
		_, err = options.LoadThemeFS(files, "base.css", "light.css", "dark.css")
		Expect(err).To(MatchError(ContainSubstring("source limit")))

		files["base.css"].Data = nil
		const maxHosts = 4096
		subjects := make([]widget.StyleSubject, maxHosts+1)
		for i := range subjects {
			id := fmt.Sprintf("panel-%d", i)
			subjects[i] = widget.StyleSubject{Key: id, Type: "panel", ID: id}
		}
		const maxParts = 64
		parts := make([]string, maxParts+1)
		for i := range parts {
			parts[i] = fmt.Sprintf("part-%d", i)
		}
		for _, overBudget := range [][]widget.StyleSubject{
			subjects,
			{{Key: "panel", Type: "panel", Parts: parts}},
		} {
			options := widget.ThemeOptions{Subjects: overBudget}
			theme, err := options.LoadThemeFS(files, "base.css", "light.css", "dark.css")
			Expect(err).To(MatchError(MatchRegexp("limit|4096|4097")))
			Expect(theme).To(BeNil())
		}
	})
})
