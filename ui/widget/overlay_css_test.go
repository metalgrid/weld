package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Overlay backdrop", func() {
	ginkgo.It("uses the current palette and preserves an explicit transparent backdrop", func() {
		h := NewOverlayHost("host", NewLabel("base", "Base", DefaultStyle()))
		Expect(h.backdrop().A).NotTo(BeZero())
		paths := newFileThemePaths("", "overlay-host::part(backdrop) { background-color: #12345678; }", "overlay-host::part(backdrop) { background-color: #00000000; }")
		theme, err := paths.load(h)
		Expect(err).NotTo(HaveOccurred())
		light := ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 0x78}
		Expect(h.backdrop()).To(Equal(light))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(h.backdrop()).To(BeZero())
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(h.backdrop()).To(Equal(light))
	})
})
