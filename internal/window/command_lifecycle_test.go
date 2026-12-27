package window

import (
	"errors"
	"strconv"
	"sync"

	"github.com/metalgrid/weld/internal/mailbox"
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
				Expect(w.ShortcutRegistry("")).To(BeIdenticalTo(&w.core.Load().commands))
				Expect(w.ShortcutRegistry("root")).To(BeNil())
				Expect(w.MutateShortcuts("root", true, func(r *shortcut.Registry) error {
					return r.Bind("F8", func() {}, false)
				})).To(Succeed())
				Expect(w.ShortcutRegistry("root")).NotTo(BeIdenticalTo(registry))
			}
			Expect(first.ShortcutRegistry("root")).NotTo(BeIdenticalTo(second.ShortcutRegistry("root")))
			return nil
		}, func() error {
			Expect(first.Close()).To(Succeed())
			Expect(first.MutateShortcuts("root", true, nil)).To(MatchError(mailbox.ErrClosed))
			f.failWake.Store(true)
			Expect(app.Quit()).To(MatchError(f.wakeErr))
			Expect(app.ShortcutRegistry()).NotTo(BeNil())
			Expect(second.ShortcutRegistry("root")).NotTo(BeNil())
			f.failWake.Store(false)
			Expect(app.Quit()).To(Succeed())
			Expect(app.ShortcutRegistry()).To(BeNil())
			Expect(second.ShortcutRegistry("")).To(BeNil())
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

	It("does not retain registries for failed registrations on distinct focus IDs", func() {
		Expect(a.run(func() error {
			h := f.openWindow(a, false)
			for i := range 32 {
				id := ui.ID("future-" + strconv.Itoa(i))
				Expect(h.MutateShortcuts(id, true, func(r *shortcut.Registry) error {
					return r.Bind("F8", nil, false)
				})).To(MatchError(ContainSubstring("missing execute callback")))
				Expect(h.MutateShortcuts(id, true, func(r *shortcut.Registry) error {
					return r.Register(shortcut.Command{ID: "find", Shortcut: "Ctrl+", Execute: func() {}}, false)
				})).To(MatchError(ContainSubstring("empty token")))
			}
			Expect(h.core.Load().scopes).To(BeNil())
			return app.Quit()
		}, func() error { return errors.New("unexpected dispatch") })).To(Succeed())
	})

	It("prunes the registry only when its last named command or anonymous binding is gone", func() {
		Expect(a.run(func() error {
			h := f.openWindow(a, false)
			const id = "future"
			chord := shortcut.FromKey("F8", 0)
			bind := func(r *shortcut.Registry) error { return r.Bind("F8", func() {}, false) }
			unbind := func(r *shortcut.Registry) error { r.Unbind(chord); return nil }
			remove := func(r *shortcut.Registry) error { r.Remove("find"); return nil }
			Expect(h.MutateShortcuts(id, true, func(r *shortcut.Registry) error {
				return r.Register(shortcut.Command{ID: "find", Shortcut: "F8", Execute: func() {}}, false)
			})).To(Succeed())
			original := h.ShortcutRegistry(id)
			Expect(h.MutateShortcuts(id, false, unbind)).To(Succeed())
			Expect(h.ShortcutRegistry(id)).To(BeIdenticalTo(original))
			command, found := original.LookupID("find")
			Expect(found).To(BeTrue())
			Expect(command.Shortcut).To(BeEmpty())
			Expect(h.MutateShortcuts(id, true, bind)).To(Succeed())
			Expect(h.MutateShortcuts(id, false, remove)).To(Succeed())
			Expect(h.ShortcutRegistry(id)).To(BeIdenticalTo(original))
			_, found = original.Lookup(chord)
			Expect(found).To(BeTrue())
			Expect(h.MutateShortcuts(id, false, unbind)).To(Succeed())
			Expect(h.ShortcutRegistry(id)).To(BeNil())
			Expect(h.MutateShortcuts(id, false, func(r *shortcut.Registry) error {
				Expect(r).To(BeNil())
				return nil
			})).To(Succeed())
			Expect(h.ShortcutRegistry(id)).To(BeNil())

			Expect(h.MutateShortcuts(id, true, func(r *shortcut.Registry) error {
				return r.Register(shortcut.Command{ID: "find", Shortcut: "F8", Execute: func() {}}, false)
			})).To(Succeed())
			Expect(h.ShortcutRegistry(id)).NotTo(BeIdenticalTo(original))
			Expect(h.MutateShortcuts(id, false, remove)).To(Succeed())
			Expect(h.ShortcutRegistry(id)).To(BeNil())
			return app.Quit()
		}, func() error { return errors.New("unexpected dispatch") })).To(Succeed())
	})

	It("does not detach a concurrent registration while removing the last command", func() {
		Expect(a.run(func() error {
			h := f.openWindow(a, false)
			const id = "future"
			register := func(commandID string) error {
				return h.MutateShortcuts(id, true, func(r *shortcut.Registry) error {
					return r.Register(shortcut.Command{ID: commandID, Execute: func() {}}, false)
				})
			}
			remove := func(commandID string) error {
				return h.MutateShortcuts(id, false, func(r *shortcut.Registry) error {
					r.Remove(commandID)
					return nil
				})
			}
			for range 256 {
				Expect(register("old")).To(Succeed())
				start := make(chan struct{})
				var group sync.WaitGroup
				var registerErr, removeErr error
				group.Go(func() { <-start; registerErr = register("new") })
				group.Go(func() { <-start; removeErr = remove("old") })
				close(start)
				group.Wait()
				Expect(registerErr).NotTo(HaveOccurred())
				Expect(removeErr).NotTo(HaveOccurred())
				r := h.ShortcutRegistry(id)
				Expect(r).NotTo(BeNil())
				_, found := r.LookupID("new")
				Expect(found).To(BeTrue())
				Expect(r.LookupID("old")).To(BeZero())
				Expect(remove("new")).To(Succeed())
				Expect(h.ShortcutRegistry(id)).To(BeNil())
			}
			return app.Quit()
		}, func() error { return errors.New("unexpected dispatch") })).To(Succeed())
	})

	It("lets focused callbacks prune and recreate their scope without executing a stale registration", func() {
		root := &testElement{id: "root"}
		core, err := newWindow(&fakePlatform{size: testViewport, focus: true}, root)
		Expect(err).NotTo(HaveOccurred())
		h := new(Handle)
		h.core.Store(core)
		Expect(core.router.Focus(root.ID())).To(Succeed())

		snapshotChecks, executions := 0, 0
		executeReplacement := func() {
			executions++
			Expect(h.MutateShortcuts(root.ID(), false, func(r *shortcut.Registry) error {
				r.Unbind(shortcut.FromKey("F8", 0))
				return nil
			})).To(Succeed())
		}
		replaceDuringCheck := func() bool {
			snapshotChecks++
			Expect(h.MutateShortcuts(root.ID(), false, func(r *shortcut.Registry) error {
				r.Remove("find")
				return nil
			})).To(Succeed())
			Expect(h.ShortcutRegistry(root.ID())).To(BeNil())
			Expect(h.MutateShortcuts(root.ID(), true, func(r *shortcut.Registry) error {
				return r.Bind("F8", executeReplacement, false)
			})).To(Succeed())
			return true
		}
		Expect(h.MutateShortcuts(root.ID(), true, func(r *shortcut.Registry) error {
			return r.Register(shortcut.Command{
				ID: "find", Shortcut: "F8", Enabled: replaceDuringCheck,
				Execute: func() { Fail("stale registration executed") },
			}, false)
		})).To(Succeed())

		press := sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "F8"}}
		Expect(core.routeNative(press)).To(Succeed())
		Expect(snapshotChecks).To(Equal(1))
		Expect(executions).To(BeZero())
		Expect(core.routeNative(press)).To(Succeed())
		Expect(executions).To(Equal(1))
		Expect(h.ShortcutRegistry(root.ID())).To(BeNil())
	})

	It("publishes one registry per ID during concurrent registration before the tree exists", func() {
		var failed *Handle
		buildErr := errors.New("builder failed")
		Expect(a.run(func() error {
			_, err := a.newWindow(applicationWindowOptions{}, func(h *Handle) (ui.Element, error) {
				failed = h
				var group sync.WaitGroup
				var results [32]error
				for i := range results {
					group.Go(func() {
						results[i] = h.MutateShortcuts("future", true, func(r *shortcut.Registry) error {
							return r.Register(shortcut.Command{ID: strconv.Itoa(i), Execute: func() {}}, false)
						})
					})
				}
				group.Wait()
				future := h.ShortcutRegistry("future")
				Expect(future).NotTo(BeNil())
				for i, err := range results {
					Expect(err).NotTo(HaveOccurred())
					_, found := future.LookupID(strconv.Itoa(i))
					Expect(found).To(BeTrue())
				}
				return nil, buildErr
			})
			Expect(err).To(MatchError(buildErr))
			Expect(failed.ShortcutRegistry("future")).To(BeNil())
			Expect(failed.MutateShortcuts("future", true, nil)).To(MatchError(mailbox.ErrClosed))
			return nil
		}, func() error { return errors.New("unexpected dispatch") })).To(Succeed())
	})
})
