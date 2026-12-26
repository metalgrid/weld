package window

import (
	"errors"
	"sync"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type dispatcherSource struct {
	mu      sync.Mutex
	events  []applicationEvent
	wakes   int
	wakeErr error
	polls   int
	idle    func() (applicationEvent, error)
	timed   func(time.Duration) (applicationEvent, bool, error)
}

func (s *dispatcherSource) push(events ...applicationEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, events...)
}

func (s *dispatcherSource) wake() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wakes++
	if s.wakeErr != nil {
		return s.wakeErr
	}
	s.events = append(s.events, applicationEvent{result: sdl3.EventResult{Wake: true}})
	return nil
}

func (s *dispatcherSource) poll() (applicationEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.polls++
	if len(s.events) == 0 {
		return applicationEvent{}, false
	}
	event := s.events[0]
	s.events[0] = applicationEvent{}
	s.events = s.events[1:]
	return event, true
}

func (s *dispatcherSource) wait() (applicationEvent, error) {
	if s.idle == nil {
		return applicationEvent{}, errors.New("unexpected idle wait")
	}
	return s.idle()
}

func (s *dispatcherSource) waitTimeout(timeout time.Duration) (applicationEvent, bool, error) {
	if s.timed == nil {
		return applicationEvent{}, false, errors.New("unexpected timed wait")
	}
	return s.timed(timeout)
}

type dispatcherFixture struct {
	source     dispatcherSource
	dispatcher *applicationDispatcher
	platforms  []*lifecyclePlatform
	now        time.Time
}

func (f *dispatcherFixture) open(applicationWindowOptions) (applicationPlatform, error) {
	p := &lifecyclePlatform{
		fakePlatform: fakePlatform{size: testViewport},
		wake:         func() error { return errors.New("per-window wake must not be used by the dispatcher") },
	}
	f.platforms = append(f.platforms, p)
	return p, nil
}

func (f *dispatcherFixture) openWindow(primary bool, root *testElement) *Handle {
	if root == nil {
		root = &testElement{id: "root"}
	}
	h, err := f.dispatcher.app.newWindow(applicationWindowOptions{primary: primary}, func(*Handle) (ui.Element, error) {
		return root, nil
	})
	Expect(err).NotTo(HaveOccurred())
	return h
}

