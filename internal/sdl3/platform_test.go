package sdl3

import (
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Platform", func() {
	It("creates and destroys a window and renderer", func() {
		platform, err := NewPlatform("smoke test", 320, 240)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)

		Expect(platform.Clear(20, 30, 40, 255)).To(Succeed())
		size, err := platform.MeasureText("Hello", "", 16)
		Expect(err).NotTo(HaveOccurred())
		Expect(size.Width).To(BeNumerically(">", 0))
		Expect(platform.Render([]ui.PaintCommand{
			{Type: ui.PaintRect, Rect: ui.Rect{Width: 10, Height: 10}, Color: ui.Color{R: 255, A: 255}, Clip: &ui.Rect{X: 0, Y: 0, Width: 5, Height: 5}},
			{Type: ui.PaintText, Rect: ui.Rect{X: 20, Y: 20, Width: size.Width, Height: size.Height}, Color: ui.Color{R: 255, A: 255}, Text: "Hello", FontSize: 16},
		})).To(Succeed())
		Expect(platform.Present()).To(Succeed())
	})
})
