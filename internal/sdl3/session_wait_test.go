package sdl3

import (
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL session event waiting", func() {
	It("waits for wakes and preserves poll and timeout semantics", withSDLSession(func(session *Session) {
		_, err := session.NewPlatform("first", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		_, err = session.NewPlatform("second", 64, 48, BackendRenderer)
		Expect(err).NotTo(HaveOccurred())
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)

		const timeout = 25 * time.Millisecond
		start := time.Now()
		event, ok, err := session.WaitEventTimeout(timeout)
		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeFalse())
		Expect(event).To(BeZero())
		Expect(time.Since(start)).To(BeNumerically(">=", timeout))
		Expect(time.Since(start)).To(BeNumerically("<", time.Second))

		event, ok, err = session.WaitEventTimeout(0)
		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeFalse())
		Expect(event).To(BeZero())

		Expect(session.Wake()).To(Succeed())
		event, err = session.WaitEvent()
		Expect(err).NotTo(HaveOccurred())
		expectSessionEvent(event, nil, EventResult{Wake: true}, false, false)

		start = time.Now()
		event, ok, err = session.WaitEventTimeout(time.Nanosecond)
		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeFalse())
		Expect(event).To(BeZero())
		Expect(time.Since(start)).To(BeNumerically(">=", time.Millisecond))

		event, ok, err = session.WaitEventTimeout(-time.Nanosecond)
		Expect(err).To(MatchError(ContainSubstring("event timeout out of range")))
		Expect(ok).To(BeFalse())
		Expect(event).To(BeZero())
	}))

	It("does not let a stale session consume a reopened session's wake", func() {
		withSDLSession(func(stale *Session) {
			Expect(stale.Close()).To(Succeed())
			next, err := OpenSession()
			Expect(err).NotTo(HaveOccurred())
			defer func() { Expect(next.Close()).To(Succeed()) }()
			Expect(next.Wake()).To(Succeed())

			event, ok := stale.PollEventResult()
			Expect(ok).To(BeFalse())
			Expect(event).To(BeZero())

			event, err = stale.WaitEvent()
			Expect(err).To(MatchError("sdl3: Session is closed"))
			Expect(event).To(BeZero())
			event, ok, err = stale.WaitEventTimeout(0)
			Expect(err).To(MatchError("sdl3: Session is closed"))
			Expect(ok).To(BeFalse())
			Expect(event).To(BeZero())

			event, err = next.WaitEvent()
			Expect(err).NotTo(HaveOccurred())
			expectSessionEvent(event, nil, EventResult{Wake: true}, false, false)
		})()
	})
})
