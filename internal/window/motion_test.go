package window

import (
	"errors"
	"sync"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Window motion", func() {
	const tick = 10 * time.Millisecond
	start := time.Unix(1, 0)
	var now time.Time
	var w *window
	var p *fakePlatform
	var h *Handle
	var runLayout func(*motion.Frame)
	var root *testElement

	BeforeEach(func() {
		now = start
		p = &fakePlatform{size: testViewport}
		root = &testElement{id: "root", layout: func(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
			runLayout(motion.From(ctx))
			return bounds.Max, nil
		}}
		var err error
		w, err = newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		w.motion.now = func() time.Time { return now }
		h = &Handle{}
		h.core.Store(w)
	})

	It("commits an input layout when drawn and does not commit it again on a paint-only redraw", func() {
		calls := 0
		runLayout = func(frame *motion.Frame) {
			calls++
			Expect(frame.Now).To(Equal(start))
			frame.Store(root, "first")
			frame.Wake(now.Add(2 * tick))
			frame.Wake(now.Add(tick))
		}
		Expect(w.layoutForInput()).To(BeTrue())
		Expect(w.motion.frame.Previous(root)).To(BeNil())
		Expect(w.deadlines.Next()).To(BeZero())

		Expect(w.draw(p.size)).To(BeTrue())
		Expect(calls).To(Equal(1))
		Expect(w.motion.frame.Previous(root)).To(Equal("first"))
		Expect(w.deadlines.Next()).To(Equal(start.Add(tick)))
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(calls).To(Equal(1))
		Expect(w.motion.frame.Previous(root)).To(Equal("first"))
		Expect(w.deadlines.Next()).To(Equal(start.Add(tick)))
	})

	It("drops speculative passes and resamples expired input layout and skipped frames", func() {
		const transient = "transient"
		runLayout = func(frame *motion.Frame) { frame.Store(root, "displayed") }
		Expect(w.draw(p.size)).To(BeTrue())
		w.invalidate()
		runLayout = func(frame *motion.Frame) {
			frame.Store(transient, "never presented")
			frame.Wake(now.Add(tick))
		}
		Expect(w.layoutForInput()).To(BeTrue())

		p.skips = 2
		now = now.Add(tick)
		runLayout = func(frame *motion.Frame) {
			Expect(frame.Now).To(Equal(now))
			Expect(frame.Previous(root)).To(Equal("displayed"))
			Expect(frame.Previous(transient)).To(BeNil())
			frame.Store(transient, "also never presented")
			frame.Wake(now.Add(tick))
		}
		Expect(w.draw(p.size)).To(BeFalse())
		Expect(w.deadlines.Next()).To(BeZero())
		Expect(w.motion.frame.Previous(root)).To(Equal("displayed"))

		now = now.Add(tick)
		runLayout = func(frame *motion.Frame) {
			Expect(frame.Now).To(Equal(now))
			Expect(frame.Previous(root)).To(Equal("displayed"))
			Expect(frame.Previous(transient)).To(BeNil())
			// This layout omits both keys and has no active animation.
		}
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.motion.frame.Previous(root)).To(BeNil())
		Expect(w.motion.frame.Previous(transient)).To(BeNil())
		Expect(w.deadlines.Next()).To(BeZero())
	})

	It("applies queued preferences in order and preserves a quick enable across a failed presentation", func() {
		runLayout = func(frame *motion.Frame) {
			Expect(frame.Reduced).To(BeFalse())
			frame.Store(root, "moving")
			frame.Wake(now.Add(tick))
		}
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(h.SetReducedMotion(true)).To(Succeed())
		Expect(w.motion.reduced).To(BeFalse(), "a queued request must not run inline")
		Expect(h.Post(func() error {
			Expect(w.motion.reduced).To(BeTrue())
			Expect(w.deadlines.Next()).To(BeZero())
			return nil
		})).To(Succeed())
		Expect(h.SetReducedMotion(false)).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Wake: true})).To(Succeed())
		Expect(w.motion.reduced).To(BeFalse())
		Expect(w.deadlines.Next()).To(BeZero())

		runLayout = func(frame *motion.Frame) {
			Expect(frame.Reduced).To(BeTrue())
			Expect(frame.Previous(root)).To(Equal("moving"))
			frame.Store(root, "snapped")
		}
		p.skips = 2
		Expect(w.draw(p.size)).To(BeFalse())
		w.invalidate()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(BeZero())

		w.invalidate()
		runLayout = func(frame *motion.Frame) {
			Expect(frame.Reduced).To(BeFalse())
			Expect(frame.Previous(root)).To(Equal("snapped"))
		}
		Expect(w.draw(p.size)).To(BeTrue())
	})

	It("shares admission errors and permits concurrent producers during close", func() {
		queue := mailbox.New(func() error { return nil })
		w.mailbox = queue
		for range 256 {
			Expect(h.SetReducedMotion(true)).To(Succeed())
		}
		Expect(h.SetReducedMotion(false)).To(MatchError(mailbox.ErrFull))
		Expect(w.mailbox.Drain()).To(BeFalse())
		Expect(w.motion.reduced).To(BeTrue())

		const producers = 8
		results := make(chan error, producers)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range producers {
			wg.Go(func() {
				<-start
				results <- h.SetReducedMotion(i%2 == 0)
			})
		}
		close(start)
		Expect(w.mailbox.Drain()).To(BeFalse())
		Expect(h.Close()).To(Succeed())
		h.core.Store(nil)
		wg.Wait()
		close(results)
		for err := range results {
			Expect(err == nil || errors.Is(err, mailbox.ErrClosed)).To(BeTrue())
		}
		Expect(h.SetReducedMotion(false)).To(MatchError(mailbox.ErrClosed))
	})
})

