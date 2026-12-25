package sdl3

import (
	"unsafe"

	"github.com/metalgrid/weld/ui"
	"github.com/jupiterrider/purego-sdl3/sdl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Mouse wheel events", func() {
	It("translates wheel deltas and pointer coordinates", func() {
		platform, err := NewPlatform("wheel test", 320, 240)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)
		for {
			_, ok := platform.PollEvent()
			if !ok {
				break
			}
		}

		var raw sdl.Event
		wheel := (*sdl.MouseWheelEvent)(unsafe.Pointer(&raw))
		wheel.Type = sdl.EventMouseWheel
		wheel.X = 1.5
		wheel.Y = -2
		wheel.MouseX = 10
		wheel.MouseY = 20
		Expect(sdl.PushEvent(&raw)).To(BeTrue())

		event, ok := platform.PollEvent()
		Expect(ok).To(BeTrue())
		Expect(event.Type).To(Equal(ui.EventMouseWheel))
		Expect(event.Wheel).To(Equal(ui.Point{X: 1.5, Y: -2}))
		Expect(event.Pointer).To(Equal(ui.Point{X: 10, Y: 20}))
	})
})
