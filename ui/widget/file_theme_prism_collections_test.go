package widget_test

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Shipped Prism collection file themes", func() {
	ginkgo.It("shares palette colors without changing geometry or obscuring selection", func() {
		c := newThemedCollections("prism")
		check := func(surface, ink, searchFill, searchInk, mark, fill, selectedInk uint32) {
			ginkgo.GinkgoHelper()
			frames := c.paint()
			for _, frame := range frames {
				c.expectRoot(frame, ui.PaintRect, surface)
			}
			c.expectInk(frames, ink, ink, searchInk)
			c.expectSelections(frames, fill, selectedInk, collectionColor(surface))
			c.expectDisclosures(frames[1])
			Expect(frames[2]).To(ContainElements(collectionText("^", ink), And(HaveField("Type", ui.PaintRect),
				HaveField("Rect", c.searchWell(frames[2])), HaveField("Color", collectionColor(searchFill)))))
			c.expectMarks(frames[3], mark, ink, collectionColor(surface))
		}
		checkFocus := func(ink uint32) {
			ginkgo.GinkgoHelper()
			for i, host := range c.hosts {
				Expect(c.router.Focus(host.ID())).To(Succeed())
				frame := c.paint()[i]
				for _, label := range [][]string{{"Second"}, {"Branch"}, {"^", "Alpine", "Al"}, {"One", "Two"}}[i] {
					Expect(frame).To(ContainElement(collectionText(label, ink)))
				}
			}
		}
		check(0xe3f1fe, 0x292d4b, 0xfbfcfe, 0x292d4b, 0x3363c8, 0x214fb9, 0xf7fbff)
		checkFocus(0x263b68)
		Expect(c.router.Focus("dropdown")).To(Succeed())
		Expect(c.theme.SetDark(true)).To(Succeed())
		Expect(c.paint()[2]).To(ContainElements(collectionText("Al", 0xf4f6ff), collectionText("Alpha", 0x191c31)))
		c.router.Blur()
		check(0x1c2338, 0xe9ecf8, 0x171d30, 0xeef1fb, 0x8fa6ff, 0x8fa6ff, 0x191c31)
		checkFocus(0xf4f6ff)

		Expect(c.router.Focus("dropdown")).To(Succeed())
		c.reload(`dropdown:focus::part(search) { color: #fedcba; }`)
		Expect(c.router.Focused()).To(Equal(ui.ID("dropdown")))
		focused := c.paint()
		Expect(focused[2]).To(ContainElements(collectionText("Al", 0xfedcba), collectionText("Alpha", 0x191c31)))
		c.expectSelections(focused, 0x8fa6ff, 0x191c31, collectionColor(0x1c2338))
		Expect(c.theme.SetDark(false)).To(Succeed())
		Expect(c.paint()[2]).To(ContainElement(collectionText("Al", 0x263b68)))
	})
})
