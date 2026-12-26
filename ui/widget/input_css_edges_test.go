package widget_test

import (
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.DescribeTable("Public CSS editor padding",
	func(boxConstraints ui.Constraints, hover bool, wantSize ui.Size, viewport ui.Rect, textX, caretX float32) {
		dir := ginkgo.GinkgoT().TempDir()
		base, palette := filepath.Join(dir, "base.css"), filepath.Join(dir, "palette.css")
		Expect(os.WriteFile(base, []byte(`
			input, password { padding: 0 10px; }
			input:hover, password:hover { padding-top: 3px; padding-right: 4px; }
		`), 0o600)).To(Succeed())
		Expect(os.WriteFile(palette, nil, 0o600)).To(Succeed())

		state := widget.NewTextState()
		state.SetText("abcdefghijklm")
		input := widget.NewInputBox("field", state, widget.DefaultStyle(), nil)
		password := widget.NewPasswordBox("secret", state, widget.DefaultStyle(), nil)
		_, err := widget.LoadFileTheme(base, palette, palette, input, password)
		Expect(err).NotTo(HaveOccurred())
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
		}}
		for _, box := range []interface {
			ui.Element
			SetStateMetadata(ui.StateMetadata)
		}{input, password} {
			ginkgo.By(string(box.ID()))
			box.SetStateMetadata(ui.StateMetadata{Focus: true, Hover: hover})
			Expect(box.Layout(layout, boxConstraints)).To(Equal(wantSize))
			paint := ui.NewPaintContext(ui.Point{})
			box.Paint(paint)
			Expect(paint.Commands()).To(ContainElements(
				And(HaveField("Type", ui.PaintText), HaveField("Clip", new(viewport)),
					HaveField("Rect", ui.Rect{X: textX, Y: viewport.Y, Width: 104, Height: 14})),
				And(HaveField("Type", ui.PaintRect), HaveField("Clip", new(viewport)),
					HaveField("Rect", ui.Rect{X: caretX, Y: viewport.Y, Width: 1, Height: 14})),
			))
			area, ok := paint.TextInputArea(box.ID())
			Expect(ok).To(BeTrue())
			Expect(area).To(Equal(ui.TextInputArea{Owner: box.ID(), Bounds: ui.Rect{Width: wantSize.Width, Height: wantSize.Height}, Cursor: caretX}))
		}
	},
	ginkgo.Entry("keeps both horizontal sides at intrinsic size",
		ui.Constraints{Max: ui.Size{Width: 240, Height: 100}}, false,
		ui.Size{Width: 124, Height: 14}, ui.Rect{X: 10, Width: 104, Height: 14}, float32(9), float32(113)),
	ginkgo.Entry("keeps literal zero vertical padding in a taller constrained box",
		ui.Constraints{Min: ui.Size{Width: 80, Height: 36}, Max: ui.Size{Width: 80, Height: 36}}, false,
		ui.Size{Width: 80, Height: 36}, ui.Rect{X: 10, Width: 60, Height: 36}, float32(-35), float32(69)),
	ginkgo.Entry("overlays only the longhand sides specified by hover",
		ui.Constraints{Max: ui.Size{Width: 240, Height: 100}}, true,
		ui.Size{Width: 120, Height: 17}, ui.Rect{X: 10, Y: 3, Width: 106, Height: 14}, float32(10), float32(114)),
)
