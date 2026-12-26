package main

import (
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism button CSS reload", func() {
	const label = "Primary"

	var dir string
	var write func(name, source string)

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		write = func(name, source string) {
			Expect(os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600)).To(Succeed())
		}
		write("base.css", `
			.window { color: #111111; }
			.primary, .button { width: 85px; height: 38px; padding: 0; border-width: 0; color: #ffffff; background-color: #123; font-size: 14px; }
			.primary::part(label), .button::part(label) { padding: 0 5px; }
		`)
		write("light.css", `.window { background-color: #eeeeee; }`)
		write("dark.css", `.window { background-color: #111111; }`)
	})

	paintButton := func(g *gallery, button actionButton, frame styledFrame) (ui.Rect, ui.PaintCommand, ui.Rect) {
		GinkgoHelper()
		g.hits = nil
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.EnableAccessibilityBounds()
		view := &galleryView{
			g: g, content: true,
			painter: &painter{
				styledFrame: frame, ctx: ctx, measured: make(map[textKey]ui.Size),
				layout: ui.LayoutContext{
					Measure: func(text, _ string, _ float32) (ui.Size, error) {
						return ui.Size{Width: 10 * float32(len([]rune(text))), Height: 21}, nil
					},
				},
			},
		}
		bounds := rect(12, 20, 85, 38)
		g.body = bounds
		view.actionButton(bounds, button, button.ID() == "latched" && g.latched)
		Expect(view.err).NotTo(HaveOccurred())
		geometry, visible := ctx.AccessibilityBounds(button.ID())
		Expect(visible).To(BeTrue())
		target, ok := g.find(button.ID())
		Expect(ok).To(BeTrue())
		Expect(target.target).To(BeIdenticalTo(button.Button))
		Expect(geometry).To(Equal(target.rect))
		Expect(g.hitAt(ui.Point{X: bounds.X + 1, Y: bounds.Y + 1}).target).To(BeIdenticalTo(button.Button))
		Expect(g.hitAt(ui.Point{X: bounds.X - 1, Y: bounds.Y + 1}).target).To(BeNil())
		commands := ctx.Commands()
		Expect(commands).To(ContainElement(And(HaveField("Type", ui.PaintRect), HaveField("Rect", geometry),
			HaveField("Color", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 0xff}))))
		for _, command := range commands {
			if command.Type != ui.PaintText {
				continue
			}
			Expect(command.Clip).NotTo(BeNil())
			return geometry, command, *command.Clip
		}
		Fail("expected the actionButton to paint a label")
		return ui.Rect{}, ui.PaintCommand{}, ui.Rect{}
	}

	It("applies a live label padding edit to Button fitting without changing its geometry", func() {
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		beforeFrame := g.theme.current()
		primary, latched := g.buttons[0], g.buttons[3]
		bounds, before, beforeClip := paintButton(g, primary, beforeFrame)
		Expect(bounds).To(Equal(rect(12, 20, 85, 38)))
		Expect(before.Text).To(Equal(label))
		Expect(beforeClip).To(Equal(rect(17, 20, 75, 38)))
		g.setFocus(latched.ID(), true)
		g.latched = true
		_, beforeLatch, _ := paintButton(g, latched, beforeFrame)
		Expect(beforeLatch.Text).To(Equal("Toggle"))

		write("light.css", `
			.window { background-color: #eeeeee; }
			.primary::part(label) { padding: 0 12px; }
			.button:checked:selected:focus::part(label) { padding: 0 16px; }
		`)
		g.reloadTheme()
		Expect(g.problem).To(BeFalse())
		afterFrame := g.theme.current()
		afterBounds, after, afterClip := paintButton(g, primary, afterFrame)
		Expect(afterBounds).To(Equal(bounds))
		Expect(after.Text).To(Equal("Prima…"))
		Expect(after.Rect.Width).To(BeNumerically("<", before.Rect.Width))
		Expect(afterClip).To(Equal(rect(24, 20, 61, 38)))
		Expect(afterClip.Width).To(BeNumerically("<", beforeClip.Width))

		_, afterLatch, latchClip := paintButton(g, latched, afterFrame)
		Expect(afterLatch.Text).To(Equal("Togg…"))
		Expect(latchClip).To(Equal(rect(28, 20, 53, 38)))
		Expect(afterFrame.Generation()).To(Equal(beforeFrame.Generation() + 1))
		_, retained, _ := paintButton(g, primary, beforeFrame)
		Expect(retained).To(Equal(before))
	})

	DescribeTable("rejects fixed button insets without separating its paint, accessibility and hit bounds",
		func(inactive, selector, declaration, state string, index int) {
			active, initial, other := "light", css.ThemeLight, css.ThemeDark
			if inactive == "light" {
				active, initial, other = "dark", css.ThemeDark, css.ThemeLight
			}
			g, err := newGallery(dir, initial)
			Expect(err).NotTo(HaveOccurred())
			button := g.buttons[index]
			g.setFocus(button.ID(), true)
			g.latched = button.ID() == "latched"
			before := g.theme.current()
			bounds, label, _ := paintButton(g, button, before)

			write(active+".css", `.primary::part(label), .button::part(label) { padding: 0 15px; }`)
			write(inactive+".css", selector+" { "+declaration+" }")
			Expect(g.theme.refresh()).To(MatchError(And(
				ContainSubstring("validate "+inactive+" palette"),
				ContainSubstring("."+button.class+" button state "+state),
				ContainSubstring("fixed border box"),
				ContainSubstring("nonzero margin or outward host shadow"),
			)))
			Expect(g.theme.current() == before).To(BeTrue())
			for _, theme := range []css.Theme{initial, other} {
				Expect(g.theme.SwitchTheme(theme)).To(Succeed())
				afterBounds, afterLabel, _ := paintButton(g, button, g.theme.current())
				Expect(afterBounds).To(Equal(bounds))
				Expect(afterLabel).To(Equal(label))
			}
		},
		Entry("for margin on the inactive dark focused primary button", "dark", ".primary:focus", "margin: 20px;", "0x2", 0),
		Entry("for a host shadow on the inactive light focused latched button", "light", ".button:checked:selected:focus", "shadow: 0 4 20 1 #123;", "0x2a", 3),
	)

	It("allows zero margins, a host shadow without an outset, and decorative outsets", func() {
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		write("light.css", `
			.primary { margin: 0; shadow: 0 0 0 0 #123; }
			.primary::part(shadow), .primary:focus::part(glow) { height: 6px; background-color: #123; }
		`)
		Expect(g.theme.refresh()).To(Succeed())
		g.setFocus(g.buttons[0].ID(), true)
		bounds, command, _ := paintButton(g, g.buttons[0], g.theme.current())
		Expect(bounds).To(Equal(rect(12, 20, 85, 38)))
		Expect(command.Text).To(Equal(label))
	})

	It("keeps both published palettes when Button rejects an inactive dark state", func() {
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		beforeFrame := g.theme.current()
		bounds, before, _ := paintButton(g, g.buttons[0], beforeFrame)

		write("light.css", `
			.window { background-color: #dddddd; }
			.primary::part(label) { padding: 0 12px; }
		`)
		write("dark.css", `
			.window { background-color: #111111; }
			.button:checked:selected { font-size: 0px; }
			.button:checked:selected::part(label) { padding: 0 12px; }
		`)
		err = g.theme.refresh()
		Expect(err).To(MatchError(And(
			ContainSubstring("validate dark palette"),
			ContainSubstring("font size must be positive"),
		)))
		Expect(g.theme.current() == beforeFrame).To(BeTrue(), "a rejected reload must retain the identical publication")
		afterBounds, after, _ := paintButton(g, g.buttons[0], g.theme.current())
		Expect(afterBounds).To(Equal(bounds))
		Expect(after).To(Equal(before))

		// Switching selects the old palettes; it does not publish the rejected edit.
		Expect(g.theme.SwitchTheme(css.ThemeDark)).To(Succeed())
		darkFrame := g.theme.current()
		Expect(darkFrame.Generation()).To(Equal(beforeFrame.Generation() + 1))
		darkBinding, ok := darkFrame.Lookup("button", presentation.Checked|presentation.Selected)
		Expect(ok).To(BeTrue())
		Expect(darkBinding.Slots(presentation.Host).Pixels("font-size", -1)).To(Equal(float32(14)))
		darkLabel, ok := darkBinding.PartSlots("label")
		Expect(ok).To(BeTrue())
		Expect(darkLabel.Pixels("padding-left", -1)).To(Equal(float32(5)))

		Expect(g.theme.SwitchTheme(css.ThemeLight)).To(Succeed())
		lightBinding, ok := g.theme.current().Lookup("primary", 0)
		Expect(ok).To(BeTrue())
		lightLabel, ok := lightBinding.PartSlots("label")
		Expect(ok).To(BeTrue())
		Expect(lightLabel.Pixels("padding-left", -1)).To(Equal(float32(5)))
	})
})
