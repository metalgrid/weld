package main

import (
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism gallery icon buttons", func() {
	DescribeTable("routes captured edge clicks, Enter, and Space to a retained Button",
		func(id ui.ID, name string) {
			g, err := newGallery(testThemeDir, css.ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			g.selectTab(inputs)
			var button *widget.Button
			for i, width := range []float32{390, 389, 390} {
				Expect(g.frame(ui.Size{Width: width, Height: 684}, nil, nil)).Error().NotTo(HaveOccurred())
				h, ok := g.find(id)
				Expect(ok).To(BeTrue())
				Expect(h.activate).To(BeNil())
				Expect(h.target).To(BeAssignableToTypeOf((*widget.Button)(nil)))
				if button == nil {
					button = h.target.(*widget.Button)
				}
				Expect(h.target).To(BeIdenticalTo(button))
				Expect(button.Accessibility()).To(Equal(ui.Accessibility{Role: ui.RoleButton, Name: name, Focusable: true, Activatable: true}))

				// Use a point outside the caption and glyph clips, but inside the cell.
				p := ui.Point{X: h.rect.X + 1, Y: h.rect.Y + 1}
				Expect(g.hitAt(p).target).To(BeIdenticalTo(button))
				g.slider.SetValue(68)
				if id == "reset" {
					g.slider.SetValue(20)
				}
				before := g.theme.current()
				if i == 0 {
					value, message := g.slider.Value(), g.message
					Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p})).To(BeFalse())
					g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
					Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: ui.Point{}})).To(BeTrue())
					g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
					g.event(ui.Event{Type: ui.EventPointerCancel})
					Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p})).To(BeFalse())
					Expect(g.slider.Value()).To(Equal(value))
					Expect(g.message).To(Equal(message))
					Expect(g.theme.current()).To(Equal(before))
					g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
					Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p})).To(BeTrue())
					Expect(g.keyboard).To(BeFalse())
				} else {
					g.setFocus(id, true)
					Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: []ui.Key{"Enter", "Space"}[i-1]})).To(BeTrue())
					Expect(g.keyboard).To(BeTrue())
				}
				Expect(g.focus).To(Equal(id))
				switch id {
				case "reload":
					Expect(g.theme.current().Generation()).To(Equal(before.Generation() + 1))
					Expect(g.message).To(HavePrefix("Styles reloaded"))
				case "reset":
					Expect(g.slider.Value()).To(Equal(float32(68)))
					Expect(g.message).To(Equal("Samples reset"))
				case "theme":
					Expect(g.theme.current().ActiveTheme()).NotTo(Equal(before.ActiveTheme()))
					Expect(g.slider.Value()).To(Equal(float32(68)))
				case "level-down":
					Expect(g.slider.Value()).To(Equal(float32(63)))
				case "level-up":
					Expect(g.slider.Value()).To(Equal(float32(73)))
				}
			}
		},
		Entry("Reload", ui.ID("reload"), "Reload styles"),
		Entry("Reset", ui.ID("reset"), "Reset samples"),
		Entry("Light/Dark", ui.ID("theme"), "Switch color theme"),
		Entry("Minus", ui.ID("level-down"), "Decrease level by 5"),
		Entry("Plus", ui.ID("level-up"), "Increase level by 5"),
	)

	It("keeps compact hits at zero-width guards and preserves slider endpoints", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		v := galleryButtonView(g, nil, iconButtonMeasure(13))
		v.toolbar(rect(0, 0, 40, 41))
		Expect(v.err).NotTo(HaveOccurred())
		Expect(g.hits).To(HaveLen(1))
		Expect(g.hits[0].id).To(Equal(ui.ID("theme")))
		g.hits = nil
		v.valueControls(rect(0, 41, 0, 34))
		Expect(v.err).NotTo(HaveOccurred())
		Expect(g.hits).To(BeEmpty())

		g.selectTab(inputs)
		Expect(g.frame(ui.Size{Width: 390, Height: 684}, nil, nil)).Error().NotTo(HaveOccurred())
		for _, c := range []struct {
			id          ui.ID
			value, want float32
		}{{"level-down", 1, 0}, {"level-up", 99, 100}} {
			g.slider.SetValue(c.value)
			g.setFocus(c.id, true)
			Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(BeTrue())
			Expect(g.slider.Value()).To(Equal(c.want))
		}
	})

	It("applies and rolls back icon CSS on the live toolbar, with the same measured and painted size under a full font budget", func() {
		dir := GinkgoT().TempDir()
		sources := make(map[string]string)
		edit := func(file, rules string) {
			GinkgoHelper()
			Expect(os.WriteFile(filepath.Join(dir, file), []byte(sources[file]+"\n"+rules), 0o600)).To(Succeed())
		}
		for _, file := range []string{"base.css", "light.css", "dark.css"} {
			source, err := os.ReadFile(filepath.Join(testThemeDir, file))
			Expect(err).NotTo(HaveOccurred())
			sources[file] = string(source)
			edit(file, "")
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		g.setFocus("reload", true)
		ink := ui.Color{R: 0x11, G: 0xbb, B: 0x33, A: 255}
		paint := func(saturated bool, wantSize float32, wantIcon, wantCaption ui.Rect, edited bool) []ui.PaintCommand {
			GinkgoHelper()
			g.hits = nil
			var sizes []float32
			view := galleryButtonView(g, nil, func(text, font string, size float32) (ui.Size, error) {
				if text == string(reloadGlyph) && font == icons.FontIdentifier {
					sizes = append(sizes, size)
				}
				return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 19}, nil
			})
			view.ctx.EnableAccessibilityBounds()
			if saturated {
				view.fontSize(icons.FontIdentifier, 32)
				for size := float32(15); size <= 27; size++ {
					view.fontSize("", size)
				}
			}
			view.toolbar(rect(0, 0, 390, 41))
			Expect(view.err).NotTo(HaveOccurred())
			Expect(sizes).To(Equal([]float32{wantSize}))
			if saturated {
				Expect(view.fontCount).To(Equal(16))
			}
			h, ok := g.find("reload")
			Expect(ok).To(BeTrue())
			Expect(h.rect).To(Equal(rect(12, 3, 90, 35)))
			commands := view.ctx.Commands()
			icon := And(HaveField("Text", string(reloadGlyph)), HaveField("FontSize", wantSize), HaveField("Clip", new(wantIcon)))
			if edited {
				icon = And(icon, HaveField("Color", ink))
				bounds, visible := view.ctx.AccessibilityBounds("reload")
				Expect(visible).To(BeTrue())
				Expect(bounds).To(Equal(h.rect))
			}
			Expect(commands).To(ContainElement(icon))
			Expect(commands).To(ContainElement(And(HaveField("Text", "Reload"), HaveField("Clip", new(wantCaption)))))
			return commands
		}
		paint(false, 14, rect(19, 3, 21, 35), rect(45, 3, 52, 35), false)
		edit("light.css", `
			.button:focus::part(icon) { color: #1b3; width: 18px; padding: 0 4px; gap: 7px; font-size: 90px; }
			.button:focus::part(label) { padding: 0 3px; }`)
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(BeTrue())
		Expect(g.problem).To(BeFalse())
		paint(false, 64, rect(19, 3, 18, 35), rect(48, 3, 51, 35), true)
		before := g.theme.current()
		want := paint(true, 32, rect(19, 3, 18, 35), rect(48, 3, 51, 35), true)

		edit("light.css", `.button:focus::part(icon) { width: 40px; font-size: 27px; }`)
		edit("dark.css", `.button:focus::part(icon) { width: var(--missing); }`)
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(g.problem).To(BeTrue())
		Expect(g.theme.current() == before).To(BeTrue())
		Expect(paint(true, 32, rect(19, 3, 18, 35), rect(48, 3, 51, 35), true)).To(Equal(want))
	})
})

func galleryButtonView(g *gallery, clip *ui.Rect, measure ui.TextMeasurer) *galleryView {
	ctx := ui.NewPaintContext(ui.Point{})
	if clip != nil {
		ctx.SetClip(*clip)
	}
	return &galleryView{g: g, painter: &painter{
		styledFrame: g.theme.current(), ctx: ctx, effectsClip: clip,
		measured: make(map[textKey]ui.Size), layout: ui.LayoutContext{Measure: measure},
	}}
}
