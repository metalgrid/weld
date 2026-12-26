package main

import (
	"slices"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism retained icon button paint", func() {
	for _, palette := range []struct {
		mode    css.Theme
		caption string
	}{{css.ThemeLight, "Light"}, {css.ThemeDark, "Dark"}} {
		Context(palette.caption, func() {
			It("matches the frozen toolbar at the compact boundary in both clipped and unclipped paint", func() {
				g, err := newGallery(testThemeDir, palette.mode)
				Expect(err).NotTo(HaveOccurred())
				g.setFocus("theme", true)
				g.hover, g.press = "reset", "reset"
				for _, c := range []struct {
					width float32
					clip  *ui.Rect
					cells [3]ui.Rect
					text  [3]string
				}{
					{389, nil, [3]ui.Rect{rect(12, 23.75, 36, 35), rect(55, 23.75, 36, 35), rect(341, 23.75, 36, 35)}, [3]string{}},
					{390, nil, [3]ui.Rect{rect(12, 23.75, 90, 35), rect(109, 23.75, 90, 35), rect(278, 23.75, 100, 35)},
						[3]string{"Reload", "Reset", palette.caption}},
					{390, new(rect(27.5, 28.125, 320, 25.5)), [3]ui.Rect{rect(12, 23.75, 90, 35), rect(109, 23.75, 90, 35), rect(278, 23.75, 100, 35)},
						[3]string{"Reload", "Reset", palette.caption}},
				} {
					measure := iconButtonMeasure(13)
					view := galleryButtonView(g, c.clip, measure)
					toolbar := rect(0, 20.75, c.width, 41)
					g.hits = nil
					view.toolbar(toolbar)
					Expect(view.err).NotTo(HaveOccurred())
					Expect(g.hits).To(HaveLen(3))
					ref := galleryButtonView(g, c.clip, measure)
					ref.surface(toolbar, "toolbar", 0)
					for i, glyph := range [...]rune{reloadGlyph, resetGlyph, icons.IconCircleHalf} {
						h := g.hits[i]
						Expect(h.id).To(Equal([]ui.ID{"reload", "reset", "theme"}[i]))
						Expect(h.rect).To(Equal(c.cells[i]))
						ref.referenceButton(c.cells[i], h.id, "button", c.text[i], glyph, 0, nil)
					}
					ref.separator(rect(0, 60.75, c.width, 1))
					Expect(ref.err).NotTo(HaveOccurred())
					Expect(view.ctx.Commands()).To(Equal(ref.ctx.Commands()), "toolbar width %v, clip %v", c.width, c.clip)
				}
			})

			It("matches the frozen stepper at usable and too-narrow glyph widths", func() {
				g, err := newGallery(testThemeDir, palette.mode)
				Expect(err).NotTo(HaveOccurred())
				g.setFocus("level-down", true)
				g.hover = "level-up"
				for _, c := range []struct {
					width float32
					clip  *ui.Rect
					runs  int
				}{
					{400, nil, 1},
					{400, new(rect(306.125, 79.25, 99, 25)), 1},
					{102.04082, nil, 0}, // Gives a 12-unit stepper cell.
				} {
					row := rect(12.375, 70.75, c.width, 100)
					measure := iconButtonMeasure(13)
					view := galleryButtonView(g, c.clip, measure)
					view.content = true
					g.hits = nil
					view.valueControls(row)
					Expect(view.err).NotTo(HaveOccurred())
					for i, id := range [...]ui.ID{"level-down", "level-up"} {
						h, ok := g.find(id)
						Expect(ok && h.content).To(BeTrue())
						Expect(h.rect.Height).To(Equal(float32(34)))
						if c.width == 400 {
							Expect(h.rect).To(Equal(rect([]float32{295.375, 380.375}[i], 70.75, 32, 34)))
						}
						ref := galleryButtonView(g, c.clip, measure)
						ref.referenceButton(h.rect, id, "button", "", []rune{icons.IconMinus, icons.IconPlus}[i], 0, nil)
						Expect(ref.err).NotTo(HaveOccurred())
						want := ref.ctx.Commands()
						runs := 0
						for _, cmd := range want {
							if cmd.Type == ui.PaintText {
								runs++
							}
						}
						Expect(runs).To(Equal(c.runs))
						// Neighboring slider, label and progress commands have different cells.
						got := slices.DeleteFunc(slices.Clone(view.ctx.Commands()), func(cmd ui.PaintCommand) bool {
							r := cmd.Rect
							return r.X < h.rect.X || r.X+r.Width > h.rect.X+h.rect.Width || r.Y < h.rect.Y || r.Y+r.Height > h.rect.Y+h.rect.Height
						})
						Expect(got).To(Equal(want), "%s at row width %v, clip %v", id, c.width, c.clip)
					}
				}
			})
		})
	}
})
