package main

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism file table captions", func() {
	It("reloads caption insets and alignment without moving glyphs, surfaces or hits", func() {
		dir := GinkgoT().TempDir()
		for _, name := range []string{"base.css", "light.css", "dark.css"} {
			data, err := os.ReadFile(filepath.Join(testThemeDir, name))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(dir, name), data, 0o600)).To(Succeed())
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		g.sortBy, g.descending, g.selected = 1, true, 2
		g.hover = "column-1"

		paint := func() []ui.PaintCommand {
			g.hits = nil
			v := galleryButtonView(g, nil, chromeMetrics)
			v.fileTable(rect(2.375, .75, 520, 0))
			Expect(v.err).NotTo(HaveOccurred())
			return v.ctx.Commands()
		}
		nonCaption := func(c ui.PaintCommand) bool { return c.Type == ui.PaintText && c.FontPath != icons.FontIdentifier }
		before := paint()
		hits := g.hits
		light := filepath.Join(dir, "light.css")
		original, err := os.ReadFile(light)
		Expect(err).NotTo(HaveOccurred())
		updated := append(original, []byte(`
			.column:hover { padding: 2px 6px 4px 10px; justify-content: end; }
			.row:checked { padding: 1px 5px 3px 11px; justify-content: center; }
		`)...)
		Expect(os.WriteFile(light, updated, 0o600)).To(Succeed())
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "F5"})).To(BeTrue())
		Expect(g.problem).To(BeFalse())
		after := paint()
		Expect(after).NotTo(Equal(before))
		Expect(slices.DeleteFunc(slices.Clone(after), nonCaption)).To(Equal(slices.DeleteFunc(slices.Clone(before), nonCaption)))
		Expect(after).To(ContainElements(
			And(HaveField("Text", "Name"), HaveField("Rect.X", float32(121)), HaveField("Rect.Y", float32(8))),
			And(HaveField("Text", "Fjord"), HaveField("Rect.X", float32(90)), HaveField("Rect.Y", float32(66))),
		))
		Expect(g.hits).To(HaveLen(len(hits)))
		for i, hit := range g.hits {
			Expect(hit.id).To(Equal(hits[i].id))
			Expect(hit.rect).To(Equal(hits[i].rect))
		}
		published := g.theme.current()
		Expect(os.WriteFile(light, append(updated, []byte(`.column { padding: -1px; }`)...), 0o600)).To(Succeed())
		Expect(g.theme.refresh()).NotTo(Succeed())
		Expect(g.theme.current()).To(Equal(published))
		Expect(paint()).To(Equal(after))
	})

	DescribeTable("keeps reduced caption padding outside the fixed sort and status glyph boxes",
		func(padding string) {
			dir := GinkgoT().TempDir()
			for _, name := range []string{"base.css", "light.css", "dark.css"} {
				data, err := os.ReadFile(filepath.Join(testThemeDir, name))
				Expect(err).NotTo(HaveOccurred())
				if name == "light.css" {
					data = append(data, []byte("\n.column { justify-content: end; padding: "+padding+"; }\n.row { padding: "+padding+"; }")...)
				}
				Expect(os.WriteFile(filepath.Join(dir, name), data, 0o600)).To(Succeed())
			}
			g, err := newGallery(dir, css.ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			g.sortBy, g.descending = 3, true

			paint := func(width float32, measure ui.TextMeasurer) []ui.PaintCommand {
				g.hits = nil
				v := galleryButtonView(g, nil, measure)
				v.fileTable(rect(2.375, .75, width, 0))
				Expect(v.err).NotTo(HaveOccurred())
				return v.ctx.Commands()
			}
			run := func(commands []ui.PaintCommand, text, font string) ui.PaintCommand {
				i := slices.IndexFunc(commands, func(c ui.PaintCommand) bool { return c.Text == text && c.FontPath == font })
				Expect(i).To(BeNumerically(">=", 0), "missing %q", text)
				Expect(commands[i].Clip).NotTo(BeNil())
				return commands[i]
			}

			wide := paint(515.125, chromeMetrics)
			sortGlyph := run(wide, string(icons.IconChevronDown), icons.FontIdentifier)
			heading := run(wide, "Status", "")
			Expect(heading.Clip.X + heading.Clip.Width).To(BeNumerically("<=", sortGlyph.Clip.X))
			Expect(heading.Clip.X + heading.Clip.Width).To(BeNumerically("~", sortGlyph.Clip.X, .0001))
			for _, file := range samples {
				glyph := run(wide, string(file.symbol), icons.FontIdentifier)
				caption := run(wide, file.status, "")
				Expect(caption.Clip.X).To(Equal(glyph.Clip.X + glyph.Clip.Width))
			}

			// A status column narrower than either clearance can still paint its
			// fixed glyphs, but not even an ellipsis beside them.
			narrow := paint(51, func(text, font string, size float32) (ui.Size, error) {
				m, err := chromeMetrics(text, font, size)
				if font == "" {
					m.Width *= .25
				}
				return m, err
			})
			run(narrow, string(icons.IconChevronDown), icons.FontIdentifier)
			for _, file := range samples {
				run(narrow, string(file.symbol), icons.FontIdentifier)
			}
			var captions []string
			for _, c := range narrow {
				if c.Type == ui.PaintText && c.FontPath == "" {
					captions = append(captions, c.Text)
				}
			}
			Expect(captions).To(ConsistOf("Name", "Aster", "Cirrus", "Fjord", "Meridian"))
		},
		Entry("with zero padding", "0"),
		Entry("with fractional padding", "0 .625px"),
	)
})
