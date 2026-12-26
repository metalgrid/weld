package widget_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Shipped Demo collection file themes", func() {
	ginkgo.It("paints a legible selection over the retained host and search gradients", func() {
		c := newThemedCollections("demo")
		check := func(surface, fill, selectedInk, mark, ink uint32, gradient ui.Gradient) [4][]ui.PaintCommand {
			ginkgo.GinkgoHelper()
			frames := c.paint()
			for _, frame := range frames {
				c.expectRoot(frame, ui.PaintGradient, surface)
				Expect(frame).To(ContainElement(And(HaveField("Type", ui.PaintGradient),
					HaveField("Rect", frame[0].Rect), HaveField("Gradient", gradient))))
			}
			c.expectSelections(frames, fill, selectedInk, gradient.From, gradient.To)
			c.expectDisclosures(frames[1])
			Expect(frames[2]).To(ContainElement(And(HaveField("Type", ui.PaintGradient),
				HaveField("Rect", c.searchWell(frames[2])), HaveField("Color", collectionColor(surface)), HaveField("Gradient", gradient))))
			c.expectMarks(frames[3], mark, ink, gradient.From, gradient.To)
			return frames
		}
		light := ui.Gradient{From: collectionColor(0xffffff), To: collectionColor(0xbed7fa), Direction: ui.GradientToBottom}
		dark := ui.Gradient{From: collectionColor(0x2b3952), To: collectionColor(0x17202e), Direction: ui.GradientToRight}
		checkLight := func() {
			c.expectInk(check(0xe0ebfa, 0x214fb9, 0xffffff, 0x2d5fd2, 0x182030, light), 0x182030, 0x182030, 0x182030)
		}
		checkLight()
		Expect(c.theme.SetDark(true)).To(Succeed())
		before := check(0x17202e, 0xb8d2ff, 0x17202e, 0xb8d2ff, 0xeef2ff, dark)
		c.expectInk(before, 0xeef2ff, 0xeef2ff, 0xeef2ff)

		c.reload(`:root { --collection-row-ink: #e2c4fa; --collection-option-ink: #f5bfcd;
			--dropdown-search-ink: #b6e2fc; --collection-focus-ink: #fff3bb; --collection-selected-ink: #17283e; }`)
		c.expectInk(check(0x17202e, 0xb8d2ff, 0x17283e, 0xb8d2ff, 0xeef2ff, dark), 0xe2c4fa, 0xf5bfcd, 0xb6e2fc)
		for i, host := range c.hosts {
			Expect(c.router.Focus(host.ID())).To(Succeed())
			frame := c.paint()[i]
			for _, label := range [][]string{{"Second"}, {"Branch"}, {"Alpine", "Al"}, {"One", "Two"}}[i] {
				Expect(frame).To(ContainElement(collectionText(label, 0xfff3bb)))
			}
		}
		c.router.Blur()
		Expect(c.theme.SetDark(false)).To(Succeed())
		checkLight()
	})
})

type themedCollections struct {
	hosts    [4]ui.Element
	theme    *widget.FileTheme
	router   ui.Router
	darkPath string
	dropdown *widget.DropdownState
	tree     *widget.TreeState
	sizes    [4]ui.Size
}

func newThemedCollections(name string) *themedCollections {
	ginkgo.GinkgoHelper()
	list := widget.NewListState()
	list.Select(0)
	tree := widget.NewTreeState()
	tree.Select("child")
	tree.SetExpanded("branch", true)
	radio := widget.NewRadioGroupState()
	radio.Select("one")
	style := widget.DefaultStyle()
	c := &themedCollections{dropdown: widget.NewDropdownState(), tree: tree}
	c.dropdown.Select(1)
	c.dropdown.SetOpen(true)
	c.dropdown.SetSearchText("Al")
	c.hosts = [4]ui.Element{
		widget.NewList("list", []string{"First", "Second"}, list, style, nil),
		widget.NewTree("tree", &widget.TreeNode{ID: "branch", Label: "Branch",
			Children: []*widget.TreeNode{{ID: "child", Label: "Child"}}}, tree, style, nil),
		widget.NewDropdown("dropdown", []string{"Alpha", "Alpine"}, c.dropdown, style, nil, true),
		widget.NewRadioGroup("radios", []widget.RadioOption{{ID: "one", Label: "One"}, {ID: "two", Label: "Two"}}, radio, style, nil),
	}
	for _, host := range c.hosts {
		Expect(c.router.Register(host)).To(Succeed())
	}
	if name == "prism" {
		c.paint() // Capture constructor geometry before attaching the color-only sheets.
	}

	dir := ginkgo.GinkgoT().TempDir()
	for _, file := range []string{"base.css", "light.css", "dark.css"} {
		css, err := os.ReadFile(filepath.Join("..", "..", "themes", name, file))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, file), css, 0o600)).To(Succeed())
	}
	c.darkPath = filepath.Join(dir, "dark.css")
	hosts := c.hosts[:]
	if name == "demo" {
		// These are the other Demo targets needed to validate var()-using rules.
		hosts = append(hosts, widget.NewLabel("demo-window", "", style),
			widget.NewSlider("gallery-slider", widget.NewSliderState(), 0, 100, 1, style, nil),
			widget.NewSwitch("gallery-switch", "", widget.NewSwitchState(), style, nil))
	}
	theme, err := widget.LoadFileTheme(filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), c.darkPath, hosts...)
	Expect(err).NotTo(HaveOccurred())
	c.theme = theme
	if name == "demo" {
		c.paint() // Demo intentionally has themed shadow outsets.
	}
	return c
}

