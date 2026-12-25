package widget_test

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type fileThemeButtonFiles struct{ base, light, dark string }

func newFileThemeButtonFiles(base, light, dark string) fileThemeButtonFiles {
	ginkgo.GinkgoHelper()
	dir := ginkgo.GinkgoT().TempDir()
	files := fileThemeButtonFiles{
		base:  filepath.Join(dir, "base.css"),
		light: filepath.Join(dir, "light.css"),
		dark:  filepath.Join(dir, "dark.css"),
	}
	files.write(base, light, dark)
	return files
}

func (f fileThemeButtonFiles) write(base, light, dark string) {
	ginkgo.GinkgoHelper()
	for _, file := range []struct{ path, css string }{{f.base, base}, {f.light, light}, {f.dark, dark}} {
		Expect(os.WriteFile(file.path, []byte(file.css), 0o600)).To(Succeed())
	}
}

func (f fileThemeButtonFiles) load(elements ...ui.Element) *widget.FileTheme {
	ginkgo.GinkgoHelper()
	theme, err := widget.LoadFileTheme(f.base, f.light, f.dark, elements...)
	Expect(err).NotTo(HaveOccurred())
	return theme
}

func fileThemeButtonLayout() *ui.LayoutContext {
	return &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: float32(len([]rune(text))) * 10, Height: 20}, nil
	}}
}

func fileThemeButtonPaint(element ui.Element) []ui.PaintCommand {
	ginkgo.GinkgoHelper()
	paint := ui.NewPaintContext(ui.Point{})
	element.Paint(paint)
	return paint.Commands()
}

func fileThemeButtonTextCommand(commands []ui.PaintCommand) ui.PaintCommand {
	ginkgo.GinkgoHelper()
	for _, command := range commands {
		if command.Type == ui.PaintText {
			return command
		}
	}
	ginkgo.Fail("expected a painted button label", 1)
	return ui.PaintCommand{}
}

