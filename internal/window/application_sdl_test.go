package window

import (
	"runtime"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Application SDL adapter", func() {
	It("routes interleaved target events, closes one window, and stops on global quit", func() {
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		GinkgoT().Setenv("SDL_RENDER_DRIVER", "software")
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		var app *Application
		var first, second *Handle
		var moves []string
		build := func(title string, check func()) func(*Handle, string, error) (ui.Element, error) {
			return func(_ *Handle, backend string, fallback error) (ui.Element, error) {
				Expect(backend).To(Equal("renderer"))
				Expect(fallback).NotTo(HaveOccurred())
				return &testElement{id: "root", event: func(_ *ui.EventContext, event ui.Event) bool {
					if event.Type == ui.EventPointerMove {
						moves = append(moves, title)
						check()
					}
					return true
				}}, nil
			}
		}
		Expect(RunApp(func(a *Application) error {
			app = a
			options := WindowOptions{Width: 96, Height: 64, Backend: "renderer", Title: "first"}
			var err error
			first, err = a.NewWindow(options, build("first", func() {}))
			Expect(err).NotTo(HaveOccurred())
			options.Title = "second"
			second, err = a.NewWindow(options, build("second", func() {
				if len(moves) == 3 {
					Expect(first.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
				}
			}))
			Expect(err).NotTo(HaveOccurred())
			wrongThread := make(chan error, 1)
			go func() {
				_, err := a.NewWindow(options, build("wrong thread", func() {}))
				wrongThread <- err
			}()
			Expect(<-wrongThread).To(MatchError(ContainSubstring("UI thread")))

			ids := make(map[string]sdl.WindowID)
			for _, w := range sdl.GetWindows() {
				ids[sdl.GetWindowTitle(w)] = sdl.GetWindowID(w)
			}
			Expect(ids).To(HaveLen(2))
			// SDL could have queued startup motion; send only our own events.
			sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
			pushSDLApplicationMotion(ids["first"])
			var unhandled sdl.Event
			(*sdl.CommonEvent)(unsafe.Pointer(&unhandled)).Type = sdl.EventKeymapChanged
			Expect(sdl.PushEvent(&unhandled)).To(BeTrue())
			pushSDLApplicationMotion(ids["second"])
			var closeEvent sdl.Event
			*(*sdl.WindowEvent)(unsafe.Pointer(&closeEvent)) = sdl.WindowEvent{
				Type: sdl.EventWindowCloseRequested, WindowID: ids["first"],
			}
			Expect(sdl.PushEvent(&closeEvent)).To(BeTrue())
			pushSDLApplicationMotion(ids["first"])
			pushSDLApplicationMotion(ids["second"])
			var quit sdl.Event
			(*sdl.CommonEvent)(unsafe.Pointer(&quit)).Type = sdl.EventQuit
			Expect(sdl.PushEvent(&quit)).To(BeTrue())
			pushSDLApplicationMotion(ids["second"])
			return nil
		})).To(Succeed())
		Expect(moves).To(Equal([]string{"first", "second", "second"}))
		Expect(first.core.Load()).To(BeNil())
		Expect(second.core.Load()).To(BeNil())
		Expect(app.active.Load()).To(BeNil())
		Expect(app.Quit()).To(Succeed())
		Expect(sdl.GetCurrentVideoDriver()).To(BeEmpty())
	})
})

func pushSDLApplicationMotion(id sdl.WindowID) {
	GinkgoHelper()
	var raw sdl.Event
	*(*sdl.MouseMotionEvent)(unsafe.Pointer(&raw)) = sdl.MouseMotionEvent{
		Type: sdl.EventMouseMotion, WindowID: id, X: 10, Y: 10,
	}
	Expect(sdl.PushEvent(&raw)).To(BeTrue())
}
