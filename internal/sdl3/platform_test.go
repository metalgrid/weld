package sdl3

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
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

	DescribeTable("creates a visible window with the requested style",
		func(style WindowStyle, want sdl.WindowFlags) {
			p, err := NewPlatformWithOptions(PlatformOptions{
				Title: "window style", Width: 320, Height: 240, Backend: BackendRenderer, Style: style,
			})
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(p.Close)

			const styleFlags = sdl.WindowHidden | sdl.WindowResizable | sdl.WindowBorderless | sdl.WindowFullscreen
			Expect(sdl.GetWindowFlags(p.window) & styleFlags).To(Equal(want))
			Expect(p.Fullscreen()).To(Equal(style.Fullscreen))
		},
		Entry("decorated and resizable by default", WindowStyle{}, sdl.WindowResizable),
		Entry("frameless but resizable", WindowStyle{Frameless: true}, sdl.WindowBorderless|sdl.WindowResizable),
		Entry("decorated and fixed-size", WindowStyle{FixedSize: true}, sdl.WindowFlags(0)),
		Entry("desktop fullscreen at startup", WindowStyle{Fullscreen: true}, sdl.WindowFullscreen|sdl.WindowResizable),
		Entry("desktop fullscreen after applying bounds", WindowStyle{Fullscreen: true, MinWidth: 160}, sdl.WindowFullscreen|sdl.WindowResizable),
	)

	It("keeps the window style and logical client bounds on renderer fallback", withSDLSession(func(session *Session) {
		p, err := session.NewPlatformWithOptions(PlatformOptions{
			Title: "bounded fallback", Width: 320, Height: 240, Backend: BackendAuto,
			Style: WindowStyle{Frameless: true, MinHeight: 180, MaxWidth: 480},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Backend()).To(Equal(BackendRenderer))
		Expect(p.FallbackReason()).To(HaveOccurred())
		const styleFlags = sdl.WindowHidden | sdl.WindowResizable | sdl.WindowBorderless
		Expect(sdl.GetWindowFlags(p.window) & styleFlags).To(Equal(sdl.WindowResizable | sdl.WindowBorderless))

		var width, height int32
		Expect(sdl.GetWindowMinimumSize(p.window, &width, &height)).To(BeTrue())
		Expect(width).To(BeZero())
		Expect(height).To(Equal(int32(180)))
		Expect(sdl.GetWindowMaximumSize(p.window, &width, &height)).To(BeTrue())
		Expect(width).To(Equal(int32(480)))
		Expect(height).To(BeZero())
	}))

	It("requests desktop fullscreen and reports the native state", func() {
		p, err := NewPlatform("fullscreen changes", 320, 240)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)

		Expect(p.Fullscreen()).To(BeFalse())
		Expect(p.SetFullscreen(true)).To(Succeed())
		Expect(p.Fullscreen()).To(BeTrue()) // The dummy driver applies requests immediately.
		Expect(sdl.GetWindowFullscreenMode(p.window)).To(BeNil())
		// SDL can change state independently of the adapter's last request.
		Expect(sdl.SetWindowFullscreen(p.window, false)).To(BeTrue())
		Expect(p.Fullscreen()).To(BeFalse())
		Expect(p.SetFullscreen(true)).To(Succeed())
		Expect(p.SetFullscreen(false)).To(Succeed())
		Expect(p.Fullscreen()).To(BeFalse())

		Expect(p.Close()).To(Succeed())
		Expect(p.Fullscreen()).To(BeFalse())
		Expect(p.SetFullscreen(true)).To(MatchError("sdl3: Platform is closed"))
	})

	It("returns a logical frame viewport only while the window is drawable", func() {
		p, err := NewPlatform("frame size", 320, 240)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)

		want := ui.Size{Width: 320, Height: 240}
		Expect(p.FrameSize()).To(Equal(want))

		Expect(sdl.HideWindow(p.window)).To(BeTrue())
		Expect(p.WindowSize()).To(Equal(want))
		Expect(p.FrameSize()).To(Equal(ui.Size{}))

		Expect(sdl.ShowWindow(p.window)).To(BeTrue())
		Expect(p.FrameSize()).To(Equal(want))
	})

	It("refuses window and frame sizes after shutdown", func() {
		p, err := NewPlatform("closed", 32, 24)
		Expect(err).NotTo(HaveOccurred())
		Expect(p.Close()).To(Succeed())

		for _, query := range []func() (ui.Size, error){p.WindowSize, p.FrameSize} {
			size, err := query()
			Expect(err).To(MatchError("sdl3: Platform is closed"))
			Expect(size).To(BeZero())
		}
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
