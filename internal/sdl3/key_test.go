package sdl3

import (
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Key normalization", func() {
	It("maps SDL key names to UI key names", func() {
		platform := &Platform{}
		Expect(platform.normalizeKey("Right")).To(Equal(ui.Key("ArrowRight")))
		Expect(platform.normalizeKey("Left")).To(Equal(ui.Key("ArrowLeft")))
		Expect(platform.normalizeKey("Up")).To(Equal(ui.Key("ArrowUp")))
		Expect(platform.normalizeKey("Down")).To(Equal(ui.Key("ArrowDown")))
		Expect(platform.normalizeKey("Return")).To(Equal(ui.Key("Enter")))
		Expect(platform.normalizeKey("PageUp")).To(Equal(ui.Key("PageUp")))
	})
})
