package window

import (
	"errors"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Close requests", func() {
	It("defers a startup request, coalesces repeats and allows ordinary work", func() {
		p := &fakePlatform{size: testViewport}
		var request *CloseRequest
		calls, posts := 0, 0
		err := runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			h.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				calls++
				request = r
				Expect(r.Source).To(Equal(CloseExplicit))
				Expect(h.RequestClose()).To(Succeed())
				return CloseDefer
			})
			Expect(h.RequestClose()).To(Succeed())
			Expect(h.RequestClose()).To(Succeed())
			for range 256 {
				Expect(h.Post(func() error {
					posts++
					if posts == 1 {
						done := make(chan error, 1)
						go func() { done <- request.Resolve(true) }()
						Expect(<-done).To(Succeed())
						Expect(request.Resolve(false)).To(MatchError(ErrCloseRequestExpired))
					}
					return nil
				})).To(Succeed())
			}
			return ui.NewColumn("root"), nil
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(1))
		Expect(posts).To(Equal(256))
		Expect(request.Resolve(true)).To(MatchError(ErrCloseRequestExpired))
	})
	It("retries failed wakes without losing a decision", func() {
		p := &fakePlatform{}
		core := newWindowCore(p)
		h := &Handle{}
		h.core.Store(core)
		var pending *CloseRequest
		h.OnCloseRequest(func(r *CloseRequest) CloseDecision { pending = r; return CloseDefer })
		failure := errors.New("wake failed")
		p.wakeErr = failure
		Expect(h.RequestClose()).To(MatchError(failure))
		p.wakeErr = nil
		Expect(h.RequestClose()).To(Succeed())
		Expect(core.mailbox.Drain()).To(BeFalse())
		p.wakeErr = failure
		Expect(pending.Resolve(false)).To(MatchError(failure))
		p.wakeErr = nil
		Expect(pending.Resolve(false)).To(Succeed())
		Expect(core.mailbox.Drain()).To(BeFalse())
		Expect(h.Close()).To(Succeed())
		Expect(h.RequestClose()).To(MatchError(mailbox.ErrClosed))
	})
	It("distinguishes native close and Quit and honors a veto", func() {
		p := &fakePlatform{size: testViewport, events: []sdl3.EventResult{{Event: ui.Event{Type: ui.EventQuit}}, {NativeQuit: true, Event: ui.Event{Type: ui.EventQuit}}}}
		var sources []CloseSource
		Expect(runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			h.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				sources = append(sources, r.Source)
				if len(sources) == 1 {
					return CloseVeto
				}
				return CloseAccept
			})
			return ui.NewColumn("root"), nil
		})).To(Succeed())
		Expect(sources).To(Equal([]CloseSource{CloseNative, CloseQuit}))
	})
	It("keeps an accepted primary open on veto and ignores a cancelled queued reply", func() {
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher = d
		var a, b *Handle
		var old *CloseRequest
		votes := 0
		f.source.idle = func() (applicationEvent, error) {
			Expect(old.Resolve(false)).To(MatchError(ErrCloseRequestExpired))
			Expect(f.platforms[0].closed).To(BeZero())
			Expect(f.platforms[1].closed).To(BeZero())
			Expect(b.Post(func() error { return d.app.Quit() })).To(Succeed())
			event, ok := f.source.poll()
			Expect(ok).To(BeTrue())
			return event, nil
		}
		Expect(d.run(func() error {
			a = f.openWindow(true, nil)
			b = f.openWindow(false, nil)
			a.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				votes++
				if votes == 1 {
					old = r
					Expect(r.Resolve(false)).To(Succeed())
					return CloseDefer
				}
				return CloseAccept
			})
			b.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				if votes == 1 {
					return CloseVeto
				}
				return CloseDefer
			})
			f.source.push(applicationEvent{quit: true}, applicationEvent{quit: true})
			return nil
		})).To(Succeed())
		Expect(votes).To(Equal(2))
	})
	It("discards later work when the last deferred window approves Quit", func() {
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher = d
		Expect(d.run(func() error {
			first := f.openWindow(true, nil)
			second := f.openWindow(false, nil)
			first.OnCloseRequest(func(*CloseRequest) CloseDecision { return CloseAccept })
			second.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				Expect(r.Resolve(true)).To(Succeed())
				Expect(second.Post(func() error { Fail("ran after group acceptance"); return nil })).To(Succeed())
				return CloseDefer
			})
			f.source.push(applicationEvent{quit: true})
			return nil
		})).To(Succeed())
		for _, p := range f.platforms {
			Expect(p.closed).To(Equal(1))
		}
	})
	It("expires deferred answers after a terminal draw failure", func() {
		failure := errors.New("paint failed")
		p := &fakePlatform{size: testViewport, drawErr: failure}
		var saved *CloseRequest
		err := runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			h.OnCloseRequest(func(r *CloseRequest) CloseDecision { saved = r; return CloseDefer })
			return ui.NewColumn("root"), h.RequestClose()
		})
		Expect(err).To(MatchError(failure))
		Expect(saved).NotTo(BeNil())
		Expect(saved.Resolve(true)).To(MatchError(ErrCloseRequestExpired))
	})
	DescribeTable("does not reuse a stale queue position", func(staleReply bool) {
		p := &fakePlatform{size: testViewport}
		saved := false
		calls := 0
		err := runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			h.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				calls++
				if calls == 1 {
					if staleReply {
						Expect(r.Resolve(true)).To(Succeed())
					}
					return CloseVeto
				}
				if staleReply {
					Expect(h.Post(func() error { saved = true; return nil })).To(Succeed())
					Expect(r.Resolve(true)).To(Succeed())
					return CloseDefer
				}
				return CloseAccept
			})
			p.quit()
			if staleReply {
				p.quit()
			} else {
				Expect(h.RequestClose()).To(Succeed())
				// Between the native veto and the old wake, a fresh request follows a save.
				p.events = append(p.events[:1], sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown}}, p.events[1])
			}
			return &testElement{id: "root", event: func(_ *ui.EventContext, event ui.Event) bool {
				if event.Type == ui.EventPointerDown {
					Expect(h.Post(func() error { saved = true; return nil })).To(Succeed())
					Expect(h.RequestClose()).To(Succeed())
				}
				return true
			}}, nil
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(2))
		Expect(saved).To(BeTrue())
	}, Entry("after an early reply", true), Entry("after a superseded request", false))
	It("retains a veto even when another voter closes the vetoing window", func() {
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher = d
		continued := false
		Expect(d.run(func() error {
			a, b := f.openWindow(false, nil), f.openWindow(false, nil)
			a.OnCloseRequest(func(*CloseRequest) CloseDecision { return CloseVeto })
			b.OnCloseRequest(func(*CloseRequest) CloseDecision {
				Expect(a.Close()).To(Succeed())
				Expect(b.Post(func() error { continued = true; return b.Close() })).To(Succeed())
				return CloseAccept
			})
			f.source.push(applicationEvent{quit: true})
			return nil
		})).To(Succeed())
		Expect(continued).To(BeTrue())
	})
	It("reuses a local deferral, cancels all votes on veto and permits a fresh Quit", func() {
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher = d
		var a, b *Handle
		var local, other *CloseRequest
		calls, waits := 0, 0
		f.source.idle = func() (applicationEvent, error) {
			waits++
			switch waits {
			case 1:
				Expect(calls).To(Equal(2))
				Expect(a.Post(func() error {
					_, err := d.app.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) { Fail("opened during quit"); return nil, nil })
					Expect(err).To(HaveOccurred())
					return other.Resolve(false)
				})).To(Succeed())
			case 2:
				Expect(local.Resolve(true)).To(MatchError(ErrCloseRequestExpired))
				Expect(a.Post(func() error { f.openWindow(false, nil); return nil })).To(Succeed())
			case 3:
				for _, p := range f.platforms {
					Expect(p.closed).To(BeZero())
				}
				return applicationEvent{quit: true}, nil
			default:
				Fail("quit did not finish")
			}
			event, ok := f.source.poll()
			Expect(ok).To(BeTrue())
			return event, nil
		}
		Expect(d.run(func() error {
			a = f.openWindow(true, nil)
			b = f.openWindow(false, nil)
			a.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				calls++
				if local != nil {
					return CloseAccept
				}
				local = r
				Expect(r.Source).To(Equal(CloseNative))
				return CloseDefer
			})
			b.OnCloseRequest(func(r *CloseRequest) CloseDecision {
				calls++
				if other != nil {
					return CloseAccept
				}
				other = r
				Expect(r.Source).To(Equal(CloseQuit))
				return CloseDefer
			})
			f.source.push(applicationEvent{close: true, target: f.platforms[0]}, applicationEvent{quit: true}, applicationEvent{quit: true})
			return nil
		})).To(Succeed())
		Expect(calls).To(Equal(4))
		Expect(f.platforms).To(HaveLen(3))
		for _, p := range f.platforms {
			Expect(p.closed).To(Equal(1))
		}
	})
})
