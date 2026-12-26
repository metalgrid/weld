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
})
