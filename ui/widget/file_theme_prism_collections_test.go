package widget_test

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Shipped Prism collection file themes", func() {
	ginkgo.It("shares palette colors without changing geometry or obscuring selection", func() {
		c := newThemedCollections("prism")
		check := func(surface, ink, searchFill, searchInk, mark uint32, selection ui.Color) {
			ginkgo.GinkgoHelper()
			frames := c.paint()
			for _, frame := range frames {
				c.expectRoot(frame, ui.PaintRect, surface)
			}
			c.expectInk(frames, ink, ink, searchInk)
			for i, labels := range [3][2]string{{"First", "Second"}, {"Child", "Branch"}, {"Alpha", "Alpine"}} {
				c.expectSelection(frames[i], ui.PaintRect, selection, labels[0], labels[1])
			}
			Expect(frames[1]).To(ContainElement(And(HaveField("Type", ui.PaintRect),
				HaveField("Rect.Width", float32(8)), HaveField("Rect.Height", float32(8)), HaveField("Color", selection))))
			Expect(frames[2]).To(ContainElements(collectionText("^", ink), And(HaveField("Type", ui.PaintRect),
				HaveField("Rect", c.searchWell(frames[2])), HaveField("Color", collectionColor(searchFill)))))
			Expect(frames[3]).To(ContainElements(collectionText("●", mark), collectionText("○", ink)))
		}
		checkFocus := func(ink uint32) {
			ginkgo.GinkgoHelper()
			for i, host := range c.hosts {
				Expect(c.router.Focus(host.ID())).To(Succeed())
				frame := c.paint()[i]
				for _, label := range [][]string{{"First", "Second"}, {"Branch", "Child"}, {"^", "Alpha", "Al"}, {"One", "Two"}}[i] {
					Expect(frame).To(ContainElement(collectionText(label, ink)))
				}
			}
		}
		lightSelection := ui.Color{R: 0x4f, G: 0x82, B: 0xe8, A: 0x5c}
		darkSelection := ui.Color{R: 0x8f, G: 0xa6, B: 0xff, A: 0x66}
		check(0xe3f1fe, 0x292d4b, 0xfbfcfe, 0x292d4b, 0x3363c8, lightSelection)
		checkFocus(0x263b68)
		Expect(c.router.Focus("dropdown")).To(Succeed())
		Expect(c.theme.SetDark(true)).To(Succeed())
		Expect(c.paint()[2]).To(ContainElements(collectionText("Al", 0xf4f6ff), collectionText("Alpha", 0xf4f6ff)))
		c.router.Blur()
		check(0x1c2338, 0xe9ecf8, 0x171d30, 0xeef1fb, 0x8fa6ff, darkSelection)
		checkFocus(0xf4f6ff)

		Expect(c.router.Focus("dropdown")).To(Succeed())
		c.reload(`dropdown:focus::part(search) { color: #fedcba; }`)
		Expect(c.router.Focused()).To(Equal(ui.ID("dropdown")))
		focused := c.paint()[2]
		Expect(focused).To(ContainElements(collectionText("Al", 0xfedcba), collectionText("Alpha", 0xf4f6ff)))
		c.expectSelection(focused, ui.PaintRect, darkSelection, "Alpha", "Alpine")
		Expect(c.theme.SetDark(false)).To(Succeed())
		Expect(c.paint()[2]).To(ContainElement(collectionText("Al", 0x263b68)))
	})
})