var _ = Describe("Application dispatcher", func() {
	var f *dispatcherFixture

	BeforeEach(func() {
		f = &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
	})

	It("presents once, blocks when clean, and routes the event returned by wait", func() {
		waits := 0
		f.source.idle = func() (applicationEvent, error) {
			waits++
			Expect(f.platforms[0].frames).To(Equal(waits))
			if waits == 1 {
				return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{Redraw: true}}, nil
			}
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error { f.openWindow(false, nil); return nil })).To(Succeed())
		Expect(waits).To(Equal(2))
		Expect(f.source.polls).To(Equal(2))
		Expect(f.platforms[0].closed).To(Equal(1))
	})

	DescribeTable("cleans up every window after a wait failure", func(timed bool) {
		cause := errors.New("test wait failed")
		var h *Handle
		f.source.idle = func() (applicationEvent, error) { return applicationEvent{}, cause }
		f.source.timed = func(time.Duration) (applicationEvent, bool, error) { return applicationEvent{}, false, cause }
		err := f.dispatcher.run(func() error {
			h = f.openWindow(false, nil)
			f.openWindow(false, nil)
			if timed {
				f.platforms[0].skips = 1
			}
			return nil
		})
		Expect(err).To(MatchError(cause))
		Expect(h.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		Expect(f.platforms[0].closed).To(Equal(1))
		Expect(f.platforms[1].closed).To(Equal(1))
	}, Entry("while idle", false), Entry("while retrying a frame", true))

	It("ignores late events and lets a callback close and replace the last ordinary window", func() {
		var old, replacement *Handle
		steps := 0
		f.source.idle = func() (applicationEvent, error) {
			steps++
			if steps == 1 {
				Expect(replacement).NotTo(BeNil())
				Expect(f.platforms[0].closed).To(Equal(1))
				f.source.push(applicationEvent{target: f.platforms[0], close: true})
				return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{Redraw: true}}, nil
			}
			Expect(f.platforms[0].frames).To(BeZero())
			Expect(f.platforms[1].frames).To(Equal(1))
			return applicationEvent{target: f.platforms[1], close: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			old = f.openWindow(false, nil)
			return old.Post(func() error {
				Expect(old.Close()).To(Succeed())
				Expect(f.platforms[0].closed).To(BeZero())
				replacement = f.openWindow(false, nil)
				return nil
			})
		})).To(Succeed())
		Expect(steps).To(Equal(2))
		Expect(f.dispatcher.app.windows).To(BeEmpty())
		Expect(f.dispatcher.app.targets).To(BeEmpty())
		Expect(f.dispatcher.app.live).To(BeEmpty())
	})

	DescribeTable("stops pending sibling work before exit", func(nativeQuit bool) {
		var sibling *Handle
		Expect(f.dispatcher.run(func() error {
			sibling = f.openWindow(false, nil)
			f.openWindow(true, nil)
			if nativeQuit {
				f.source.push(applicationEvent{quit: true})
			} else {
				f.source.push(applicationEvent{target: f.platforms[1], close: true})
			}
			return sibling.Post(func() error { Fail("sibling ran after application exit"); return nil })
		})).To(Succeed())
		Expect(sibling.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		for _, p := range f.platforms {
			Expect(p.frames).To(BeZero())
			Expect(p.closed).To(Equal(1))
		}
	}, Entry("on global quit", true), Entry("on native primary close", false))

	It("settles a close-only wake without running another callback or frame", func() {
		var h *Handle
		waits := 0
		f.source.idle = func() (applicationEvent, error) {
			waits++
			Expect(waits).To(Equal(1))
			closed := make(chan error, 1)
			go func() { closed <- h.Close() }()
			Expect(<-closed).To(Succeed())
			event, ok := f.source.poll()
			Expect(ok).To(BeTrue())
			return event, nil
		}
		Expect(f.dispatcher.run(func() error { h = f.openWindow(false, nil); return nil })).To(Succeed())
		Expect(waits).To(Equal(1))
		Expect(f.platforms[0].frames).To(Equal(1))
		Expect(f.platforms[0].closed).To(Equal(1))
	})

	It("stops an unstarted callback when a concurrent close arrives inside a turn", func() {
		Expect(f.dispatcher.run(func() error {
			h := f.openWindow(false, nil)
			Expect(h.Post(func() error {
				closed := make(chan error, 1)
				go func() { closed <- h.Close() }()
				Expect(<-closed).To(Succeed())
				Expect(f.platforms[0].closed).To(BeZero())
				return nil
			})).To(Succeed())
			return h.Post(func() error { Fail("canceled callback ran"); return nil })
		})).To(Succeed())
		Expect(f.platforms[0].closed).To(Equal(1))
	})

	It("coalesces wakes across windows and defers cross-window reentrant posts to the next wake", func() {
		var a, b *Handle
		var order []string
		f.source.idle = func() (applicationEvent, error) {
			Expect(order).To(Equal([]string{"a", "b", "later"}))
			Expect(f.source.wakes).To(Equal(2))
			Expect(f.platforms[0].frames).To(Equal(1))
			Expect(f.platforms[1].frames).To(Equal(2))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			a, b = f.openWindow(false, nil), f.openWindow(false, nil)
			Expect(a.Post(func() error {
				order = append(order, "a")
				return b.Post(func() error {
					Expect(f.platforms[1].frames).To(Equal(1))
					order = append(order, "later")
					return nil
				})
			})).To(Succeed())
			return b.Post(func() error { order = append(order, "b"); return nil })
		})).To(Succeed())
	})

	It("finishes the consumed wake before routing later input without delaying sibling turns", func() {
		var order []string
		root := &testElement{id: "editor", intent: ui.TextInputIntent{Owner: "editor", Mode: ui.TextInputText}}
		root.event = func(*ui.EventContext, ui.Event) bool {
			Expect(f.platforms[0].intent).To(Equal(root.intent), "input must see the focus set by the last callback in the consumed wake")
			order = append(order, "input")
			return true
		}
		f.source.idle = func() (applicationEvent, error) {
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			a, b := f.openWindow(false, root), f.openWindow(false, nil)
			f.platforms[0].focus = true
			Expect(a.Post(func() error {
				return a.Post(func() error { order = append(order, "reentrant"); return nil })
			})).To(Succeed())
			for range applicationCallbackBatch - 1 {
				Expect(a.Post(func() error { return nil })).To(Succeed())
			}
			Expect(a.Post(func() error {
				Expect(f.platforms[1].frames).To(Equal(1))
				order = append(order, "focus")
				return a.core.Load().router.Focus(root.id)
			})).To(Succeed())
			Expect(b.Post(func() error { order = append(order, "sibling"); return nil })).To(Succeed())
			f.source.push(applicationEvent{target: f.platforms[0], result: sdl3.EventResult{
				Event: ui.Event{Type: ui.EventKeyUp, Key: "A", Target: root.id},
			}})
			return nil
		})).To(Succeed())
		Expect(order).To(Equal([]string{"sibling", "focus", "input", "reentrant"}))
	})

	It("gives sibling callbacks and frames a turn before draining floods", func() {
		var callbacks, input int
		f.source.idle = func() (applicationEvent, error) {
			Expect(callbacks).To(Equal(80))
			Expect(input).To(Equal(400))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			a := f.openWindow(false, &testElement{id: "root", event: func(*ui.EventContext, ui.Event) bool {
				input++
				return true
			}})
			b := f.openWindow(false, &testElement{id: "root", paint: func(*ui.PaintContext) {
				Expect(callbacks).To(BeNumerically("<", 80))
				Expect(input).To(BeNumerically("<", 400))
			}})
			for range 80 {
				Expect(a.Post(func() error { callbacks++; return nil })).To(Succeed())
			}
			for range 400 {
				f.source.push(applicationEvent{target: f.platforms[0], result: sdl3.EventResult{
					Event: ui.Event{Type: ui.EventPointerMove, Pointer: ui.Point{X: 1, Y: 1}},
				}})
			}
			return b.Post(func() error {
				Expect(callbacks).To(BeNumerically("<", 80))
				return nil
			})
		})).To(Succeed())
	})

	It("paces an unpresented frame independently, suspends it on hide, and resumes only its target", func() {
		step := 0
		f.source.timed = func(timeout time.Duration) (applicationEvent, bool, error) {
			step++
			Expect(timeout).To(Equal(16 * time.Millisecond))
			Expect(f.platforms[0].frames).To(Equal(step))
			Expect(f.platforms[1].frames).To(Equal(1))
			if step == 1 {
				f.now = f.now.Add(timeout)
				return applicationEvent{}, false, nil
			}
			f.platforms[0].size = ui.Size{}
			return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{GeometryChanged: true}}, true, nil
		}
		f.source.idle = func() (applicationEvent, error) {
			step++
			Expect(f.platforms[1].frames).To(Equal(1))
			if step == 3 {
				Expect(f.platforms[0].frames).To(Equal(2))
				f.platforms[0].size = testViewport
				return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{GeometryChanged: true}}, nil
			}
			Expect(f.platforms[0].frames).To(Equal(3))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			f.openWindow(false, nil)
			f.openWindow(false, nil)
			f.platforms[0].skips = 2
			return nil
		})).To(Succeed())
		Expect(step).To(Equal(4))
	})

	It("discards work after a failed shared wake and accepts a retry from a producer while idle", func() {
		cause := errors.New("test shared wake failed")
		var h *Handle
		steps, called := 0, 0
		f.source.idle = func() (applicationEvent, error) {
			steps++
			if steps == 1 {
				posted := make(chan error, 1)
				go func() { posted <- h.Post(func() error { called++; return nil }) }()
				Expect(<-posted).To(Succeed())
				event, ok := f.source.poll()
				Expect(ok).To(BeTrue())
				return event, nil
			}
			Expect(called).To(Equal(1))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			h = f.openWindow(false, nil)
			f.source.wakeErr = cause
			Expect(h.Post(func() error { Fail("rejected work ran"); return nil })).To(MatchError(cause))
			Expect(h.Close()).To(MatchError(cause))
			Expect(f.dispatcher.app.Quit()).To(MatchError(cause))
			f.source.wakeErr = nil
			return nil
		})).To(Succeed())
	})
})
