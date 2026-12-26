package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism tab cells", func() {
	It("keeps extreme underline CSS inside the cell and within the renderer radius limit", func() {
		dir := GinkgoT().TempDir()
		base := filepath.Join(dir, "base.css")
		const theme = `
			.tab { width: 220px; }
			.tab::part(fill) { height: 200px; border-radius: 200px; background-color: #456; }
		`
		Expect(os.WriteFile(base, []byte(theme), 0o600)).To(Succeed())
		for _, name := range []string{"light.css", "dark.css"} {
			Expect(os.WriteFile(filepath.Join(dir, name), nil, 0o600)).To(Succeed())
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		g.tabs.Select(basics)
		underlines := func(width, height float32) []ui.PaintCommand {
			view := galleryButtonView(g, nil, chromeMetrics)
			g.hits = nil
			view.tabs(rect(0, 0, width, height))
			Expect(view.err).NotTo(HaveOccurred())
			var result []ui.PaintCommand
			for _, c := range view.ctx.Commands() {
				if c.Color == (ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}) {
					result = append(result, c)
				}
			}
			return result
		}
		Expect(underlines(900, 150)).To(ConsistOf(And(
			HaveField("Rect", rect(8, 2, 218, 148)), HaveField("RoundedRect.Radius", float32(64)),
		)))
		Expect(underlines(900, 37)).To(ConsistOf(And(
			HaveField("Rect", rect(8, 2, 218, 35)), HaveField("RoundedRect.Radius", float32(17.5)),
		)))
		Expect(underlines(26, 37)).To(ConsistOf(And(
			HaveField("Rect", rect(8, 2, .5, 35)), HaveField("RoundedRect.Radius", float32(.25)),
		)))
		Expect(underlines(24, 37)).To(BeEmpty(), "zero cell width")
		Expect(underlines(900, 2)).To(BeEmpty(), "zero cell height")

		published := g.theme.current()
		for _, property := range []string{"margin", "margin-left", "margin-right"} {
			Expect(os.WriteFile(base, []byte(theme+`.tab::part(fill) { `+property+`: -1px; }`), 0o600)).To(Succeed())
			Expect(g.theme.refresh()).To(MatchError(ContainSubstring("invalid value")))
			Expect(g.theme.current()).To(Equal(published))
		}
		Expect(os.WriteFile(base, []byte(theme+`.tab::part(fill) { height: 0; }`), 0o600)).To(Succeed())
		Expect(g.theme.refresh()).To(Succeed())
		Expect(underlines(900, 37)).To(BeEmpty(), "zero underline height")
		Expect(os.WriteFile(base, []byte(theme+`.tab::part(fill) { margin: 0 110px; }`), 0o600)).To(Succeed())
		Expect(g.theme.refresh()).To(Succeed())
		Expect(underlines(900, 37)).To(BeEmpty(), "horizontal insets consume the full cell")
	})

	It("reloads caption and underline slots independently for each cell without moving the hits", func() {
		dir := GinkgoT().TempDir()
		for _, name := range []string{"base.css", "light.css", "dark.css"} {
			data, err := os.ReadFile(filepath.Join(testThemeDir, name))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(dir, name), data, 0o600)).To(Succeed())
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		g.tabs.Select(basics)
		g.hover = "tab-inputs"
		paint := func(width float32) []ui.PaintCommand {
			g.hits = nil
			view := galleryButtonView(g, nil, chromeMetrics)
			view.tabs(rect(0, 0, width, 37))
			Expect(view.err).NotTo(HaveOccurred())
			return view.ctx.Commands()
		}
		Expect(paint(66)).To(ContainElement(And(
			HaveField("Rect", rect(13, 34, .5, 3)), HaveField("RoundedRect.Radius", float32(.25)),
		)))
		before := paint(500)
		beforeHits := g.hits
		generation := g.theme.current().Generation()
		light := filepath.Join(dir, "light.css")
		data, err := os.ReadFile(light)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(light, append(data, []byte(`
			.tab:hover { padding: 2px 6px 4px 8px; justify-content: end; color: #123; }
			.tab:selected::part(fill) { height: 4px; margin: 0 7px 0 9px; border-radius: 2px; background-color: #456; }
		`)...), 0o600)).To(Succeed())
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "F5"})).To(BeTrue())
		Expect(g.problem).To(BeFalse())
		Expect(g.theme.current().Generation()).To(Equal(generation + 1))
		after := paint(500)
		Expect(after).NotTo(Equal(before))
		Expect(after).To(ContainElements(
			And(HaveField("Text", "Inputs"), HaveField("Color", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}),
				HaveField("Clip", Equal(new(rect(118, 4, 86, 29))))),
			And(HaveField("Text", "Basics"), HaveField("Clip", Equal(new(rect(11, 2, 94, 35))))),
			And(HaveField("Rect", rect(17, 33, 84, 4)), HaveField("RoundedRect.Radius", float32(2)),
				HaveField("Color", ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255})),
		))
		Expect(g.hits).To(HaveLen(4))
		for i, h := range g.hits {
			Expect(h.id).To(Equal(beforeHits[i].id))
			Expect(h.rect).To(Equal(beforeHits[i].rect))
		}
		Expect(g.theme.SwitchTheme(css.ThemeDark)).To(Succeed())
		Expect(paint(500)).NotTo(ContainElement(HaveField("Color", ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255})))
		Expect(g.theme.SwitchTheme(css.ThemeLight)).To(Succeed())
		Expect(paint(500)).To(Equal(after))
	})

	It("retains tab traversal, pressed ownership and selection side effects", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		g.tabs.Select(basics)
		view := galleryButtonView(g, nil, chromeMetrics)
		view.tabs(rect(0, 0, 500, 37))
		pointer := func(typ ui.EventType, index int) {
			h := g.hits[index]
			g.event(ui.Event{Type: typ, Pointer: ui.Point{X: h.rect.X + 4, Y: h.rect.Y + 4}})
		}
		g.scroll = 33
		pointer(ui.EventPointerDown, 1)
		Expect(g.focus).To(Equal(ui.ID("tab-inputs")))
		Expect(g.keyboard).To(BeFalse())
		Expect(g.press).To(Equal(ui.ID("tab-inputs")))
		pointer(ui.EventPointerMove, 2)
		Expect(g.press).To(Equal(ui.ID("tab-inputs")))
		pointer(ui.EventPointerUp, 2)
		Expect(g.press).To(BeEmpty())
		Expect(g.tabs.Selected()).To(Equal(basics))
		Expect(g.scroll).To(Equal(float32(33)))
		pointer(ui.EventPointerDown, 1)
		Expect(g.event(ui.Event{Type: ui.EventPointerCancel})).To(BeTrue())
		pointer(ui.EventPointerUp, 1)
		Expect(g.tabs.Selected()).To(Equal(basics))
		pointer(ui.EventPointerDown, 1)
		pointer(ui.EventPointerUp, 1)
		Expect(g.tabs.Selected()).To(Equal(inputs))
		Expect(g.scroll).To(BeZero())
		Expect(g.hover).To(BeEmpty())
		g.scroll = 19
		pointer(ui.EventPointerDown, 1)
		pointer(ui.EventPointerUp, 1)
		Expect(g.scroll).To(Equal(float32(19)))
		Expect(g.hover).To(Equal(ui.ID("tab-inputs")))
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Tab"})).To(BeTrue())
		Expect(g.focus).To(Equal(ui.ID("tab-files")))
		Expect(g.keyboard).To(BeTrue())
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(BeTrue())
		Expect(g.tabs.Selected()).To(Equal(files))
		Expect(g.scroll).To(BeZero())
		Expect(g.hover).To(BeEmpty())
	})

	It("reuses tab measurements during a scroll-clamped frame and propagates probe failures", func() {
		g, err := newGallery(testThemeDir, css.ThemeDark)
		Expect(err).NotTo(HaveOccurred())
		const label, probe = "Basics", "Bas…"
		measured := make(map[string]int)
		failure := errors.New("tab probe failed")
		fail := true
		measure := func(text, font string, size float32) (ui.Size, error) {
			measured[text]++
			if fail && text == probe {
				return ui.Size{}, failure
			}
			return chromeMetrics(text, font, size)
		}
		size := ui.Size{Width: 165, Height: 720}
		commands, err := g.frame(size, measure, nil)
		Expect(err).To(MatchError(failure))
		Expect(commands).To(BeNil())
		Expect(g.hits).To(BeEmpty())
		Expect(measured[probe]).To(Equal(1))

		clear(measured)
		fail = false
		g.scroll = 10000
		commands, err = g.frame(size, measure, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(g.scroll).To(Equal(g.maxScroll))
		Expect(commands).To(ContainElement(HaveField("Text", "Ba…")))
		Expect(measured[label]).To(Equal(1))
		Expect(measured[probe]).To(Equal(1))
	})
})
