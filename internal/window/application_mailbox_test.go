package window

import (
	"errors"

	"github.com/metalgrid/weld/internal/mailbox"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Application mailbox", func() {
	It("keeps two close slots independent and FIFO across queue wrap", func() {
		wakes := 0
		wake := &applicationWake{signal: func() error { wakes++; return nil }}
		m := applicationMailbox{wake: wake}
		other := applicationMailbox{wake: wake}
		noop := func() error { return nil }
		unexpected := func() error { return errors.New("unexpected callback") }

		// Advance the head so the last close action lands across the wrap.
		Expect(m.Post(noop)).To(Succeed())
		Expect(wake.consume()).To(Equal(uint64(1)))
		Expect(m.Drain()).To(BeFalse())

		var ran, want []int
		record := func(id int) func() error {
			want = append(want, id)
			return func() error { ran = append(ran, id); return nil }
		}

		Expect(m.Post(record(0))).To(Succeed())
		first := record(1)
		Expect(m.PostClose(func() error {
			Expect(first()).To(Succeed())
			Expect(m.PostClose(func() error { ran = append(ran, 259); return nil })).To(Succeed())
			Expect(m.PostClose(unexpected)).To(MatchError(mailbox.ErrFull))
			return nil
		})).To(Succeed())
		for i := range 255 {
			Expect(m.Post(record(i + 2))).To(Succeed())
		}
		Expect(m.Post(unexpected)).To(MatchError(mailbox.ErrFull))
		Expect(m.PostCompletion(record(257))).To(Succeed())
		Expect(m.PostCompletion(unexpected)).To(MatchError(mailbox.ErrFull))
		Expect(m.PostClose(record(258))).To(Succeed())
		Expect(m.PostClose(unexpected)).To(MatchError(mailbox.ErrFull))

		otherRan := false
		Expect(other.Post(func() error { otherRan = true; return nil })).To(Succeed())
		Expect(m.Drain()).To(BeFalse())
		Expect(ran).To(BeEmpty())
		Expect(wakes).To(Equal(2))
		Expect(wake.consume()).To(Equal(uint64(2)))
		for i := 0; i < len(want); i += applicationCallbackBatch {
			Expect(m.Drain()).To(BeFalse())
			Expect(ran).To(Equal(want[:min(i+applicationCallbackBatch, len(want))]))
			if i == 0 {
				Expect(other.Drain()).To(BeFalse())
				Expect(otherRan).To(BeTrue())
			}
		}
		Expect(m.ready()).To(BeFalse())
		Expect(m.hasPending()).To(BeTrue())
		Expect(wakes).To(Equal(3))
		Expect(wake.consume()).To(Equal(uint64(3)))
		Expect(m.Drain()).To(BeFalse())
		Expect(ran).To(Equal(append(want, 259)))
		Expect(m.queue).To(BeZero())
	})

	It("does not reserve a close slot when its wake fails", func() {
		var wakeErr error
		wake := &applicationWake{signal: func() error { return wakeErr }}
		m := applicationMailbox{wake: wake}
		unexpected := func() error { return errors.New("unexpected callback") }
		Expect(m.PostClose(nil)).To(MatchError(mailbox.ErrNilCallback))
		Expect(wake.consume()).To(BeZero())
		var ran []int
		Expect(m.PostClose(func() error { ran = append(ran, 1); return nil })).To(Succeed())
		Expect(wake.consume()).To(Equal(uint64(1)))
		wakeErr = errors.New("platform wake failed")
		Expect(m.PostClose(unexpected)).To(MatchError(wakeErr))
		Expect(wake.consume()).To(BeZero())
		wakeErr = nil
		Expect(m.PostClose(func() error { ran = append(ran, 2); return nil })).To(Succeed())
		Expect(m.PostClose(unexpected)).To(MatchError(mailbox.ErrFull))
		Expect(m.Drain()).To(BeFalse())
		Expect(ran).To(Equal([]int{1}))
		Expect(wake.consume()).To(Equal(uint64(2)))
		Expect(m.Drain()).To(BeFalse())
		Expect(ran).To(Equal([]int{1, 2}))
		Expect(m.Close()).To(Succeed())
		Expect(m.PostClose(unexpected)).To(MatchError(mailbox.ErrClosed))
	})

	It("bounds pending work and the callbacks claimed by a single turn", func() {
		wakes, called := 0, 0
		m := applicationMailbox{wake: &applicationWake{signal: func() error { wakes++; return nil }}}
		for range applicationMailboxCapacity {
			Expect(m.Post(func() error { called++; return nil })).To(Succeed())
		}
		Expect(m.Post(func() error { return nil })).To(MatchError(mailbox.ErrFull))
		Expect(wakes).To(Equal(1))
		Expect(m.Drain()).To(BeFalse())
		Expect(called).To(BeZero())

		Expect(m.hasPending()).To(BeTrue())
		Expect(m.ready()).To(BeFalse())
		Expect(m.wake.consume()).To(Equal(uint64(1)))
		Expect(m.wake.consume()).To(BeZero())
		Expect(m.Drain()).To(BeFalse())
		Expect(called).To(Equal(applicationCallbackBatch))
		Expect(m.ready()).To(BeTrue())
		Expect(m.Close()).To(Succeed())
		Expect(m.hasPending()).To(BeFalse())
		Expect(m.Drain()).To(BeTrue())
		Expect(called).To(Equal(applicationCallbackBatch))
		Expect(m.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
	})
})
