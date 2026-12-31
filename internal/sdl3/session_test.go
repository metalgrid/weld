package sdl3

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func withSDLSession(run func(*Session)) func() {
	return func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		session, err := OpenSession()
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(session.Close()).To(Succeed()) }()
		run(session)
	}
}

var _ = Describe("SDL session ownership", func() {
	DescribeTable("keeps the surviving window and its caches usable after failure and close",
		func(closeFirst bool) {
			withSDLSession(func(session *Session) {
				count := ttf.WasInit()
				first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
				Expect(err).NotTo(HaveOccurred())
				path := filepath.Join(GinkgoT().TempDir(), "image.png")
				file, err := os.Create(path)
				Expect(err).NotTo(HaveOccurred())
				Expect(png.Encode(file, image.NewRGBA(image.Rect(0, 0, 12, 12)))).To(Succeed())
				Expect(file.Close()).To(Succeed())
				commands := []ui.PaintCommand{
					{Type: ui.PaintNineTile, Rect: ui.Rect{Width: 32, Height: 24}, NineTile: &ui.NineTile{Path: path, Slice: ui.Edges{Left: 3, Right: 3, Top: 3, Bottom: 3}}},
					{Type: ui.PaintText, Text: "cached", FontSize: 16, Color: ui.Color{A: 255}},
				}
				Expect(first.Render(commands)).To(Succeed())
				Expect(first.Present()).To(Succeed())

				Expect(sdl.SetHintWithPriority(sdl.HintRenderDriver, "weld-no-renderer", sdl.HintOverride)).To(BeTrue())
				failed, err := session.NewPlatform("failed second renderer", 64, 48, BackendRenderer)
				Expect(sdl.ResetHint(sdl.HintRenderDriver)).To(BeTrue())
				Expect(err).To(MatchError(ContainSubstring("create window and renderer")))
				Expect(failed).To(BeNil())
				Expect(sdl.GetWindows()).To(ConsistOf(first.window))
				Expect(ttf.WasInit()).To(Equal(count + 1))
				Expect(first.Render(commands)).To(Succeed())
				Expect(first.Present()).To(Succeed())

				second, err := session.NewPlatform("second", 80, 60, BackendAuto)
				Expect(err).NotTo(HaveOccurred())
				Expect(second.Backend()).To(Equal(BackendRenderer))
				Expect(second.FallbackReason()).To(HaveOccurred())
				Expect(second.windowID).NotTo(Equal(first.windowID))
				Expect(sdl.GetWindows()).To(ConsistOf(first.window, second.window))
				Expect(second.Render(commands)).To(Succeed())
				Expect(second.Present()).To(Succeed())
				Expect(first.images[path]).NotTo(BeIdenticalTo(second.images[path]))

				for _, backend := range []Backend{BackendRenderer, BackendAuto, BackendGPU, "unknown"} {
					failed, err := session.NewPlatform("failed", 1<<30, 48, backend)
					Expect(err).To(HaveOccurred())
					Expect(failed).To(BeNil())
					Expect(sdl.GetWindows()).To(ConsistOf(first.window, second.window))
					Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
				}

				closing, survivor := second, first
				if closeFirst {
					closing, survivor = first, second
				}
				font := survivor.text.fonts[fontKey{size: 16}]
				texture := survivor.images[path]
				Expect(os.Remove(path)).To(Succeed(), "the next render must use the existing texture")
				Expect(closing.Close()).To(Succeed())
				Expect(closing.Close()).To(Succeed())
				Expect(sdl.GetWindows()).To(ConsistOf(survivor.window))
				Expect(ttf.WasInit()).To(Equal(count + 1))
				Expect(survivor.Render(commands)).To(Succeed())
				Expect(survivor.Present()).To(Succeed())
				Expect(survivor.text.fonts[fontKey{size: 16}]).To(BeIdenticalTo(font))
				Expect(survivor.images[path]).To(BeIdenticalTo(texture))

				Expect(survivor.Close()).To(Succeed())
				Expect(sdl.GetWindows()).To(BeEmpty())
				Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
				reopened, err := session.NewPlatform("reopened", 64, 48, BackendRenderer)
				Expect(err).NotTo(HaveOccurred())
				Expect(reopened.Present()).To(Succeed())
				Expect(session.Close()).To(Succeed())
				Expect(reopened.Present()).To(MatchError("sdl3: Platform is closed"))
				Expect(ttf.WasInit()).To(Equal(count))
			})()
		},
		Entry("first window closes first", true),
		Entry("second window closes first", false),
	)

	It("holds one lazy SDL_ttf reference across all windows and returns it at shutdown", withSDLSession(func(session *Session) {
		baseline := ttf.WasInit()
		Expect(ttf.Init()).To(BeTrue(), "an independent client already has a reference")
		defer ttf.Quit()
		first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		second, err := session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		Expect(ttf.WasInit()).To(Equal(baseline+1), "opening windows does not need SDL_ttf yet")
		for _, p := range []*Platform{first, second} {
			Expect(p.MeasureText("session text", "", 16)).Error().NotTo(HaveOccurred())
		}
		Expect(ttf.WasInit()).To(Equal(baseline+2), "both renderers borrow the same reference")
		Expect(first.Close()).To(Succeed())
		Expect(second.Close()).To(Succeed())
		Expect(ttf.WasInit()).To(Equal(baseline+2), "the session still owns the reference with no windows")
		reopened, err := session.NewPlatform("reopened", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		Expect(reopened.MeasureText("reopened", "", 16)).Error().NotTo(HaveOccurred())
		Expect(ttf.WasInit()).To(Equal(baseline + 2))
		Expect(session.Close()).To(Succeed())
		Expect(ttf.WasInit()).To(Equal(baseline+1), "the independent reference remains")
	}))

	It("keeps exclusive ownership even when empty and releases it on session close", withSDLSession(func(session *Session) {
		attempt := make(chan error, 1)
		go func() {
			other, err := OpenSession()
			if other != nil {
				_ = other.Close()
			}
			attempt <- err
		}()
		Expect(<-attempt).To(MatchError(ContainSubstring("already owns SDL")))
		standalone, err := NewPlatform("not a session child", 64, 48)
		Expect(err).To(MatchError(ContainSubstring("already owns SDL")))
		Expect(standalone).To(BeNil())

		Expect(session.Close()).To(Succeed())
		for range 8 {
			next, err := OpenSession()
			Expect(err).NotTo(HaveOccurred())
			p, err := next.NewPlatform("next session", 64, 48, BackendRenderer)
			Expect(err).NotTo(HaveOccurred())
			Expect(session.Close()).To(Succeed())
			Expect(p.Present()).To(Succeed())
			Expect(next.Close()).To(Succeed())
			Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())
		}
		p, err := session.NewPlatform("closed", 64, 48, BackendRenderer)
		Expect(err).To(MatchError(ContainSubstring("Session is closed")))
		Expect(p).To(BeNil())
	}))

	It("leaves quit-on-last-window policy to the shared session caller", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		const hint = sdl.HintQuitOnLastWindowClose
		GinkgoT().Setenv(hint, "1")
		Expect(sdl.GetHint(hint)).To(Equal("1"), "SDL must see the environment baseline")
		withSDLSession(func(_ *Session) {
			Expect(sdl.GetHint(hint)).To(Equal("0"))
		})()

		Expect(sdl.GetHint(hint)).To(Equal("1"), "shared shutdown must clear the override")
		standalone, err := NewPlatform("standalone", 64, 48)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(standalone.Close()).To(Succeed()) }()
		Expect(sdl.GetHint(hint)).To(Equal("1"))
	})

	It("suppresses automatic global quit only for an opted-in standalone session", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		const hint = sdl.HintQuitOnLastWindowClose
		GinkgoT().Setenv(hint, "1")
		Expect(sdl.GetHint(hint)).To(Equal("1"), "SDL must see the environment baseline")

		p, err := NewPlatformWithOptions(PlatformOptions{
			Title: "intercept close", Width: 64, Height: 48, Backend: BackendRenderer,
			InterceptNativeClose: true,
		})
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		Expect(sdl.GetHint(hint)).To(Equal("0"))

		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		pushSessionWindowEvent(sdl.EventWindowCloseRequested, p.windowID)
		pushSessionGlobalEvent(sdl.EventQuit)
		for _, nativeQuit := range []bool{false, true} {
			event, ok := p.PollEventResult()
			Expect(ok).To(BeTrue())
			Expect(event).To(Equal(EventResult{Event: ui.Event{Type: ui.EventQuit}, NativeQuit: nativeQuit}))
		}

		Expect(p.Close()).To(Succeed())
		Expect(sdl.GetHint(hint)).To(Equal("1"), "standalone shutdown must clear the override")
	})

	It("closes all windows and releases the session even when text input cleanup fails", withSDLSession(func(session *Session) {
		baseline := ttf.WasInit()
		first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		second, err := session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		Expect(second.MeasureText("session text", "", 16)).Error().NotTo(HaveOccurred())
		for _, p := range []*Platform{first, second} {
			p.windowFocused = true
			Expect(p.SetTextInput(ui.TextInputIntent{Owner: "field", Mode: ui.TextInputText})).To(Succeed())
		}
		clearErr := errors.New("test: clear composition failed")
		stopErr := errors.New("test: stop text input failed")
		first.textInput.clear = func() error { return clearErr }
		second.textInput.stop = func() error { return stopErr }

		closeErr := session.Close()
		Expect(closeErr).To(MatchError(clearErr))
		Expect(closeErr).To(MatchError(stopErr))
		for _, p := range []*Platform{first, second} {
			Expect(p.Present()).To(MatchError("sdl3: Platform is closed"))
			Expect(p.Wake()).To(MatchError("sdl3: Platform is closed"))
		}
		Expect(ttf.WasInit()).To(Equal(baseline))
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())
		withSDLSession(func(_ *Session) {})()
	}))

	It("releases the process lock when video initialization fails", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		Expect(sdl.SetHintWithPriority(sdl.HintVideoDriver, "weld-no-video", sdl.HintOverride)).To(BeTrue())
		failed, err := OpenSession()
		Expect(err).To(MatchError(ContainSubstring("initialize video")))
		Expect(failed).To(BeNil())
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())
		withSDLSession(func(_ *Session) {
			Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
		})()
	})

	It("does not discard a sibling's queued text events when a window closes", withSDLSession(func(session *Session) {
		first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		second, err := session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		for _, p := range []*Platform{first, second} {
			p.windowFocused = true
			Expect(p.SetTextInput(ui.TextInputIntent{Owner: "field", Mode: ui.TextInputText})).To(Succeed())
		}
		sdl.FlushEvents(sdl.EventTextEditing, sdl.EventTextInput)
		for _, typ := range []sdl.EventType{sdl.EventTextEditing, sdl.EventTextInput} {
			for _, id := range []sdl.WindowID{first.windowID, second.windowID} {
				var raw sdl.Event
				e := (*rawTextEvent)(unsafe.Pointer(&raw))
				e.Type, e.windowID = typ, id
				Expect(sdl.PushEvent(&raw)).To(BeTrue())
			}
		}
		Expect(first.Close()).To(Succeed())
		Expect(sdl.TextInputActive(second.window)).To(BeTrue())
		var raw [4]sdl.Event
		Expect(sdl.PeepEvents(&raw[0], int32(len(raw)), sdl.GetEvent, sdl.EventTextEditing, sdl.EventTextInput)).To(Equal(int32(2)))
		Expect(raw[0].Type()).To(Equal(sdl.EventTextEditing))
		Expect(raw[0].Edit().WindowID).To(Equal(second.windowID))
		Expect(raw[1].Type()).To(Equal(sdl.EventTextInput))
		Expect(raw[1].Text().WindowID).To(Equal(second.windowID))
	}))

	It("coalesces wakes across windows and rejects stale producers through teardown", withSDLSession(func(session *Session) {
		first, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		second, err := session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		Expect(first.Wake()).To(Succeed())
		Expect(second.Wake()).To(Succeed())
		Expect(session.Wake()).To(Succeed())
		result, ok := first.PollEventResult()
		Expect(result).To(BeZero())
		Expect(ok).To(BeFalse(), "a shared child must not remove raw events")
		_, err = first.WaitEvent()
		Expect(err).To(MatchError(ContainSubstring("cannot consume the session event queue")))
		_, ok, err = first.WaitEventTimeout(0)
		Expect(ok).To(BeFalse())
		Expect(err).To(MatchError(ContainSubstring("cannot consume the session event queue")))
		var events [2]sdl.Event
		Expect(sdl.PeepEvents(&events[0], 2, sdl.GetEvent, sdl.EventUser, sdl.EventLast)).To(Equal(int32(1)))

		const producers = 8
		var wg sync.WaitGroup
		ready := make(chan struct{}, producers)
		results := make(chan error, producers)
		for i := range producers {
			wake := []func() error{first.Wake, second.Wake, session.Wake}[i%3]
			wg.Go(func() {
				ready <- struct{}{}
				for {
					if err := wake(); err != nil {
						results <- err
						return
					}
					runtime.Gosched()
				}
			})
		}
		for range producers {
			<-ready
		}
		firstClose := first.Close()
		staleWake := first.Wake()
		siblingWake := second.Wake()
		closeErr := session.Close()
		wg.Wait()
		close(results)
		Expect(firstClose).To(Succeed())
		Expect(staleWake).To(MatchError("sdl3: Platform is closed"))
		Expect(siblingWake).To(Succeed())
		Expect(closeErr).To(Succeed())
		for err := range results {
			Expect(err).To(MatchError(ContainSubstring("is closed")))
		}

		next, err := OpenSession()
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(next.Close()).To(Succeed()) }()
		Expect(first.Wake()).To(MatchError(ContainSubstring("Platform is closed")))
		Expect(second.Wake()).To(MatchError(ContainSubstring("Platform is closed")))
		Expect(session.Wake()).To(MatchError(ContainSubstring("Session is closed")))
		Expect(sdl.HasEvents(sdl.EventUser, sdl.EventLast)).To(BeFalse())
		Expect(next.Wake()).To(Succeed())
		Expect(sdl.HasEvents(sdl.EventUser, sdl.EventLast)).To(BeTrue())
	}))
})
