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
			And(HaveField("Text", "Name"), HaveField("Rect.X", float32(123)), HaveField("Rect.Y", float32(8))),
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
})
