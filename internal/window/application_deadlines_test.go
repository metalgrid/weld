package window

import (
	"errors"
	"fmt"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Application window deadlines", func() {
	var f *dispatcherFixture

	BeforeEach(func() {
		f = &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
	})

	It("waits for a clean window's deadline without waking and repaints without invalidating layout", func() {
		var calls, layouts int
		at := f.now.Add(5 * time.Millisecond)
		f.source.timed = func(wait time.Duration) (applicationEvent, bool, error) {
			Expect(wait).To(Equal(at.Sub(f.now)))
			Expect(f.platforms[0].frames).To(Equal(1))
			f.now = at
			return applicationEvent{}, false, nil
		}
		f.source.idle = func() (applicationEvent, error) {
			Expect(calls).To(Equal(2))
			Expect(layouts).To(Equal(1))
			Expect(f.platforms[0].frames).To(Equal(2))
			Expect(f.source.wakes).To(BeZero())
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			w := f.openWindow(false, &testElement{id: "root", layout: func(_ *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
				layouts++
				return bounds.Max, nil
			}}).core.Load()
			Expect(w.schedule("paint", at, func(now time.Time) error {
				Expect(now).To(Equal(at))
				calls++
				w.dirty = true
				Expect(w.schedule("no paint", now, func(time.Time) error {
					Expect(f.platforms[0].frames).To(Equal(2))
					calls++
					return nil
				})).To(BeTrue())
				return nil
			})).To(BeTrue())
			return nil
		})).To(Succeed())
	})

	It("preserves consumed-wake order and defers reentrant timers", func() {
		var order []string
		f.source.idle = func() (applicationEvent, error) {
			Expect(order).To(Equal([]string{"posted", "timer", "input", "later post", "rearmed"}))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			h := f.openWindow(false, &testElement{id: "root", event: func(*ui.EventContext, ui.Event) bool {
				order = append(order, "input")
				return true
			}})
			w := h.core.Load()
			for range applicationCallbackBatch {
				Expect(h.Post(func() error { return nil })).To(Succeed())
			}
			Expect(h.Post(func() error { order = append(order, "posted"); return nil })).To(Succeed())
			f.source.push(applicationEvent{target: f.platforms[0], result: sdl3.EventResult{
				Event: ui.Event{Type: ui.EventKeyUp, Key: "A", Target: "root"},
			}})
			Expect(w.schedule("timer", f.now, func(time.Time) error {
				order = append(order, "timer")
				w.deadlines.Cancel("canceled")
				Expect(w.schedule("timer", f.now, func(time.Time) error {
					order = append(order, "rearmed")
					return nil
				})).To(BeTrue())
				return h.Post(func() error { order = append(order, "later post"); return nil })
			})).To(BeTrue())
			Expect(w.schedule("canceled", f.now, func(time.Time) error { Fail("canceled deadline ran"); return nil })).To(BeTrue())
			return nil
		})).To(Succeed())
	})

	DescribeTable("finishes claimed work and cancels unclaimed work on Close", func(concurrent bool) {
		var stale *Handle
		var core *window
		var finished bool
		Expect(f.dispatcher.run(func() error {
			stale = f.openWindow(false, nil)
			core = stale.core.Load()
			Expect(core.schedule("close", f.now, func(time.Time) error {
				if concurrent {
					closed := make(chan error, 1)
					go func() { closed <- stale.Close() }()
					Eventually(closed).Should(Receive(Succeed()))
				} else {
					Expect(stale.Close()).To(Succeed())
				}
				Expect(f.platforms[0].closed).To(BeZero(), "cleanup waits for claimed work")
				Expect(core.schedule("no more", f.now, func(time.Time) error { return nil })).To(BeFalse())
				finished = true
				return nil
			})).To(BeTrue())
			Expect(core.schedule("unclaimed", f.now, func(time.Time) error { Fail("unclaimed deadline ran"); return nil })).To(BeTrue())
			return nil
		})).To(Succeed())
		Expect(finished).To(BeTrue())
		Expect(core.deadlines.Next()).To(BeZero())
		Expect(core.deadlines.Schedule("stale", f.now, func(time.Time) error { return nil })).To(BeFalse())
		Expect(stale.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		Expect(stale.Close()).To(Succeed())
	}, Entry("reentrantly", false), Entry("concurrently", true))

	It("preserves the next claim when Close cannot wake the source", func() {
		cause := errors.New("test wake failure")
		var calls int
		Expect(f.dispatcher.run(func() error {
			h := f.openWindow(false, nil)
			w := h.core.Load()
			Expect(w.schedule("failed close", f.now, func(time.Time) error {
				f.source.wakeErr = cause
				Expect(h.Close()).To(MatchError(cause))
				f.source.wakeErr = nil
				return nil
			})).To(BeTrue())
			Expect(w.schedule("survivor", f.now, func(time.Time) error {
				calls++
				return h.Close()
			})).To(BeTrue())
			return nil
		})).To(Succeed())
		Expect(calls).To(Equal(1))
	})

	It("keeps timers independent from retries and parks overdue work until the window shows", func() {
		const delay = 4 * time.Millisecond
		var h *Handle
		var calls, waits, idle int
		f.source.timed = func(wait time.Duration) (applicationEvent, bool, error) {
			waits++
			Expect(f.platforms[0].frames).To(Equal(1))
			switch waits {
			case 1:
				Expect(wait).To(Equal(delay))
				f.now = f.now.Add(wait)
				return applicationEvent{}, false, nil
			case 2:
				Expect(calls).To(Equal(1))
				Expect(wait).To(Equal(delay))
				f.now = f.now.Add(wait)
				// No notification is needed here: due work must probe even
				// when its frame's retry deadline is still in the future.
				f.platforms[0].size = ui.Size{Height: testViewport.Height}
				return applicationEvent{}, false, nil
			default:
				return applicationEvent{}, false, errors.New("unexpected retry or timer while hidden")
			}
		}
		f.source.idle = func() (applicationEvent, error) {
			idle++
			if idle == 1 {
				Expect(calls).To(Equal(1))
				Expect(h.core.Load().pointerDown).To(BeFalse())
				Expect(f.platforms[0].intent).To(BeZero())
				Expect(f.platforms[0].area).To(BeZero())
				f.now = f.now.Add(100 * time.Millisecond)
				f.platforms[0].size = testViewport
				return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{GeometryChanged: true}}, nil
			}
			Expect(calls).To(Equal(2))
			Expect(f.platforms[0].frames).To(Equal(2))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			root := &testElement{id: "root", intent: ui.TextInputIntent{Owner: "root", Mode: ui.TextInputText}}
			h = f.openWindow(false, root)
			w := h.core.Load()
			f.platforms[0].focus, f.platforms[0].skips = true, 1
			Expect(w.router.Focus(root.id)).To(Succeed())
			w.pointerDown = true
			for i := 1; i <= 2; i++ {
				Expect(w.schedule(fmt.Sprint(i), f.now.Add(time.Duration(i)*delay), func(now time.Time) error {
					Expect(now).To(Equal(f.now))
					calls++
					w.dirty = true
					return nil
				})).To(BeTrue())
			}
			return nil
		})).To(Succeed())
		Expect(waits).To(Equal(2))
	})

	It("gives input and sibling timers and frames a turn before draining a timer flood", func() {
		var timers, input, sibling, timersAtSiblingPaint int
		f.source.idle = func() (applicationEvent, error) {
			Expect(timers).To(Equal(100))
			Expect(input).To(Equal(applicationEventBatch * 2))
			Expect(sibling).To(Equal(1))
			Expect(f.platforms[1].frames).To(Equal(1))
			Expect(timersAtSiblingPaint).To(BeNumerically(">", 0))
			Expect(timersAtSiblingPaint).To(BeNumerically("<", 100))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			a := f.openWindow(false, &testElement{id: "root", event: func(*ui.EventContext, ui.Event) bool { input++; return true }}).core.Load()
			b := f.openWindow(false, &testElement{id: "root", paint: func(*ui.PaintContext) {
				Expect(sibling).To(Equal(1))
				timersAtSiblingPaint = timers
			}}).core.Load()
			for range applicationEventBatch * 2 {
				f.source.push(applicationEvent{target: f.platforms[0], result: sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyUp, Key: "A", Target: "root"}}})
			}
			for i := range 100 {
				Expect(a.schedule(fmt.Sprint(i), f.now, func(time.Time) error {
					Expect(input).To(BeNumerically(">=", applicationEventBatch))
					if timers == 99 {
						Expect(input).To(Equal(applicationEventBatch*2), "overdue timers must not skip native polling")
					}
					timers++
					return nil
				})).To(BeTrue())
			}
			Expect(b.schedule("sibling", f.now, func(time.Time) error { sibling++; return nil })).To(BeTrue())
			return nil
		})).To(Succeed())
	})

	It("propagates callback errors and drops unstarted deadlines on all windows", func() {
		cause := errors.New("test timer error")
		var a, b *window
		Expect(f.dispatcher.run(func() error {
			a, b = f.openWindow(false, nil).core.Load(), f.openWindow(false, nil).core.Load()
			Expect(a.schedule("error", f.now, func(time.Time) error { return cause })).To(BeTrue())
			for _, w := range []*window{a, b} {
				Expect(w.schedule("unstarted", f.now, func(time.Time) error { Fail("work ran after timer error"); return nil })).To(BeTrue())
			}
			return nil
		})).To(MatchError(cause))
		for _, w := range []*window{a, b} {
			Expect(w.deadlines.Next()).To(BeZero())
			Expect(w.deadlines.Schedule("stale", f.now, func(time.Time) error { return nil })).To(BeFalse())
		}
	})

	It("retires the deadline set of a failed build", func() {
		cause := errors.New("test build error")
		var stale *Handle
		var core *window
		f.source.idle = func() (applicationEvent, error) { return applicationEvent{quit: true}, nil }
		Expect(f.dispatcher.run(func() error {
			_, err := f.dispatcher.app.newWindow(applicationWindowOptions{}, func(h *Handle) (ui.Element, error) {
				stale, core = h, h.core.Load()
				Expect(core.schedule("failed", f.now, func(time.Time) error { Fail("failed build ran"); return nil })).To(BeTrue())
				return nil, cause
			})
			Expect(err).To(MatchError(cause))
			f.openWindow(false, nil)
			return nil
		})).To(Succeed())
		Expect(stale.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		Expect(core.deadlines.Schedule("stale", f.now, func(time.Time) error { return nil })).To(BeFalse())
	})
})
