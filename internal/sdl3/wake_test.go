package sdl3

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL event wakeups", func() {
	It("blocks on an idle dummy window until a goroutine wakes it", withIdleEventPlatform(func(p *Platform) {
		const delay = 30 * time.Millisecond
		posted := make(chan error, 1)
		watchdogDone := make(chan struct{})
		watchdog := time.AfterFunc(2*time.Second, func() {
			defer close(watchdogDone)
			var raw sdl.Event
			*(*sdl.EventType)(unsafe.Pointer(&raw)) = sdl.EventQuit
			sdl.PushEvent(&raw)
		})
		defer func() {
			if !watchdog.Stop() {
				<-watchdogDone
			}
		}()

		start := time.Now()
		go func() {
			time.Sleep(delay)
			posted <- p.Wake()
		}()
		result, err := p.WaitEvent()
		elapsed := time.Since(start)
		Expect(<-posted).To(Succeed())
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(EventResult{Wake: true}))
		Expect(elapsed).To(BeNumerically(">=", delay))
		Expect(elapsed).To(BeNumerically("<", 2*time.Second))
		expectTimedEvent(p, time.Millisecond, EventResult{}, false)
	}))

	It("coalesces concurrent requests and can rearm after each dequeue", withIdleEventPlatform(func(p *Platform) {
		var wg sync.WaitGroup
		posts := make(chan error, 32)
		for range cap(posts) {
			wg.Go(func() { posts <- p.Wake() })
		}
		wg.Wait()
		close(posts)
		for err := range posts {
			Expect(err).NotTo(HaveOccurred())
		}
		result, ok := p.PollEventResult()
		Expect(ok).To(BeTrue())
		Expect(result).To(Equal(EventResult{Wake: true}))
		expectTimedEvent(p, time.Millisecond, EventResult{}, false)

		// Allow the next producer to race with the main thread entering SDL's
		// wait. A post on either side of that boundary must be consumed.
		for range 32 {
			posted := make(chan error, 1)
			go func() { posted <- p.Wake() }()
			result, ok, err := p.WaitEventTimeout(time.Second)
			Expect(<-posted).To(Succeed())
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeTrue())
			Expect(result).To(Equal(EventResult{Wake: true}))
		}
	}))

	It("reports a full native queue and can post again after capacity returns", withIdleEventPlatform(func(p *Platform) {
		// SDL caps the queue at 65,535 events. Fill it in one native call.
		var events [1 << 16]sdl.Event
		for i := range events {
			*(*sdl.EventType)(unsafe.Pointer(&events[i])) = sdl.EventQuit
		}
		Expect(sdl.PeepEvents(&events[0], int32(len(events)), sdl.AddEvent, sdl.EventFirst, sdl.EventLast)).To(BeNumerically("<", len(events)))
		Expect(p.Wake()).To(MatchError(ContainSubstring("sdl3: queue wake event:")))
		sdl.FlushEvent(sdl.EventQuit)
		Expect(p.Wake()).To(Succeed())
		expectTimedEvent(p, time.Second, EventResult{Wake: true}, true)
	}))

	It("can race shutdown without sending wakes to the next Platform", withIdleEventPlatform(func(p *Platform) {
		Expect(p.Wake()).To(Succeed()) // Leave a wake pending through shutdown.
		const producers = 8
		var wg sync.WaitGroup
		ready := make(chan struct{}, producers)
		results := make(chan error, producers)
		for range producers {
			wg.Go(func() {
				ready <- struct{}{}
				for {
					if err := p.Wake(); err != nil {
						results <- err
						return
					}
					runtime.Gosched()
				}
			})
		}
		for range producers {
			<-ready
		}
		closeErr := p.Close()
		wg.Wait()
		close(results)
		Expect(closeErr).NotTo(HaveOccurred())
		for err := range results {
			Expect(err).To(MatchError(ContainSubstring("Platform is closed")))
		}

		next, err := NewPlatform("next event owner", 64, 48)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(next.Close()).To(Succeed()) }()
		// Drain native startup events without flushing a potentially stale wake.
		for {
			result, ok := next.PollEventResult()
			if !ok {
				break
			}
			Expect(result.Wake).To(BeFalse())
		}
		Expect(p.Wake()).To(MatchError(ContainSubstring("Platform is closed")))
		expectTimedEvent(next, 5*time.Millisecond, EventResult{}, false)
		Expect(next.Wake()).To(Succeed())
		_, ok := p.PollEvent()
		Expect(ok).To(BeFalse(), "the closed Platform cannot consume the next owner's wake")
		expectTimedEvent(next, time.Second, EventResult{Wake: true}, true)
	}))
})
