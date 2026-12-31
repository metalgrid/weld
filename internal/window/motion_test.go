package window

import (
	"errors"
	"sync"
	"testing/fstest"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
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

	DescribeTable("reuses input layout when no resample is due", func(moving bool) {
		calls := 0
		var wake time.Time
		if moving {
			wake = start.Add(2 * tick)
		}
		runLayout = func(frame *motion.Frame) {
			calls++
			frame.Wake(wake)
		}
		Expect(w.layoutForInput()).To(BeTrue())
		now = now.Add(tick)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(calls).To(Equal(1))
		Expect(w.deadlines.Next()).To(Equal(wake))
	}, Entry("at rest", false), Entry("with an established wake in the future", true))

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

// slowDrawPlatform models time spent inside a successful DrawFrame.
type slowDrawPlatform struct {
	fakePlatform
	afterPresent func()
}

func (p *slowDrawPlatform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	result, err := p.fakePlatform.DrawFrame(clear, commands, capture)
	if result.Presented {
		p.afterPresent()
	}
	return result, err
}

var _ = Describe("Window CSS animation", func() {
	DescribeTable("anchors new playback after a slow successful draw", func(delayCSS string, delay, firstWake time.Duration, firstInk uint8) {
		const duration = 100 * time.Millisecond
		theme := `
			@keyframes pulse { from { color: #000; } to { color: #fff; } }
			button { color: #333; animation: pulse 100ms linear ` + delayCSS + `; }
		`
		start := time.Unix(1, 0)
		now := start
		p := &slowDrawPlatform{fakePlatform: fakePlatform{size: testViewport}}
		p.afterPresent = func() {
			if p.frames == 1 || p.frames == 2 {
				now = now.Add(250 * time.Millisecond)
			}
		}
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
		_, err := widget.LoadThemeFS(fstest.MapFS{"base": {Data: []byte(theme)}, "light": {}, "dark": {}}, "base", "light", "dark", button)
		Expect(err).NotTo(HaveOccurred())
		w, err := newWindow(p, button)
		Expect(err).NotTo(HaveOccurred())
		w.motion.now = func() time.Time { return now }
		expectInk := func(gray uint8) {
			GinkgoHelper()
			Expect(p.commands).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("Text", "Save"),
				HaveField("Color", ui.Color{R: gray, G: gray, B: gray, A: 255}))))
		}
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(firstInk)
		presented := now
		Expect(w.deadlines.Next()).To(Equal(presented.Add(firstWake)))

		now = presented.Add(delay + duration/2)
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(128)
		Expect(w.deadlines.Next()).To(BeTemporally("<", now), "an established wake is not moved by a slow draw")
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(51)
		Expect(w.deadlines.Next()).To(BeZero())
	},
		Entry("with a delay", "100ms", 100*time.Millisecond, 100*time.Millisecond, uint8(51)),
		Entry("without a delay", "0ms", time.Duration(0), time.Second/60, uint8(0)),
	)

	It("keeps the absolute transition wake when a new keyframe presents late", func() {
		const theme = `
			@keyframes pulse { from { background-color: #000; } to { background-color: #fff; } }
			button { color: #000; transition: color 400ms linear 40ms; }
			button:hover { color: #fff; animation: pulse 100ms linear; }
		`
		start := time.Unix(1, 0)
		now := start
		p := &slowDrawPlatform{fakePlatform: fakePlatform{size: testViewport}}
		p.afterPresent = func() {
			if p.frames == 2 {
				now = now.Add(250 * time.Millisecond)
			}
		}
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
		_, err := widget.LoadThemeFS(fstest.MapFS{"base": {Data: []byte(theme)}, "light": {}, "dark": {}}, "base", "light", "dark", button)
		Expect(err).NotTo(HaveOccurred())
		w, err := newWindow(p, button)
		Expect(err).NotTo(HaveOccurred())
		w.motion.now = func() time.Time { return now }
		Expect(w.draw(p.size)).To(BeTrue())

		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		w.invalidate()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(Equal(start.Add(40 * time.Millisecond)))
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("Text", "Save"),
			HaveField("Color", ui.Color{R: 134, G: 134, B: 134, A: 255}))))
		Expect(w.deadlines.Next()).To(Equal(now.Add(time.Second / 60)))
	})

	DescribeTable("starts the full delay at first presentation", func(skip bool) {
		const theme = `
			@keyframes pulse { from { color: #000; } to { color: #fff; } }
			button { color: #333; animation: pulse 100ms linear 100ms; }
		`
		start := time.Unix(1, 0)
		now := start
		p := &fakePlatform{size: testViewport}
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
		_, err := widget.LoadThemeFS(fstest.MapFS{"base": {Data: []byte(theme)}, "light": {}, "dark": {}}, "base", "light", "dark", button)
		Expect(err).NotTo(HaveOccurred())
		w, err := newWindow(p, button)
		Expect(err).NotTo(HaveOccurred())
		w.motion.now = func() time.Time { return now }
		expectInk := func(gray uint8) {
			GinkgoHelper()
			Expect(p.commands).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("Text", "Save"),
				HaveField("Color", ui.Color{R: gray, G: gray, B: gray, A: 255}))))
		}

		Expect(w.layoutForInput()).To(BeTrue())
		Expect(w.deadlines.Next()).To(BeZero())
		if skip {
			// The retry is before both the speculative deadline and the skipped draw's deadline.
			now = start.Add(64 * time.Millisecond)
			p.skips = 1
			Expect(w.draw(p.size)).To(BeFalse())
			expectInk(51)
			Expect(w.deadlines.Next()).To(BeZero())
		}
		now = start.Add(80 * time.Millisecond)
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(51)
		wake := start.Add(180 * time.Millisecond)
		Expect(w.deadlines.Next()).To(Equal(wake))

		// The old prelayout deadline must not start playback.
		now = start.Add(100 * time.Millisecond)
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(51)
		Expect(w.deadlines.Next()).To(Equal(wake))

		now = wake
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(0)
		now = wake.Add(50 * time.Millisecond)
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.layoutForInput()).To(BeTrue())
		now = now.Add(time.Millisecond)
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(128) // The half-way input sample is still valid at draw time.
		Expect(w.deadlines.Next()).To(Equal(wake.Add(50*time.Millisecond + time.Second/60)))

		now = wake.Add(100 * time.Millisecond)
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		expectInk(51)
		Expect(w.deadlines.Next()).To(BeZero())
	}, Entry("after speculative input layout", false), Entry("after a skipped draw and an early retry", true))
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

	Context("with continuous motion", func() {
		const tick = 10 * time.Millisecond
		type playback struct {
			start   time.Time
			stopped bool
		}
		start := time.Unix(1, 0)
		key := new(int)
		var f *dispatcherFixture
		var h *Handle
		var w *window
		var run func() error
		var elapsed []time.Duration
		var active bool
		var duration time.Duration

		BeforeEach(func() {
			f = &dispatcherFixture{now: start}
			f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
			f.dispatcher.now = func() time.Time { return f.now }
			elapsed, active, duration = nil, true, 0
			run = func() error {
				return f.dispatcher.run(func() error {
					h = f.openWindow(false, &testElement{id: "root", layout: func(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
						frame := motion.From(ctx)
						// Use only the last presented sample so skipped layouts cannot start playback.
						sample, ok := frame.Previous(key).(playback)
						if !ok {
							sample.start = frame.Now
						}
						age := frame.Now.Sub(sample.start)
						elapsed = append(elapsed, age)
						if active {
							sample.stopped = sample.stopped || frame.Reduced || duration > 0 && age >= duration
							frame.Store(key, sample)
							if !sample.stopped {
								frame.Wake(frame.Now.Add(tick))
							}
						}
						return bounds.Max, nil
					}})
					w = h.core.Load()
					w.motion.now = f.dispatcher.now
					return nil
				})
			}
		})

		DescribeTable("parks wakes while hidden and samples elapsed time without replay on restore", func(finite bool) {
			const restoredAt = 55 * time.Millisecond
			if finite {
				duration = 40 * time.Millisecond
			}
			var timed, idle int
			f.source.timed = func(wait time.Duration) (applicationEvent, bool, error) {
				timed++
				Expect(wait).To(Equal(tick))
				switch timed {
				case 1:
					Expect(elapsed).To(Equal([]time.Duration{0}))
				case 2:
					Expect(elapsed).To(Equal([]time.Duration{0, tick}))
					f.now = start.Add(15 * time.Millisecond)
					p := f.platforms[0]
					p.size = ui.Size{}
					return applicationEvent{target: p, result: sdl3.EventResult{GeometryChanged: true, CancelPointer: true}}, true, nil
				case 3:
					Expect(finite).To(BeFalse(), "completed motion must not schedule another wake")
					Expect(idle).To(Equal(2), "hidden motion must wait for a native event")
					Expect(elapsed).To(Equal([]time.Duration{0, tick, restoredAt}))
				case 4:
					Expect(elapsed).To(Equal([]time.Duration{0, tick, restoredAt, restoredAt + tick}))
					Expect(f.platforms[0].frames).To(Equal(4))
					Expect(w.deadlines.Next()).To(Equal(f.now.Add(tick)))
					Expect(w.motion.frame.Previous(key)).NotTo(BeNil())
					return applicationEvent{quit: true}, true, nil
				default:
					return applicationEvent{}, false, errors.New("unexpected motion wait")
				}
				f.now = f.now.Add(wait)
				return applicationEvent{}, false, nil
			}
			f.source.idle = func() (applicationEvent, error) {
				idle++
				Expect(timed).To(Equal(2))
				Expect(w.deadlines.Next()).To(BeZero())
				p := f.platforms[0]
				if idle <= 2 {
					Expect(elapsed).To(Equal([]time.Duration{0, tick}))
					Expect(p.frames).To(Equal(2))
					f.now = start.Add(restoredAt)
					if idle == 1 {
						// An unrelated redraw while still hidden must not sample overdue motion.
						return applicationEvent{target: p, result: sdl3.EventResult{Redraw: true}}, nil
					}
					p.size = testViewport
					return applicationEvent{target: p, result: sdl3.EventResult{GeometryChanged: true}}, nil
				}
				Expect(finite).To(BeTrue())
				Expect(elapsed).To(Equal([]time.Duration{0, tick, restoredAt}))
				Expect(p.frames).To(Equal(3))
				return applicationEvent{quit: true}, nil
			}
			Expect(run()).To(Succeed())
			Expect(f.source.wakes).To(BeZero(), "motion never posts a native wake")
			Expect(w.deadlines.Next()).To(BeZero())
			Expect(w.motion.frame.Previous(key)).To(BeNil(), "shutdown releases presented motion")
		}, Entry("ongoing playback resumes and shuts down with a pending wake", false),
			Entry("playback that expires while hidden returns to idle", true))

		DescribeTable("blocks when continuous playback stops before its next wake", func(reduced bool) {
			var timed, idle int
			f.source.timed = func(wait time.Duration) (applicationEvent, bool, error) {
				timed++
				Expect(wait).To(Equal(tick))
				switch timed {
				case 1:
					f.now = f.now.Add(wait)
				case 2:
					Expect(elapsed).To(Equal([]time.Duration{0, tick}))
					f.now = f.now.Add(tick / 2)
					if reduced {
						Expect(h.SetReducedMotion(true)).To(Succeed())
					} else {
						Expect(h.Post(func() error {
							active = false
							w.invalidate()
							return nil
						})).To(Succeed())
					}
				default:
					return applicationEvent{}, false, errors.New("unexpected wake after stopping motion")
				}
				return applicationEvent{}, false, nil
			}
			f.source.idle = func() (applicationEvent, error) {
				idle++
				Expect(timed).To(Equal(2))
				Expect(w.deadlines.Next()).To(BeZero())
				Expect(f.platforms[0].frames).To(Equal(2 + idle))
				Expect(f.source.wakes).To(Equal(idle), "only the posted change should wake the source")
				ages := []time.Duration{0, tick, 15 * time.Millisecond}
				if idle == 2 {
					ages = append(ages, 25*time.Millisecond)
				}
				Expect(elapsed).To(Equal(ages))
				if reduced {
					Expect(w.motion.frame.Previous(key)).To(Equal(playback{start: start, stopped: true}))
					if idle == 1 {
						f.now = f.now.Add(tick)
						Expect(h.SetReducedMotion(false)).To(Succeed())
						return applicationEvent{}, nil
					}
					Expect(w.motion.frame.Reduced).To(BeFalse())
				} else {
					Expect(w.motion.frame.Previous(key)).To(BeNil())
				}
				return applicationEvent{quit: true}, nil
			}
			Expect(run()).To(Succeed())
		}, Entry("the layout withdraws the motion", false), Entry("reduced motion is enabled and released", true))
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
