package window

import (
	"context"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Shared dispatcher accessibility", func() {
	var f *dispatcherFixture
	var probe *applicationAccessibilityProbe

	BeforeEach(func() {
		f = &dispatcherFixture{now: time.Unix(1, 0)}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher.now = func() time.Time { return f.now }
		probe = &applicationAccessibilityProbe{
			closeStarted: make(chan struct{}), closeRelease: make(chan struct{}), closeDone: make(chan struct{}),
		}
		DeferCleanup(func() { close(probe.closeRelease) })
		f.dispatcher.app.accessibility.open = probe.open
	})

	open := func(title string, activate func()) *Handle {
		h, err := f.dispatcher.app.newWindow(applicationWindowOptions{accessibilityName: "App", title: title}, func(*Handle) (ui.Element, error) {
			return widget.NewButton("button", title, widget.DefaultStyle(), activate), nil
		})
		Expect(err).NotTo(HaveOccurred())
		return h
	}
	request := func(ctx context.Context, h *Handle, index int) <-chan bool {
		root := probe.snapshot.Roots()[index]
		Expect(probe.snapshot.Children(root)).To(HaveLen(1))
		id := probe.snapshot.Children(root)[0]
		handoff := h.core.Load().a11y.handoff
		result := make(chan bool, 1)
		go func() { result <- probe.dispatch(ctx, id, semantics.ActionActivate) }()
		// Synchronize with admission, not merely the raw wake. A request can
		// join a notification that is already queued by a mailbox post.
		Eventually(handoff.CapturePending).ShouldNot(BeZero())
		return result
	}
	wakeEvent := func() (applicationEvent, error) {
		e, ok := f.source.poll()
		Expect(ok).To(BeTrue())
		Expect(e.result.Wake).To(BeTrue())
		return e, nil
	}

	It("runs sibling work and all target callback batches, including later generations, before the target action", func(ctx SpecContext) {
		var target, sibling *Handle
		var targetAction, siblingAction <-chan bool
		var calls int
		var order []string
		f.source.idle = func() (applicationEvent, error) {
			if targetAction == nil {
				for range applicationCallbackBatch + 1 {
					Expect(target.Post(func() error {
						calls++
						if calls == applicationCallbackBatch+1 {
							return target.Post(func() error { order = append(order, "later callback"); return nil })
						}
						return nil
					})).To(Succeed())
				}
				Expect(sibling.Post(func() error {
					Expect(calls).To(Equal(applicationCallbackBatch))
					order = append(order, "sibling callback")
					return nil
				})).To(Succeed())
				targetAction = request(ctx, target, 0)
				siblingAction = request(ctx, sibling, 1)
				return wakeEvent()
			}
			Expect(order).To(Equal([]string{"sibling callback", "sibling action", "later callback", "target action"}))
			Eventually(targetAction).Should(Receive(BeTrue()))
			Eventually(siblingAction).Should(Receive(BeTrue()))
			Expect(f.source.wakes).To(Equal(2))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			target = open("Target", func() {
				Expect(calls).To(Equal(applicationCallbackBatch + 1))
				order = append(order, "target action")
			})
			sibling = open("Sibling", func() { order = append(order, "sibling action") })
			return nil
		})).To(Succeed())
	})

	It("dispatches a ready accessibility action before a due timer", func(ctx SpecContext) {
		var h *Handle
		var action <-chan bool
		var order []string
		f.source.idle = func() (applicationEvent, error) {
			if action == nil {
				action = request(ctx, h, 0)
				Expect(h.core.Load().schedule("timer", f.now, func(time.Time) error {
					order = append(order, "timer")
					return nil
				})).To(BeTrue())
				return wakeEvent()
			}
			Expect(order).To(Equal([]string{"action", "timer"}))
			Eventually(action).Should(Receive(BeTrue()))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			h = open("Target", func() { order = append(order, "action") })
			return nil
		})).To(Succeed())
	})

	It("does not run a replacement request on the wake consumed for a canceled request", func(ctx SpecContext) {
		var h *Handle
		var old, replacement <-chan bool
		var activations int
		f.source.idle = func() (applicationEvent, error) {
			if old == nil {
				oldCtx, cancel := context.WithCancel(ctx)
				DeferCleanup(cancel)
				Expect(h.Post(func() error {
					cancel()
					Eventually(old).Should(Receive(BeFalse()))
					replacement = request(ctx, h, 0)
					return nil
				})).To(Succeed())
				old = request(oldCtx, h, 0)
				return wakeEvent()
			}
			Expect(activations).To(Equal(1))
			Eventually(replacement).Should(Receive(BeTrue()))
			Expect(f.source.wakes).To(Equal(2))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			h = open("Target", func() {
				Expect(f.dispatcher.app.sharedWake.served).To(Equal(uint64(2)))
				activations++
			})
			return nil
		})).To(Succeed())
	})

	It("drops a canceled capture before the dispatcher becomes idle without another wake", func(ctx SpecContext) {
		var h *Handle
		var action <-chan bool
		var clearedBeforeLastCallback bool
		f.source.idle = func() (applicationEvent, error) {
			entry := f.dispatcher.app.windows[h]
			if action == nil {
				actionCtx, cancel := context.WithCancel(ctx)
				DeferCleanup(cancel)
				Expect(h.Post(func() error {
					Expect(entry.pendingAction).NotTo(BeZero())
					cancel()
					Eventually(action).Should(Receive(BeFalse()))
					return nil
				})).To(Succeed())
				for range applicationCallbackBatch - 1 {
					Expect(h.Post(func() error { return nil })).To(Succeed())
				}
				Expect(h.Post(func() error {
					clearedBeforeLastCallback = entry.pendingAction == (semantics.PendingAction{})
					return nil
				})).To(Succeed())
				action = request(actionCtx, h, 0)
				return wakeEvent()
			}
			Expect(entry.pendingAction).To(BeZero(), "idle must not retain a canceled request")
			Expect(clearedBeforeLastCallback).To(BeTrue(), "retirement must not wait for queued callbacks or a repaint")
			Expect(f.source.wakes).To(Equal(1))
			return applicationEvent{quit: true}, nil
		}
		Expect(f.dispatcher.run(func() error {
			h = open("Target", func() { Fail("canceled action ran") })
			return nil
		})).To(Succeed())
	})

	It("withdraws an action after a skipped presentation, waits at the retry deadline, and leaves hidden work idle", func(ctx SpecContext) {
		var target, sibling *Handle
		var skipped, surviving <-chan bool
		var step int
		f.source.idle = func() (applicationEvent, error) {
			step++
			switch step {
			case 1:
				Expect(target.Post(func() error { f.platforms[0].skips = 2; return nil })).To(Succeed())
				skipped = request(ctx, target, 0)
				return wakeEvent()
			case 3:
				// Hiding withdraws geometry and leaves no retry timer to spin on.
				Expect(f.platforms[0].frames).To(Equal(2))
				root := probe.snapshot.Roots()[0]
				Expect(probe.snapshot.Children(root)).To(BeEmpty())
				surviving = request(ctx, sibling, 1)
				return wakeEvent()
			default:
				Expect(step).To(Equal(4))
				Eventually(surviving).Should(Receive(BeTrue()))
				Expect(f.platforms[0].frames).To(Equal(2))
				return applicationEvent{quit: true}, nil
			}
		}
		f.source.timed = func(timeout time.Duration) (applicationEvent, bool, error) {
			step++
			Expect(step).To(Equal(2), "hidden target must not keep scheduling retries")
			Expect(timeout).To(Equal(applicationRetryDelay))
			Eventually(skipped).Should(Receive(BeFalse()))
			f.platforms[0].size = ui.Size{}
			return applicationEvent{target: f.platforms[0], result: sdl3.EventResult{GeometryChanged: true}}, true, nil
		}
		Expect(f.dispatcher.run(func() error {
			target = open("Target", func() { Fail("invalidated action reached a hidden target") })
			sibling = open("Sibling", func() {})
			return nil
		})).To(Succeed())
	})
})