var _ = Describe("Application motion scheduling", func() {
	It("uses one timed wait to resample layout, then blocks without polling or waking at rest", func() {
		const tick = 10 * time.Millisecond
		f := &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
		var w *window
		var calls, timed int
		key := new(int)
		f.source.timed = func(wait time.Duration) (applicationEvent, bool, error) {
			timed++
			Expect(timed).To(Equal(1))
			Expect(wait).To(Equal(tick))
			Expect(f.platforms[0].frames).To(Equal(1))
			Expect(w.dirty).To(BeFalse())
			f.now = f.now.Add(wait)
			return applicationEvent{}, false, nil
		}
		f.source.idle = func() (applicationEvent, error) {
			Expect(calls).To(Equal(2))
			Expect(f.platforms[0].frames).To(Equal(2))
			Expect(f.source.wakes).To(BeZero())
			Expect(w.deadlines.Next()).To(BeZero())
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			w = f.openWindow(false, &testElement{id: "root", layout: func(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
				frame := motion.From(ctx)
				calls++
				Expect(frame.Now).To(Equal(f.now))
				if calls == 1 {
					frame.Wake(f.now.Add(tick))
				}
				frame.Store(key, calls)
				return bounds.Max, nil
			}}).core.Load()
			w.motion.now = f.dispatcher.now
			return nil
		})).To(Succeed())
		Expect(w.motion.frame.Previous(key)).To(BeNil(), "teardown releases samples")
		Expect(w.deadlines.Next()).To(BeZero())
	})

	It("parks an active transition while hidden and resamples on show", func() {
		const tick = 10 * time.Millisecond
		f := &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
		calls, waits := 0, 0
		f.source.timed = func(wait time.Duration) (applicationEvent, bool, error) {
			Expect(wait).To(Equal(tick))
			Expect(calls).To(Equal(1))
			f.platforms[0].size = ui.Size{}
			return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{GeometryChanged: true}}, true, nil
		}
		f.source.idle = func() (applicationEvent, error) {
			waits++
			if waits == 1 {
				Expect(calls).To(Equal(1))
				f.now = f.now.Add(5 * tick)
				f.platforms[0].size = testViewport
				return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{GeometryChanged: true}}, nil
			}
			Expect(calls).To(Equal(2))
			Expect(f.platforms[0].frames).To(Equal(2))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			w := f.openWindow(false, &testElement{id: "root", layout: func(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
				calls++
				if calls == 1 {
					motion.From(ctx).Wake(f.now.Add(tick))
				}
				return bounds.Max, nil
			}}).core.Load()
			w.motion.now = f.dispatcher.now
			return nil
		})).To(Succeed())
		Expect(waits).To(Equal(2))
	})

	It("respects the initial reduced-motion option before build queues any work", func() {
		f := &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
		calls := 0
		f.source.idle = func() (applicationEvent, error) {
			Expect(calls).To(Equal(1))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			_, err := f.dispatcher.app.newWindow(applicationWindowOptions{reducedMotion: true}, func(h *Handle) (ui.Element, error) {
				Expect(h.core.Load().motion.reduced).To(BeTrue())
				return &testElement{id: "root", layout: func(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
					calls++
					Expect(motion.From(ctx).Reduced).To(BeTrue())
					return bounds.Max, nil
				}}, nil
			})
			return err
		})).To(Succeed())
	})
})