func (c *themedCollections) reload(css string) {
	ginkgo.GinkgoHelper()
	data, err := os.ReadFile(c.darkPath)
	Expect(err).NotTo(HaveOccurred())
	Expect(os.WriteFile(c.darkPath, append(data, "\n"+css...), 0o600)).To(Succeed())
	Expect(c.theme.Reload()).To(Succeed())
	Expect(c.dropdown.Open()).To(BeTrue())
	Expect(c.dropdown.Selected()).To(Equal(1))
	Expect(c.dropdown.SearchText()).To(Equal("Al"))
}

func (c *themedCollections) paint() [4][]ui.PaintCommand {
	ginkgo.GinkgoHelper()
	layout := &ui.LayoutContext{Measure: func(text, _ string, px float32) (ui.Size, error) {
		return ui.Size{Width: float32(len([]rune(text))) * px / 2, Height: px}, nil
	}}
	var frames [4][]ui.PaintCommand
	for i, host := range c.hosts {
		size, err := host.Layout(layout, ui.Constraints{Max: ui.Size{Width: 250, Height: 270}})
		Expect(err).NotTo(HaveOccurred())
		if c.sizes[i] == (ui.Size{}) {
			c.sizes[i] = size
		}
		Expect(size).To(Equal(c.sizes[i]), "geometry of %s", host.ID())
		paint := ui.NewPaintContext(ui.Point{})
		host.Paint(paint)
		frames[i] = paint.Commands()
	}
	return frames
}

func (c *themedCollections) expectRoot(frame []ui.PaintCommand, kind ui.PaintCommandType, surface uint32) {
	ginkgo.GinkgoHelper()
	Expect(frame).NotTo(BeEmpty())
	Expect(frame).To(ContainElement(And(HaveField("Type", kind), HaveField("Rect", frame[0].Rect), HaveField("Color", collectionColor(surface)))))
}

func (c *themedCollections) expectInk(frames [4][]ui.PaintCommand, row, option, search uint32) {
	ginkgo.GinkgoHelper()
	Expect(frames[0]).To(ContainElement(collectionText("Second", row)))
	Expect(frames[1]).To(ContainElement(collectionText("Branch", row)))
	Expect(frames[2]).To(ContainElements(collectionText("Alpine", option), collectionText("Al", search)))
	Expect(frames[3]).To(ContainElements(collectionText("One", option), collectionText("Two", option)))
}

func (c *themedCollections) expectSelections(frames [4][]ui.PaintCommand, fill, ink uint32, surfaces ...ui.Color) {
	ginkgo.GinkgoHelper()
	for i, labels := range [3][2]string{{"First", "Second"}, {"Child", "Branch"}, {"Alpha", "Alpine"}} {
		selected, other := c.lastText(frames[i], labels[0]), c.lastText(frames[i], labels[1])
		bg := c.interiorBackground(frames[i], selected.Rect)
		Expect(bg).To(Equal(collectionColor(fill)), "effective fill beneath %q", selected.Text)
		Expect(selected.Color).To(Equal(collectionColor(ink)), "ink of %q", selected.Text)
		Expect(collectionContrast(selected.Color, bg)).To(BeNumerically(">=", 4.5))
		Expect(collectionContrast(bg, c.interiorBackground(frames[i], other.Rect))).To(BeNumerically(">=", 3))
		for _, surface := range surfaces {
			Expect(collectionContrast(bg, surface)).To(BeNumerically(">=", 3), "selection against surface %v", surface)
		}
	}
}

func (c *themedCollections) expectDisclosures(unselected []ui.PaintCommand) {
	ginkgo.GinkgoHelper()
	check := func(frame []ui.PaintCommand) {
		txt := c.lastText(frame, "Branch")
		for _, command := range frame {
			if (command.Type == ui.PaintRect || command.Type == ui.PaintRoundedRect) && command.Rect.Width == 8 && command.Rect.Height == 8 {
				mark := c.interiorBackground(frame, command.Rect)
				Expect(mark).To(Equal(txt.Color), "disclosure uses the effective branch ink")
				Expect(collectionContrast(mark, c.interiorBackground(frame, txt.Rect))).To(BeNumerically(">=", 3))
				return
			}
		}
		ginkgo.Fail("missing branch disclosure")
	}
	check(unselected)
	c.tree.Select("branch")
	defer c.tree.Select("child")
	check(c.paint()[1])
}

