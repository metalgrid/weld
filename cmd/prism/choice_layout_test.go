package main

import (
	"errors"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func checkChoicePaintBounds(ctx *ui.PaintContext, id ui.ID, row ui.Rect, clip *ui.Rect) {
	GinkgoHelper()
	want := row
	if clip != nil {
		x, y := max(row.X, clip.X), max(row.Y, clip.Y)
		want = rect(x, y, min(row.X+row.Width, clip.X+clip.Width)-x, min(row.Y+row.Height, clip.Y+clip.Height)-y)
	}
	bounds, ok := ctx.AccessibilityBounds(id)
	Expect(ok).To(Equal(valid(want)))
	if ok {
		Expect(bounds).To(Equal(want))
	}
}

var _ = Describe("Prism choice layout", func() {
	var dir string
	var g *gallery
	write := func(palette, rules string) {
		GinkgoHelper()
		Expect(os.WriteFile(filepath.Join(dir, palette+".css"), []byte(rules), 0o600)).To(Succeed())
	}
	measure := func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
	}
	viewport := ui.Size{Width: defaultWidth, Height: defaultHeight}
	frame := func() []ui.PaintCommand {
		GinkgoHelper()
		commands, err := g.frame(viewport, measure, nil)
		Expect(err).NotTo(HaveOccurred())
		return commands
	}
	row := func(id ui.ID) ui.Rect {
		GinkgoHelper()
		h, ok := g.find(id)
		Expect(ok).To(BeTrue(), "missing hit for %s", id)
		return h.rect
	}
	caption := func(r ui.Rect, commands []ui.PaintCommand) ui.PaintCommand {
		GinkgoHelper()
		for _, c := range commands {
			if c.Type == ui.PaintText && c.FontPath == "" && r.Contains(ui.Point{X: c.Rect.X, Y: c.Rect.Y}) {
				return c
			}
		}
		Fail("missing choice caption")
		return ui.PaintCommand{}
	}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		write("base", `
			.window { color: #123; }
			.check, .radio, .switch { width: 18px; height: 18px; min-height: 28px; padding: 0; gap: 9px; background-color: #222; }
			.check::part(mark) { font-size: 11px; background-color: #fff; }
			.radio::part(mark), .switch::part(mark) { background-color: #fff; }
			.switch::part(mark) { padding: 2px; }
		`)
		write("light", "")
		write("dark", "")
		var err error
		g, err = newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
	})

	It("uses checked-and-selected and keyboard focus for CSS geometry without shrinking the hit row", func() {
		before := frame()
		write("light", `
			.check:checked:selected:focus, .radio:checked:selected:focus, .switch:checked:selected:focus {
				width: 42px; height: 14px; padding: 3px; gap: 5px; color: #456; }
			.check:checked:selected:focus::part(mark) { font-size: 8px; }
			.radio:checked:selected:focus::part(mark) { indicator-size: 4px; }
			.switch:checked:selected:focus::part(mark) { padding: 4px; }
		`)
		Expect(g.theme.refresh()).To(Succeed())
		for _, id := range []ui.ID{"check-a", "radio-a", "switch-a"} {
			By(string(id))
			r := row(id)
			g.setFocus(id, true)
			commands := frame()
			label := caption(r, commands)
			Expect(label.Text).To(Equal(caption(r, before).Text))
			Expect(label.Color).To(Equal(ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}))
			Expect(label.Clip).NotTo(BeNil())
			Expect(label.Clip.X).To(Equal(r.X + 3 + 42 + 5))
			Expect(label.Clip.Height).To(Equal(r.Height - 6))
			switch id {
			case "check-a":
				Expect(commands).To(ContainElement(And(HaveField("Text", string(icons.IconCheck)),
					HaveField("Clip", new(rect(r.X+3, r.Y+7, 42, 14))), HaveField("FontSize", float32(8)))))
			case "radio-a":
				Expect(commands).To(ContainElement(And(HaveField("Type", ui.PaintRoundedRect),
					HaveField("Rect", rect(r.X+22, r.Y+12, 4, 4)))))
			case "switch-a":
				Expect(commands).To(ContainElement(And(HaveField("Type", ui.PaintRoundedRect),
					HaveField("Rect", rect(r.X+35, r.Y+11, 6, 6)))))
			}
			Expect(row(id)).To(Equal(r))
			point := ui.Point{X: r.X + r.Width - 1, Y: r.Y + r.Height - 1}
			Expect(g.hitAt(point).id).To(Equal(id))
			Expect(g.event(ui.Event{Type: ui.EventPointerDown, Pointer: point})).To(BeTrue())
			Expect(g.keyboard).To(BeFalse())
			Expect(caption(r, frame())).To(Equal(caption(r, before)), "pointer focus alone does not match :focus")
			Expect(g.event(ui.Event{Type: ui.EventPointerCancel})).To(BeTrue())
		}
	})

	DescribeTable("rejects an invalid inactive choice state without publishing either palette", func(selector, property, diagnostic string) {
		Expect(g.theme.SwitchTheme(css.ThemeDark)).To(Succeed())
		darkCommands := frame()
		Expect(g.theme.SwitchTheme(css.ThemeLight)).To(Succeed())
		before := g.theme.current()
		commands := frame()
		write("light", `.check, .radio, .switch { width: 36px; }`)
		write("dark", selector+" { "+property+" }")
		Expect(g.theme.refresh()).To(MatchError(And(ContainSubstring("validate dark palette"), ContainSubstring(diagnostic),
			ContainSubstring("fixed border box"))))
		Expect(g.theme.current()).To(Equal(before))
		Expect(frame()).To(Equal(commands))
		Expect(g.theme.SwitchTheme(css.ThemeDark)).To(Succeed())
		Expect(frame()).To(Equal(darkCommands), "the old dark palette remains usable")
	},
		Entry("checkbox checked and focused margin", ".check:checked:selected:focus", "margin: 1px", ".check checkbox state 0x2a"),
		Entry("radio unchecked and focused outward host shadow", ".radio:focus", "shadow: 0 0 2 0 #123", ".radio radio state 0x2"),
		Entry("switch disabled and checked margin", ".switch:disabled:checked", "margin: 3px", ".switch switch state 0x38"),
	)

	It("discards frame commands and hits when measuring a choice fails, then recovers", func() {
		before := frame()
		failure := errors.New("test: choice caption measurement failed")
		commands, err := g.frame(viewport, func(text, font string, size float32) (ui.Size, error) {
			if text == "Option A" {
				return ui.Size{}, failure
			}
			return measure(text, font, size)
		}, nil)
		Expect(err).To(MatchError(failure))
		Expect(commands).To(BeNil())
		Expect(g.hits).To(BeEmpty())
		Expect(g.paintContext).To(BeNil())
		Expect(frame()).To(Equal(before))
	})

	It("keeps a single palette even if publication changes during choice measurement", func() {
		write("dark", `.window { color: #cde; } .check, .radio, .switch { background-color: #ace; }`)
		Expect(g.theme.refresh()).To(Succeed())
		before := frame()
		changed := false
		commands, err := g.frame(viewport, func(text, font string, size float32) (ui.Size, error) {
			if text == "Checked" && !changed {
				Expect(g.theme.SwitchTheme(css.ThemeDark)).To(Succeed())
				changed = true
			}
			return measure(text, font, size)
		}, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(changed).To(BeTrue())
		Expect(commands).To(Equal(before))
		Expect(frame()).NotTo(Equal(before))
	})

	It("budgets choice captions and the check glyph with all other frame text", func() {
		write("light", `
			.title { font-size: 7px; } .caption { font-size: 8px; }
			.nav { font-size: 9px; } .tab { font-size: 10px; }
			.muted { font-size: 11px; } .primary { font-size: 12px; }
			.button { font-size: 13px; } .input { font-size: 15px; }
			.check { font-size: 3px; } .check:checked { font-size: 20px; }
			.radio { font-size: 22px; } .radio:checked { font-size: 24px; }
			.switch { font-size: 80px; } .switch:checked { font-size: 26px; }
			.check::part(mark) { font-size: 96px; }
		`)
		Expect(g.theme.refresh()).To(Succeed())
		p := &painter{
			styledFrame: g.theme.current(), ctx: ui.NewPaintContext(ui.Point{}),
			layout: ui.LayoutContext{Measure: measure}, measured: make(map[textKey]ui.Size),
		}
		v := galleryView{painter: p, g: g}
		v.draw(viewport)
		Expect(p.err).NotTo(HaveOccurred())
		Expect(p.fontCount).To(Equal(len(p.fonts)), "exercise a saturated allocator")
		commands := p.ctx.Commands()
		for _, command := range commands {
			if command.Type == ui.PaintText {
				Expect(command.FontSize).To(BeNumerically(">=", 6))
				Expect(command.FontSize).To(BeNumerically("<=", 64))
				Expect(p.fonts[:p.fontCount]).To(ContainElement(fontKey{command.FontPath, command.FontSize}))
			}
		}
		Expect(commands).To(ContainElement(And(HaveField("FontPath", icons.FontIdentifier), HaveField("Text", string(icons.IconCheck)),
			HaveField("FontSize", float32(64)))))
	})
})
