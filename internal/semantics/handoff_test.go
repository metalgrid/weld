package semantics_test

import (
	"context"
	"errors"
	"time"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Action handoff", func() {
	const id ui.ID = "button"
	const action = semantics.ActionActivate
	callbackPanic := errors.New("test: action callback panicked")
	var wakes chan struct{}
	var handoff *semantics.ActionHandoff
	var current func() (semantics.Snapshot, error)
	var dispatched int
	var dispatch func(ui.ID, semantics.Action) bool
	var request func(context.Context) <-chan bool

	ginkgo.BeforeEach(func() {
		wakes = make(chan struct{}, 2)
		handoff = semantics.NewActionHandoff(func() error { wakes <- struct{}{}; return nil })
		ginkgo.DeferCleanup(func(_ ginkgo.SpecContext, h *semantics.ActionHandoff) {
			h.Close()
		}, handoff, ginkgo.NodeTimeout(time.Second))
		current = func() (semantics.Snapshot, error) {
			return semantics.NewSnapshot([]semantics.Node{{ID: id, Role: semantics.RoleButton, Actions: action}})
		}
		dispatched = 0
		dispatch = func(gotID ui.ID, gotAction semantics.Action) bool {
			Expect(gotID).To(Equal(id))
			Expect(gotAction).To(Equal(action))
			dispatched++
			return true
		}
		request = func(ctx context.Context) <-chan bool {
			result := make(chan bool, 1)
			go func() { result <- handoff.Request(ctx, id, action) }()
			Eventually(wakes).Should(Receive())
			return result
		}
	})

	ginkgo.It("refuses a second request and returns the live dispatch result", func(ctx ginkgo.SpecContext) {
		result := request(ctx)
		Expect(result).NotTo(Receive())
		Expect(handoff.Request(ctx, id, action)).To(BeFalse())
		Expect(handoff.Drain(current, func(ui.ID, semantics.Action) bool { return false })).To(Succeed())
		Eventually(result).Should(Receive(BeFalse()))
		Expect(wakes).NotTo(Receive())

		result = request(ctx)
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Eventually(result).Should(Receive(BeTrue()))
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Expect(dispatched).To(Equal(1))
	})

	ginkgo.It("never dispatches work whose wake failed", func(ctx ginkgo.SpecContext) {
		handoff := semantics.NewActionHandoff(func() error { return errors.New("test: wake failed") })
		Expect(handoff.Request(ctx, id, action)).To(BeFalse())
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Expect(dispatched).To(BeZero())
	})

	ginkgo.It("releases queued work on close and refuses further requests", func(ctx ginkgo.SpecContext) {
		result := request(ctx)
		handoff.Close()
		Eventually(result).Should(Receive(BeFalse()))
		Expect(handoff.Request(ctx, id, action)).To(BeFalse())
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Expect(dispatched).To(BeZero())
	})

	ginkgo.It("does not run timed-out work on a later wake", func(spec ginkgo.SpecContext) {
		ctx, cancel := context.WithTimeout(spec, 100*time.Millisecond)
		defer cancel()
		result := request(ctx)
		Eventually(result).Should(Receive(BeFalse()))
		Expect(ctx.Err()).To(MatchError(context.DeadlineExceeded))
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Expect(dispatched).To(BeZero())
	})

	ginkgo.It("does not dispatch canceled or replacement work from an old snapshot read", func(spec ginkgo.SpecContext) {
		ctx, cancel := context.WithCancel(spec)
		defer cancel()
		result := request(ctx)
		var next <-chan bool
		Expect(handoff.Drain(func() (semantics.Snapshot, error) {
			cancel()
			Eventually(result).Should(Receive(BeFalse()))
			next = request(spec)
			return current()
		}, dispatch)).To(Succeed())
		Expect(dispatched).To(BeZero())
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Eventually(next).Should(Receive(BeTrue()))
		Expect(dispatched).To(Equal(1))
	})

	ginkgo.It("returns the dispatch result rather than abandoning a started callback", func(spec ginkgo.SpecContext) {
		ctx, cancel := context.WithCancel(spec)
		defer cancel()
		result := request(ctx)
		Expect(handoff.Drain(current, func(id ui.ID, action semantics.Action) bool {
			cancel()
			Expect(result).NotTo(Receive())
			return dispatch(id, action)
		})).To(Succeed())
		Eventually(result).Should(Receive(BeTrue()))
		Expect(dispatched).To(Equal(1))
	})

	ginkgo.It("releases the waiter and frees the slot when dispatch panics", func(ctx ginkgo.SpecContext) {
		result := request(ctx)
		Expect(func() {
			_ = handoff.Drain(current, func(ui.ID, semantics.Action) bool { panic(callbackPanic) })
		}).To(PanicWith(BeIdenticalTo(callbackPanic)))
		Eventually(result).Should(Receive(BeFalse()))

		next := request(ctx)
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Eventually(next).Should(Receive(BeTrue()))
	}, ginkgo.SpecTimeout(3*time.Second))

	ginkgo.It("releases the waiter and frees the slot when the snapshot callback panics", func(ctx ginkgo.SpecContext) {
		result := request(ctx)
		Expect(func() {
			_ = handoff.Drain(func() (semantics.Snapshot, error) { panic(callbackPanic) }, dispatch)
		}).To(PanicWith(BeIdenticalTo(callbackPanic)))
		Eventually(result).Should(Receive(BeFalse()))
		Expect(dispatched).To(BeZero())

		next := request(ctx)
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Eventually(next).Should(Receive(BeTrue()))
	}, ginkgo.SpecTimeout(3*time.Second))

	ginkgo.It("releases a started waiter after dispatch closes the handoff and panics", func(spec ginkgo.SpecContext) {
		ctx, cancel := context.WithCancel(spec)
		defer cancel()
		result := request(ctx)
		Expect(func() {
			_ = handoff.Drain(current, func(ui.ID, semantics.Action) bool {
				handoff.Close()
				cancel()
				panic(callbackPanic)
			})
		}).To(PanicWith(BeIdenticalTo(callbackPanic)))
		Eventually(result).Should(Receive(BeFalse()))
		Expect(handoff.Request(spec, id, action)).To(BeFalse())
	}, ginkgo.SpecTimeout(3*time.Second))

	ginkgo.It("preserves a replacement queued before the old snapshot callback panics", func(spec ginkgo.SpecContext) {
		ctx, cancel := context.WithCancel(spec)
		defer cancel()
		result := request(ctx)
		var next <-chan bool
		Expect(func() {
			_ = handoff.Drain(func() (semantics.Snapshot, error) {
				cancel()
				Eventually(result).Should(Receive(BeFalse()))
				next = request(spec)
				panic(callbackPanic)
			}, dispatch)
		}).To(PanicWith(BeIdenticalTo(callbackPanic)))
		Expect(dispatched).To(BeZero())
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Eventually(next).Should(Receive(BeTrue()))
	}, ginkgo.SpecTimeout(3*time.Second))

	ginkgo.It("refuses a request retired while reading permissions for the same local ID", func(ctx ginkgo.SpecContext) {
		result := request(ctx)
		var published ui.ID
		Expect(handoff.Drain(func() (semantics.Snapshot, error) {
			generation, err := handoff.RetireTree()
			Expect(err).NotTo(HaveOccurred())
			snapshot, err := current()
			published = snapshot.WithTreeGeneration(generation).Root()
			return snapshot, err
		}, dispatch)).To(Succeed())
		Eventually(result).Should(Receive(BeFalse()))
		Expect(dispatched).To(BeZero())

		next := make(chan bool, 1)
		go func() { next <- handoff.Request(ctx, published, action) }()
		Eventually(wakes).Should(Receive())
		Expect(handoff.Drain(current, dispatch)).To(Succeed())
		Eventually(next).Should(Receive(BeTrue()))
		Expect(dispatched).To(Equal(1))
	})

	ginkgo.It("refuses an action disabled in the snapshot read at drain time", func(ctx ginkgo.SpecContext) {
		result := request(ctx)
		Expect(handoff.Drain(func() (semantics.Snapshot, error) {
			return semantics.NewSnapshot([]semantics.Node{{ID: id, Role: semantics.RoleButton, Disabled: true}})
		}, dispatch)).To(Succeed())
		Eventually(result).Should(Receive(BeFalse()))
		Expect(dispatched).To(BeZero())
	})
})