func (c *themedCollections) expectMarks(frame []ui.PaintCommand, mark, ink uint32, surfaces ...ui.Color) {
	ginkgo.GinkgoHelper()
	Expect(frame).To(ContainElements(collectionText("●", mark), collectionText("○", ink)))
	glyph := c.lastText(frame, "●")
	for _, surface := range append(surfaces, c.interiorBackground(frame, glyph.Rect)) {
		Expect(collectionContrast(glyph.Color, surface)).To(BeNumerically(">=", 3), "checked radio mark against %v", surface)
	}
}

// Sample solid and gradient layers in command order at an interior point.
// Glyphs and the soft edges of rounded corners and shadows are not sampled.
func (c *themedCollections) interiorBackground(frame []ui.PaintCommand, rect ui.Rect) ui.Color {
	point := ui.Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}
	result := ui.Color{A: 255}
	for _, command := range frame {
		if !command.Rect.Contains(point) || (command.Clip != nil && !command.Clip.Contains(point)) {
			continue
		}
		color := command.Color
		switch command.Type {
		case ui.PaintGradient:
			x := (point.Y - command.Rect.Y) / command.Rect.Height
			if command.Gradient.Direction == ui.GradientToRight {
				x = (point.X - command.Rect.X) / command.Rect.Width
			}
			color = collectionMix(command.Gradient.From, command.Gradient.To, x)
		case ui.PaintRect, ui.PaintRoundedRect:
		default:
			continue
		}
		result = collectionMix(result, color, float32(color.A)/255)
	}
	return result
}

func collectionMix(from, to ui.Color, t float32) ui.Color {
	lerp := func(a, b uint8) uint8 { return uint8(math.Round(float64((1-t)*float32(a) + t*float32(b)))) }
	return ui.Color{R: lerp(from.R, to.R), G: lerp(from.G, to.G), B: lerp(from.B, to.B), A: 255}
}

func collectionContrast(a, b ui.Color) float64 {
	linear := func(c uint8) float64 {
		x := float64(c) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	luminance := func(c ui.Color) float64 { return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B) }
	x, y := luminance(a), luminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

func (c *themedCollections) expectSelection(frame []ui.PaintCommand, kind ui.PaintCommandType, fill ui.Color, selected, unselected string) {
	ginkgo.GinkgoHelper()
	var fills []ui.PaintCommand
	for _, command := range frame {
		if command.Type == kind && command.Color == fill && command.Rect.Width > 8 {
			fills = append(fills, command)
		}
	}
	Expect(fills).To(HaveLen(1), "highlight for %q", selected)
	run := c.lastText(frame, selected).Rect
	Expect(fills[0].Rect.Contains(ui.Point{X: run.X, Y: run.Y})).To(BeTrue(), "fill must cover %q", selected)
	run = c.lastText(frame, unselected).Rect
	Expect(fills[0].Rect.Contains(ui.Point{X: run.X, Y: run.Y})).To(BeFalse(), "fill must not cover %q", unselected)
}

func (c *themedCollections) lastText(frame []ui.PaintCommand, label string) ui.PaintCommand {
	ginkgo.GinkgoHelper()
	for _, command := range slices.Backward(frame) {
		if command.Type == ui.PaintText && command.Text == label {
			return command
		}
	}
	ginkgo.Fail("missing text: " + label)
	return ui.PaintCommand{}
}

func (c *themedCollections) searchWell(frame []ui.PaintCommand) ui.Rect {
	ginkgo.GinkgoHelper()
	run := c.lastText(frame, "Al").Rect
	for _, command := range frame[1:] {
		if command.Rect != frame[0].Rect && command.Rect.Contains(ui.Point{X: run.X, Y: run.Y}) && command.Rect.Width > run.Width {
			// The inner search well is inset one pixel from the search border box.
			return ui.Rect{X: command.Rect.X + 1, Y: command.Rect.Y + 1, Width: command.Rect.Width - 2, Height: command.Rect.Height - 2}
		}
	}
	ginkgo.Fail("missing search well")
	return ui.Rect{}
}

func collectionColor(rgb uint32) ui.Color {
	return ui.Color{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
}

func collectionText(label string, rgb uint32) OmegaMatcher {
	return And(HaveField("Type", ui.PaintText), HaveField("Text", label), HaveField("Color", collectionColor(rgb)))
}
