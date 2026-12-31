package widget_test

import (
	"strings"
	"testing/fstest"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File theme faces", func() {
	ginkgo.It("uses the registered host face in both label and paragraph measurement and paint", func() {
		style := widget.DefaultStyle()
		label := widget.NewLabel("text", "Title", style)
		paragraph := widget.NewParagraph("copy", "Some words", style)
		files := fstest.MapFS{"base": {Data: []byte(`label, paragraph {font-family: "go-mono";}`)}, "light": {}, "dark": {}}
		theme, err := widget.LoadThemeFS(files, "base", "light", "dark", label, paragraph)
		Expect(err).NotTo(HaveOccurred())
		var calls int
		layout := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
			calls++
			Expect(font).To(Equal("go-mono"))
			return ui.Size{Width: float32(len(text)) * 5, Height: 16}, nil
		}}
		for _, element := range []ui.Element{label, paragraph} {
			host, err := theme.HostStyle(element)
			Expect(err).NotTo(HaveOccurred())
			Expect(host.FontPath).To(Equal("go-mono"))
			calls = 0
			_, err = element.Layout(layout, ui.Constraints{Max: ui.Size{Width: 240, Height: 100}})
			Expect(err).NotTo(HaveOccurred())
			Expect(calls).To(BeNumerically(">", 0))
			paint := ui.NewPaintContext(ui.Point{})
			element.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("FontPath", "go-mono"))))
		}
	})
	ginkgo.It("validates custom parts on dense fallback before publishing a reload", func() {
		// Exceed the sparse selector budget with empty rules.
		overflow := strings.Repeat(strings.Repeat("x,", 63)+"x{}\n", 257)
		files := fstest.MapFS{"base": {Data: []byte(overflow + `clock::part(hand){font-family:"go-mono"}`)}, "light": {}, "dark": {}}
		opts := widget.ThemeOptions{Subjects: []widget.StyleSubject{{Key: "dial", Type: "clock", Parts: []string{"hand"}, States: widget.StyleHover}}}
		theme, err := opts.LoadThemeFS(files, "base", "light", "dark")
		Expect(err).NotTo(HaveOccurred())
		files["dark"].Data = []byte(`clock:hover::part(hand){background-image:skin("unknown")}`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("unknown background skin")))
		Expect(theme.SetDark(true)).To(Succeed())
		hand, ok := theme.Styles().Part("dial", "hand", widget.StyleHover)
		Expect(ok).To(BeTrue())
		name, ok := hand.FontFamily()
		Expect(ok).To(BeTrue())
		Expect(name).To(Equal("go-mono"))
	})

	ginkgo.It("validates part states even if every host state shares one representative", func() {
		button := widget.NewButton("go", "Go", widget.DefaultStyle(), nil)
		for _, part := range []string{"icon", "label"} {
			files := fstest.MapFS{"base": {}, "light": {}, "dark": {Data: []byte("button:focus:hover::part(" + part + ") {font-family: \"go-mono\";}")}}
			_, err := widget.LoadThemeFS(files, "base", "light", "dark", button)
			Expect(err).To(MatchError(ContainSubstring("state")))
		}
	})
})
