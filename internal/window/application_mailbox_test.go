package window

import (
	"github.com/metalgrid/weld/internal/mailbox"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Application mailbox", func() {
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
