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

	It("refuses renderer calls after shutdown", func() {
		p, err := NewPlatform("closed", 32, 24)
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Close()).To(Succeed())

		_, measureErr := p.MeasureText("Hello", "", 16)
		for _, err := range []error{p.Clear(0, 0, 0, 255), p.Render(nil), p.Present(), p.Screenshot(""), measureErr} {
			Expect(err).To(MatchError("sdl3: Platform is closed"))
		}
	})

	It("keeps SDL with the first owner until close", func() {
		first, err := NewPlatform("first", 32, 24)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(first.Close)

		second, err := NewPlatform("second", 32, 24)
		Expect(err).To(MatchError(ContainSubstring("already owns SDL")))
		Expect(second).To(BeNil())
		Expect(first.Present()).To(Succeed())

		Expect(first.Close()).To(Succeed())
		second, err = NewPlatform("second", 32, 24)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(second.Close)
		Expect(first.Close()).To(Succeed())
		Expect(second.Present()).To(Succeed())
	})
})
