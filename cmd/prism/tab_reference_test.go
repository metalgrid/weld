package main

import (
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism tab strip paint", func() {
	for _, palette := range []struct {
		mode css.Theme
		name string
	}{{css.ThemeLight, "light"}, {css.ThemeDark, "dark"}} {
		It("matches the frozen "+palette.name+" strip for all reachable cell states", func() {
			g, err := newGallery(testThemeDir, palette.mode)
			Expect(err).NotTo(HaveOccurred())
			for _, width := range []float32{16, 24.5, 58.25, 143.875, 620} {
				// The shortest strip still fits the shipped 3px underline.
				// Empty cells are covered separately: they no longer paint it.
				for _, height := range []float32{5, 36.5} {
					for _, clip := range []*ui.Rect{nil, new(rect(15.125, 6.25, width*.6, 20.25))} {
						for s := visualState(0); s <= hovered|focused|pressed|checked; s++ {
							if s&pressed != 0 && s&hovered == 0 {
								continue
							}
							g.tabs.Select(inputs)
							g.hover, g.focus, g.press, g.keyboard = "tab-inputs", "tab-inputs", "tab-inputs", true
							if s&checked != 0 {
								g.tabs.Select(basics)
							}
							if s&hovered != 0 {
								g.hover = "tab-basics"
							}
							if s&focused != 0 {
								g.focus = "tab-basics"
							}
							if s&pressed != 0 {
								g.press = "tab-basics"
							}
							strip := rect(2.375, .75, width, height)
							g.hits = nil
							view := galleryButtonView(g, clip, chromeMetrics)
							view.tabs(strip)
							actual := g.hits
							g.hits = nil
							ref := galleryButtonView(g, clip, chromeMetrics)
							ref.frozenTabs(strip)
							Expect(view.err).NotTo(HaveOccurred())
							Expect(ref.err).NotTo(HaveOccurred())
							Expect(view.ctx.Commands()).To(Equal(ref.ctx.Commands()), "width %g, height %g, clip %v, state %#x", width, height, clip, s)
							Expect(actual).To(HaveLen(len(g.hits)))
							for i, h := range actual {
								Expect(h.id).To(Equal(g.hits[i].id))
								Expect(h.rect).To(Equal(g.hits[i].rect))
								Expect(h.content).To(BeFalse())
								Expect(h.activate).NotTo(BeNil())
							}
						}
					}
				}
			}
		})
	}
})

// frozenTabs pins ce21a5a's strip geometry and individual paint commands,
// including the caption and underline insets that were not CSS properties.
func (v *galleryView) frozenTabs(r ui.Rect) {
	tabs := [...]struct {
		id   ui.ID
		text string
	}{{basics, "Basics"}, {inputs, "Inputs"}, {files, "Data"}, {states, "States"}}
	w := min(v.style("tab", 0).Pixels("width", 106), max(0, (r.Width-16)/float32(len(tabs))))
	v.separator(rect(r.X, r.Y+r.Height-1, r.Width, 1))
	for i, tab := range tabs {
		b := rect(r.X+8+float32(i)*w, r.Y+2, w-2, r.Height-2)
		id := "tab-" + tab.id
		s := v.state(id, on(tab.id == v.g.tabs.Selected()))
		v.add(id, b, v.binding("tab", s), func() { v.g.selectTab(tab.id) })
		v.surface(b, "tab", s)
		v.referenceText(inset(b, 3, 0), tab.text, "tab", s, center)
		if s&checked != 0 {
			c := v.binding("tab", s).Slots(presentation.Fill).RGBA("background-color")
			v.flat(rect(b.X+5, b.Y+b.Height-3, b.Width-10, 3), c, 1.5)
		}
	}
}
