package sdl3

import (
	"github.com/metalgrid/weld/internal/icons"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU paint fonts", func() {
	It("keys by embedded face and the native 1/64-pixel size", func() {
		regular, err := newGPUFontKey("", 18.5)
		Expect(err).NotTo(HaveOccurred())
		same, err := newGPUFontKey("", 18.501)
		Expect(err).NotTo(HaveOccurred())
		Expect(same).To(Equal(regular))
		next, err := newGPUFontKey("", 18.5078125)
		Expect(err).NotTo(HaveOccurred())
		Expect(next.size64).To(Equal(regular.size64 + 1))
		icon, err := newGPUFontKey(icons.FontIdentifier, 18.5)
		Expect(err).NotTo(HaveOccurred())
		Expect(icon.size64).To(Equal(regular.size64))
		Expect(icon).NotTo(Equal(regular))
	})
})
