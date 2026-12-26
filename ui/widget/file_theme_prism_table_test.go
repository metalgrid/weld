package widget_test

import (
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Prism file themes on DataTable", func() {
	ginkgo.It("shares the gallery table colors without changing layout or clipping across switches and reload", func() {
		table := widget.NewDataTable("sample", []string{"Name", "Status"}, [][]string{{"Alpha", "Ready"}}, widget.DefaultStyle())
		source := filepath.Join("..", "..", "themes", "prism")
		dir := ginkgo.GinkgoT().TempDir()
		for _, name := range []string{"base.css", "light.css", "dark.css"} {
			css, err := os.ReadFile(filepath.Join(source, name))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(dir, name), css, 0o600)).To(Succeed())
		}
		darkPath := filepath.Join(dir, "dark.css")
		theme, err := widget.LoadFileTheme(filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), darkPath, table)
		Expect(err).NotTo(HaveOccurred())

		layout := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 24, Height: 24}, nil
		}}
		paint := func(maxWidth, wantWidth float32) []ui.PaintCommand {
			ginkgo.GinkgoHelper()
			size, err := table.Layout(layout, ui.Constraints{Max: ui.Size{Width: maxWidth, Height: 200}})
			Expect(err).NotTo(HaveOccurred())
			Expect(size).To(Equal(ui.Size{Width: wantWidth, Height: 96}))
			context := ui.NewPaintContext(ui.Point{})
			table.Paint(context)
			return context.Commands()
		}

		light := prismTableColors{
			rootFill:   ui.Color{R: 0xed, G: 0xf5, B: 0xfd, A: 255},
			headerFill: ui.Color{R: 0xdc, G: 0xeb, B: 0xf9, A: 255},
			headerText: ui.Color{R: 0x58, G: 0x65, B: 0x85, A: 255},
			cellFill:   ui.Color{R: 0xf7, G: 0xf8, B: 0xfc, A: 255},
			cellText:   ui.Color{R: 0x29, G: 0x2d, B: 0x4b, A: 255},
		}
		dark := prismTableColors{
			rootFill:   ui.Color{R: 0x1b, G: 0x25, B: 0x38, A: 255},
			headerFill: ui.Color{R: 0x26, G: 0x34, B: 0x4c, A: 255},
			headerText: ui.Color{R: 0xa7, G: 0xaf, B: 0xc8, A: 255},
			cellFill:   ui.Color{R: 0x1b, G: 0x21, B: 0x34, A: 255},
			cellText:   ui.Color{R: 0xe9, G: 0xec, B: 0xf8, A: 255},
		}
		Expect(paint(200, 96)).To(Equal(light.frame(96)), "light palette")
		Expect(paint(44, 44)).To(Equal(light.frame(44)), "clipped light palette")
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(paint(200, 96)).To(Equal(dark.frame(96)), "dark palette")
		Expect(paint(44, 44)).To(Equal(dark.frame(44)), "clipped dark palette")

		css, err := os.ReadFile(darkPath)
		Expect(err).NotTo(HaveOccurred())
		css = append(css, "\ndata-table#sample::part(header) { color: #fedcba; }\n"...)
		Expect(os.WriteFile(darkPath, css, 0o600)).To(Succeed())
		Expect(theme.Reload()).To(Succeed())
		dark.headerText = ui.Color{R: 0xfe, G: 0xdc, B: 0xba, A: 255}
		Expect(paint(200, 96)).To(Equal(dark.frame(96)), "reload keeps dark active")
		Expect(paint(44, 44)).To(Equal(dark.frame(44)), "reload preserves narrow clipping")
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(paint(200, 96)).To(Equal(light.frame(96)), "light palette still works after reload")
	})
})

type prismTableColors struct {
	rootFill, headerFill, headerText, cellFill, cellText ui.Color
}

func (p prismTableColors) frame(width float32) []ui.PaintCommand {
	root := ui.Rect{Width: width, Height: 96}
	viewport := ui.Rect{X: 8, Y: 8, Width: width - 16, Height: 80}
	commands := []ui.PaintCommand{{Type: ui.PaintRect, Rect: root, Clip: &root, Color: p.rootFill}}
	for _, row := range []struct {
		y          float32
		fill, text ui.Color
		labels     []string
	}{
		{8, p.headerFill, p.headerText, []string{"Name", "Status"}},
		{48, p.cellFill, p.cellText, []string{"Alpha", "Ready"}},
	} {
		for i, label := range row.labels {
			x := float32(8 + i*40)
			if i == 1 && width == 44 {
				// The second column is outside the viewport, not reflowed.
				break
			}
			textRect := ui.Rect{X: x + 8, Y: row.y + 8, Width: 24, Height: 24}
			textClip := textRect
			if width == 44 {
				textClip.Width = 20
			}
			commands = append(commands,
				ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{X: x, Y: row.y, Width: 40, Height: 40}, Clip: &viewport, Color: row.fill},
				ui.PaintCommand{Type: ui.PaintText, Rect: textRect, Clip: &textClip, Color: row.text, Text: label, FontSize: 16},
			)
		}
	}
	return commands
}
