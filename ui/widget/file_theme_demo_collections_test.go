package widget_test

import (
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Shipped Demo collection file themes", func() {
	ginkgo.It("keeps selected and search gradients while resolving row, option and search ink from files", func() {
		c := newThemedCollections("demo")
		check := func(surface, selection, ink uint32, gradient ui.Gradient) [4][]ui.PaintCommand {
			ginkgo.GinkgoHelper()
			frames := c.paint()
			for _, frame := range frames {
				c.expectRoot(frame, ui.PaintGradient, surface)
				Expect(frame).To(ContainElement(HaveField("Gradient", gradient)))
			}
			for i, labels := range [3][2]string{{"First", "Second"}, {"Child", "Branch"}, {"Alpha", "Alpine"}} {
				c.expectSelection(frames[i], ui.PaintGradient, collectionColor(selection), labels[0], labels[1])
				Expect(frames[i]).To(ContainElement(And(HaveField("Type", ui.PaintGradient),
					HaveField("Color", collectionColor(selection)), HaveField("Gradient", gradient))))
			}
			Expect(frames[1]).To(ContainElement(And(HaveField("Type", ui.PaintRoundedRect),
				HaveField("Rect.Width", float32(8)), HaveField("Rect.Height", float32(8)), HaveField("Color", collectionColor(selection)))))
			Expect(frames[2]).To(ContainElement(And(HaveField("Type", ui.PaintGradient),
				HaveField("Rect", c.searchWell(frames[2])), HaveField("Color", collectionColor(surface)), HaveField("Gradient", gradient))))
			Expect(frames[3]).To(ContainElements(collectionText("●", selection), collectionText("○", ink)))
			return frames
		}
		light := ui.Gradient{From: collectionColor(0xffffff), To: collectionColor(0xbed7fa), Direction: ui.GradientToBottom}
		dark := ui.Gradient{From: collectionColor(0x2b3952), To: collectionColor(0x17202e), Direction: ui.GradientToRight}
		c.expectInk(check(0xe0ebfa, 0x2d5fd2, 0x182030, light), 0x182030, 0x182030, 0x182030)
		Expect(c.theme.SetDark(true)).To(Succeed())
		before := check(0x17202e, 0x294b7a, 0xeef2ff, dark)
		c.expectInk(before, 0xeef2ff, 0xeef2ff, 0xeef2ff)

		c.reload(`:root { --collection-row-ink: #e2c4fa; --collection-option-ink: #f5bfcd;
			--dropdown-search-ink: #b6e2fc; --collection-focus-ink: #fff3bb; }`)
		c.expectInk(check(0x17202e, 0x294b7a, 0xeef2ff, dark), 0xe2c4fa, 0xf5bfcd, 0xb6e2fc)
		for i, host := range c.hosts {
			Expect(c.router.Focus(host.ID())).To(Succeed())
			frame := c.paint()[i]
			for _, label := range [][]string{{"First", "Second"}, {"Branch", "Child"}, {"Alpha", "Al"}, {"One", "Two"}}[i] {
				Expect(frame).To(ContainElement(collectionText(label, 0xfff3bb)))
			}
		}
		Expect(c.theme.SetDark(false)).To(Succeed())
		c.expectInk(check(0xe0ebfa, 0x2d5fd2, 0x182030, light), 0x182030, 0x182030, 0x182030)
	})
})

type themedCollections struct {
	hosts    [4]ui.Element
	theme    *widget.FileTheme
	router   ui.Router
	darkPath string
	dropdown *widget.DropdownState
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
	c := &themedCollections{dropdown: widget.NewDropdownState()}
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
	Expect(frames[0]).To(ContainElements(collectionText("First", row), collectionText("Second", row)))
	Expect(frames[1]).To(ContainElements(collectionText("Branch", row), collectionText("Child", row)))
	Expect(frames[2]).To(ContainElements(collectionText("Alpha", option), collectionText("Alpine", option), collectionText("Al", search)))
	Expect(frames[3]).To(ContainElements(collectionText("One", option), collectionText("Two", option)))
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
	for i := len(frame) - 1; i >= 0; i-- {
		if frame[i].Type == ui.PaintText && frame[i].Text == label {
			return frame[i]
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
