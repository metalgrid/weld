package main

import (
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
				wide := [3]ui.Rect{rect(295.375, 70.75, 32, 34), rect(327.375, 70.75, 53, 34), rect(380.375, 70.75, 32, 34)}
				narrow := [3]ui.Rect{rect(71.55867, 70.75, 12, 34), rect(83.55867, 70.75, 18.857143, 34), rect(102.41582, 70.75, 12, 34)}
				for _, c := range []struct {
					width, sliderWidth float32
					clip               *ui.Rect
					cells              [3]ui.Rect // Minus, caption, plus.
					glyphs             int
				}{
					{400, 270, nil, wide, 2},
					{400, 270, new(rect(306.125, 79.25, 99, 25)), wide, 2},
					{102.04082, 46.183674, nil, narrow, 0},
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
						Expect(h.rect).To(Equal(c.cells[2*i]), "%s at row width %v", id, c.width)
					}

					// Compose the neighboring controls separately so the full command
					// comparison also catches paint that escapes either button cell.
					ref := galleryButtonView(g, c.clip, measure)
					ref.slider(rect(12.375, 70.75, c.sliderWidth, 34))
					ref.referenceButton(c.cells[0], "level-down", "button", "", icons.IconMinus, 0, nil)
					ref.referenceText(c.cells[1], "68%", "title", 0, center)
					ref.referenceButton(c.cells[2], "level-up", "button", "", icons.IconPlus, 0, nil)
					ref.progress(rect(12.375, 113.75, c.width-48, 14), .68)
					ref.referenceText(rect(12.375+c.width-40, 109.75, 40, 22), "68%", "muted", 0, right)
					Expect(ref.err).NotTo(HaveOccurred())
					want := ref.ctx.Commands()
					glyphs := 0
					for _, cmd := range want {
						if cmd.Type == ui.PaintText && cmd.FontPath == icons.FontIdentifier {
							glyphs++
						}
					}
					Expect(glyphs).To(Equal(c.glyphs))
					Expect(view.ctx.Commands()).To(Equal(want), "row width %v, clip %v", c.width, c.clip)
				}
			})
		})
	}
})