var _ = ginkgo.Describe("File themes on Button CSS", func() {
	ginkgo.It("prefers a border box after reserving margin and typed shadow space", func() {
		defaults := widget.DefaultStyle()
		defaults.Shadow = &ui.Shadow{Blur: 2, Spread: 1}
		button := widget.NewButton("dimensions", "Save", defaults, nil)
		files := newFileThemeButtonFiles(`button {
			width: 100px; height: 50px; margin: 3px 6px 5px 4px;
			border-width: 4px; border-color: #abc;
		}`, "", "")
		files.load(button)
		context := fileThemeButtonLayout()

		size, err := button.Layout(context, ui.Constraints{Max: ui.Size{Width: 300, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 116, Height: 64}))
		Expect(fileThemeButtonPaint(button)).To(ContainElements(
			And(HaveField("Type", ui.PaintShadow), HaveField("Rect", ui.Rect{X: 7, Y: 6, Width: 100, Height: 50})),
			And(
				HaveField("Type", ui.PaintRect),
				HaveField("Rect", ui.Rect{X: 7, Y: 6, Width: 100, Height: 50}),
				HaveField("Color", ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}),
			),
			And(
				HaveField("Type", ui.PaintRect),
				HaveField("Rect", ui.Rect{X: 11, Y: 10, Width: 92, Height: 42}),
				HaveField("Color", defaults.BackgroundColor),
			),
		))

		size, err = button.Layout(context, ui.Constraints{Max: ui.Size{Width: 110, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 110, Height: 64}))
		Expect(fileThemeButtonPaint(button)).To(ContainElement(And(
			HaveField("Type", ui.PaintRect),
			HaveField("Rect", ui.Rect{X: 7, Y: 6, Width: 94, Height: 50}),
		)))
	})

	ginkgo.It("uses host padding for natural size and label padding only for the label", func() {
		defaults := widget.DefaultStyle()
		button := widget.NewButton("natural", "Save", defaults, nil)
		files := newFileThemeButtonFiles(`
			button { padding: 2px 4px 6px 8px; }
			button::part(label) { padding: 1px 3px; }
		`, "", "")
		theme := files.load(button)

		size, err := button.Layout(fileThemeButtonLayout(), ui.Constraints{Max: ui.Size{Width: 300, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 52, Height: 28}))
		Expect(fileThemeButtonTextCommand(fileThemeButtonPaint(button)).Rect).To(Equal(ui.Rect{
			X: 6, Y: 4, Width: 40, Height: 20,
		}))

		projected, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(projected.Padding).To(Equal(defaults.Padding), "asymmetric effective padding retains the constructor value")
	})

	ginkgo.It("falls back to host padding for omitted label sides and projects uniform padding", func() {
		defaults := widget.DefaultStyle()
		button := widget.NewButton("label-edges", "Save", defaults, nil)
		files := newFileThemeButtonFiles(`
			button { width: 121px; height: 81px; padding: 2px 4px 6px 8px; }
			button::part(label) { padding-top: 1px; padding-left: 7px; }
		`, "", "")
		theme := files.load(button)

		size, err := button.Layout(fileThemeButtonLayout(), ui.Constraints{Max: ui.Size{Width: 300, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 121, Height: 81}))
		Expect(fileThemeButtonTextCommand(fileThemeButtonPaint(button)).Rect).To(Equal(ui.Rect{
			X: 42, Y: 28, Width: 40, Height: 20,
		}))

		files.write(`button { padding: 3px; }`, "", "")
		Expect(theme.Reload()).To(Succeed())
		projected, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(projected.Padding).To(Equal(float32(3)))
	})

	ginkgo.It("paints the border inside the preferred box separately from label padding", func() {
		button := widget.NewButton("border", "Save", widget.DefaultStyle(), nil)
		files := newFileThemeButtonFiles(`
			button {
				width: 100px; height: 60px; padding: 10px;
				background-color: #123; border-width: 4px; border-color: #abc;
			}
			button::part(label) { padding: 2px 3px 4px 5px; }
		`, "", "")
		files.load(button)

		size, err := button.Layout(fileThemeButtonLayout(), ui.Constraints{Max: ui.Size{Width: 300, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 100, Height: 60}))
		commands := fileThemeButtonPaint(button)
		Expect(commands).To(ContainElements(
			And(
				HaveField("Type", ui.PaintRect),
				HaveField("Rect", ui.Rect{Width: 100, Height: 60}),
				HaveField("Color", ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}),
			),
			And(
				HaveField("Type", ui.PaintRect),
				HaveField("Rect", ui.Rect{X: 4, Y: 4, Width: 92, Height: 52}),
				HaveField("Color", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}),
			),
		))
	})

	ginkgo.It("reloads dimensions, fitting, borders and states without publishing a failed revision", func() {
		button := widget.NewButton("reload", "Primary", widget.DefaultStyle(), nil)
		files := newFileThemeButtonFiles(`
			button#reload {
				width: 60px; height: 40px; padding: 2px;
				border-width: 1px; border-color: var(--border); background-color: var(--fill);
			}
			button#reload:focus { width: 70px; height: 44px; padding: 3px; }
			button#reload::part(label) { padding: 1px; }
		`, `:root { --border: #123; --fill: #234; }`, `:root { --border: #456; --fill: #567; }`)
		theme := files.load(button)
		context := fileThemeButtonLayout()
		constraints := ui.Constraints{Max: ui.Size{Width: 300, Height: 300}}
		layout := func() ui.Size {
			ginkgo.GinkgoHelper()
			size, err := button.Layout(context, constraints)
			Expect(err).NotTo(HaveOccurred())
			return size
		}
		text := func() string {
			ginkgo.GinkgoHelper()
			return fileThemeButtonTextCommand(fileThemeButtonPaint(button)).Text
		}
		hasFill := func(color ui.Color) {
			ginkgo.GinkgoHelper()
			Expect(fileThemeButtonPaint(button)).To(ContainElement(And(
				HaveField("Type", ui.PaintRect), HaveField("Color", color),
			)))
		}

		Expect(layout()).To(Equal(ui.Size{Width: 60, Height: 40}))
		Expect(text()).To(Equal("Prim…"))
		hasFill(ui.Color{R: 0x22, G: 0x33, B: 0x44, A: 255})

		button.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(layout()).To(Equal(ui.Size{Width: 70, Height: 44}))
		Expect(text()).To(Equal("Prima…"))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(layout()).To(Equal(ui.Size{Width: 70, Height: 44}))
		Expect(text()).To(Equal("Prima…"))
		hasFill(ui.Color{R: 0x55, G: 0x66, B: 0x77, A: 255})

		files.write(`
			button#reload {
				width: 40px; height: 50px; padding: 4px;
				border-width: 2px; border-color: var(--border); background-color: var(--fill);
			}
			button#reload::part(label) { padding: 2px; }
		`, `:root { --border: #789; --fill: #abc; }`, `:root { --border: #def; --fill: #123; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(layout()).To(Equal(ui.Size{Width: 40, Height: 50}))
		Expect(text()).To(Equal("Pr…"))
		hasFill(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255})
		Expect(fileThemeButtonPaint(button)).To(ContainElement(And(
			HaveField("Type", ui.PaintRect),
			HaveField("Rect", ui.Rect{X: 2, Y: 2, Width: 36, Height: 46}),
			HaveField("Color", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}),
		)), "the revised 2px border insets the dark inner fill")

		files.write(`button#reload:focus { font-size: 0px; }`, `:root { --border: #789; --fill: #abc; }`,
			`:root { --border: #def; --fill: #123; } button#reload { width: 44px; }`)
		Expect(theme.Reload()).To(MatchError(And(
			ContainSubstring("light"), ContainSubstring("font size must be positive"),
		)))
		Expect(layout()).To(Equal(ui.Size{Width: 40, Height: 50}))
		Expect(text()).To(Equal("Pr…"))
		hasFill(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255})

		Expect(theme.SetDark(false)).To(Succeed())
		Expect(layout()).To(Equal(ui.Size{Width: 40, Height: 50}))
		Expect(text()).To(Equal("Pr…"))
		hasFill(ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255})

		files.write("", "", "")
		Expect(theme.Reload()).To(Succeed())
		plain := widget.NewButton("reload", "Primary", widget.DefaultStyle(), nil)
		plain.SetStateMetadata(ui.StateMetadata{Focus: true})
		want, err := plain.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(layout()).To(Equal(want))
		Expect(fileThemeButtonPaint(button)).To(Equal(fileThemeButtonPaint(plain)))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(layout()).To(Equal(want))
		Expect(fileThemeButtonPaint(button)).To(Equal(fileThemeButtonPaint(plain)))
	})

	ginkgo.It("keeps LayoutResolved isolated from the attached theme", func() {
		button := widget.NewButton("resolved", "Save", widget.DefaultStyle(), nil)
		files := newFileThemeButtonFiles(`button { width: 90px; height: 50px; padding: 3px; color: #123; }`, "", "")
		theme := files.load(button)
		projected, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		context := fileThemeButtonLayout()
		constraints := ui.Constraints{Max: ui.Size{Width: 300, Height: 300}}
		explicit := widget.DefaultStyle()
		explicit.FontSize = 24
		explicit.TextColor = ui.Color{R: 99, A: 255}

		got, err := button.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(ui.Size{Width: 90, Height: 50}))
		Expect(fileThemeButtonTextCommand(fileThemeButtonPaint(button)).Color).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))

		got, err = button.LayoutResolved(context, constraints, explicit)
		Expect(err).NotTo(HaveOccurred())
		plain := widget.NewButton("resolved", "Save", explicit, nil)
		want, err := plain.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(want))
		Expect(fileThemeButtonPaint(button)).To(Equal(fileThemeButtonPaint(plain)))

		got, err = button.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(ui.Size{Width: 90, Height: 50}))
		label := fileThemeButtonTextCommand(fileThemeButtonPaint(button))
		Expect(label.FontSize).To(Equal(widget.DefaultStyle().FontSize))
		Expect(label.Color).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))
		after, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(after).To(Equal(projected))
	})

	ginkgo.It("reuses the full measurement for fitting and returns measurement errors", func() {
		button := widget.NewButton("measurement", "Primary", widget.DefaultStyle(), nil)
		files := newFileThemeButtonFiles(`
			button { width: 35.75px; height: 30px; padding: 0; border-width: 0; }
			button::part(label) { padding: 0; }
		`, "", "")
		files.load(button)
		var measured []string
		context := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			measured = append(measured, text)
			return ui.Size{Width: float32(len([]rune(text))) * 10, Height: 20}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 300, Height: 300}}
		size, err := button.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 35.75, Height: 30}))
		fullCalls := 0
		for _, text := range measured {
			if text == "Primary" {
				fullCalls++
			}
		}
		Expect(fullCalls).To(Equal(1))
		Expect(measured).To(HaveLen(4))
		Expect(fileThemeButtonTextCommand(fileThemeButtonPaint(button)).Text).To(Equal("Pr…"))

		measureErr := errors.New("button measurement failed")
		broken := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{}, measureErr
		}}
		_, err = button.Layout(broken, constraints)
		Expect(err).To(HaveOccurred())
		Expect(errors.Is(err, measureErr)).To(BeTrue())
	})
})
