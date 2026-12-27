package window

import (
	"errors"
	"sync"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Shortcut scope lifetime", func() {
	var app Application
	var a *application
	var f *lifecycleFixture
	BeforeEach(func() {
		f = &lifecycleFixture{wakeErr: errors.New("test wake failed")}
		f.onThread.Store(true)
		a = newApplication(f.open, f.wake, f.onThread.Load)
		app.active.Store(a)
	})
	It("shares only the application registry and stops access on successful quit", func() {
		Expect(app.ShortcutRegistry()).To(BeNil())
		var first, second *Handle
		Expect(a.run(func() error {
			registry := app.ShortcutRegistry()
			Expect(registry).NotTo(BeNil())
			first = f.openWindow(a, false)
			second = f.openWindow(a, false)
			for _, w := range []*Handle{first, second} {
				Expect(w.core.Load().appCommands).To(BeIdenticalTo(registry))
				Expect(w.ShortcutRegistry("", false)).To(BeIdenticalTo(&w.core.Load().commands))
				Expect(w.ShortcutRegistry("root", false)).To(BeNil())
				Expect(w.ShortcutRegistry("root", true)).NotTo(BeIdenticalTo(registry))
			}
			Expect(first.ShortcutRegistry("root", false)).NotTo(BeIdenticalTo(second.ShortcutRegistry("root", false)))
			return nil
		}, func() error {
			Expect(first.Close()).To(Succeed())
			Expect(first.ShortcutRegistry("root", true)).To(BeNil())
			f.failWake.Store(true)
			Expect(app.Quit()).To(MatchError(f.wakeErr))
			Expect(app.ShortcutRegistry()).NotTo(BeNil())
			Expect(second.ShortcutRegistry("root", false)).NotTo(BeNil())
			f.failWake.Store(false)
			Expect(app.Quit()).To(Succeed())
			Expect(app.ShortcutRegistry()).To(BeNil())
			Expect(second.ShortcutRegistry("", false)).To(BeNil())
			return nil
		})).To(Succeed())
		Expect(app.ShortcutRegistry()).To(BeNil())
	})
	It("rejects execution when an application predicate quits with two windows open", func() {
		var recipient *Handle
		checks := 0
		Expect(a.run(func() error {
			f.openWindow(a, false)
			recipient = f.openWindow(a, false)
			return app.ShortcutRegistry().Register(shortcut.Command{
				ID: "find", Shortcut: "F3",
				Enabled: func() bool {
					checks++
					Expect(app.Quit()).To(Succeed())
					return true
				},
				Execute: func() { Fail("application quit before execution") },
			}, false)
		}, func() error {
			return a.dispatchWindow(recipient, func(core *window) error {
				return core.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "F3"}})
			})
		})).To(Succeed())
		Expect(checks).To(Equal(1))
	})

	It("publishes one registry per ID during concurrent registration before the tree exists", func() {
		var failed *Handle
		buildErr := errors.New("builder failed")
		Expect(a.run(func() error {
			_, err := a.newWindow(applicationWindowOptions{}, func(h *Handle) (ui.Element, error) {
				failed = h
				var group sync.WaitGroup
				var scopes [32]*shortcut.Registry
				for i := range scopes {
					group.Go(func() { scopes[i] = h.ShortcutRegistry("future", true) })
				}
				group.Wait()
				Expect(scopes[0]).NotTo(BeNil())
				for _, scope := range scopes {
					Expect(scope).To(BeIdenticalTo(scopes[0]))
				}
				Expect(h.ShortcutRegistry("other", true)).NotTo(BeIdenticalTo(scopes[0]))
				return nil, buildErr
			})
			Expect(err).To(MatchError(buildErr))
			Expect(failed.ShortcutRegistry("future", true)).To(BeNil())
			return nil
		}, func() error { return errors.New("unexpected dispatch") })).To(Succeed())
	})
})
