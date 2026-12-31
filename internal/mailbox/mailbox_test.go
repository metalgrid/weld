package mailbox

import (
	"errors"
	"sync"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestMailbox(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Mailbox Suite")
}

var _ = Describe("Mailbox", func() {
	var (
		m        *Mailbox
		notify   chan struct{}
		wakeErr  error
		wakeCall int
	)
	noop := func() error { return nil }
	unexpected := func() error { return errors.New("unexpected callback") }

	BeforeEach(func() {
		// Model the platform queue: a pending notification absorbs a wake,
		// but once consumed, the next successful wake enqueues a new one.
		notify = make(chan struct{}, 1)
		wakeErr = nil
		wakeCall = 0
		m = New(func() error {
			wakeCall++
			if wakeErr != nil {
				return wakeErr
			}
			select {
			case notify <- struct{}{}:
			default:
			}
			return nil
		})
	})

	It("rejects nil callbacks and drains an empty mailbox", func() {
		Expect(m.Post(nil)).To(MatchError(ErrNilCallback))
		Expect(wakeCall).To(BeZero())
		quit, err := m.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(quit).To(BeFalse())
	})

	It("bounds concurrent producers and preserves their FIFO order", func() {
		const producers, perProducer = 8, 64
		accepted := make([]int, producers)
		rejected := make(chan error, producers*perProducer)
		var ran []int
		var wg sync.WaitGroup
		for producer := range producers {
			wg.Go(func() {
				for i := range perProducer {
					if err := m.Post(func() error {
						ran = append(ran, producer*perProducer+i)
						return nil
					}); err != nil {
						rejected <- err
						return
					}
					accepted[producer]++
				}
			})
		}
		wg.Wait()
		close(rejected)
		for err := range rejected {
			Expect(err).To(MatchError(ErrFull))
		}
		Expect(wakeCall).To(Equal(256))
		Expect(notify).To(Receive())
		Expect(notify).NotTo(Receive())
		quit, err := m.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(quit).To(BeFalse())
		Expect(ran).To(HaveLen(256))
		seen := make([]int, producers)
		for _, id := range ran {
			producer, i := id/perProducer, id%perProducer
			Expect(i).To(Equal(seen[producer]))
			seen[producer]++
		}
		Expect(seen).To(Equal(accepted))
		Expect(m.queue).To(BeZero())
	})

	It("keeps two close slots independent and FIFO across queue wrap", func() {
		// Advance the head so the last close action lands across the wrap.
		Expect(m.Post(noop)).To(Succeed())
		Expect(notify).To(Receive())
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
			Expect(m.PostClose(unexpected)).To(MatchError(ErrFull))
			return nil
		})).To(Succeed())
		for i := range 255 {
			Expect(m.Post(record(i + 2))).To(Succeed())
		}
		Expect(m.Post(unexpected)).To(MatchError(ErrFull))
		Expect(m.PostCompletion(record(257))).To(Succeed())
		Expect(m.PostCompletion(unexpected)).To(MatchError(ErrFull))
		Expect(m.PostClose(record(258))).To(Succeed())
		Expect(m.PostClose(unexpected)).To(MatchError(ErrFull))

		Expect(notify).To(Receive())
		Expect(m.Drain()).To(BeFalse())
		Expect(ran).To(Equal(want))
		Expect(notify).To(Receive())
		Expect(m.Drain()).To(BeFalse())
		Expect(ran).To(Equal(append(want, 259)))
		Expect(m.queue).To(BeZero())
	})

	It("does not reserve a close slot when its wake fails", func() {
		Expect(m.PostClose(nil)).To(MatchError(ErrNilCallback))
		Expect(wakeCall).To(BeZero())
		var ran []int
		Expect(m.PostClose(func() error { ran = append(ran, 1); return nil })).To(Succeed())
		wakeErr = errors.New("platform wake failed")
		Expect(m.PostClose(unexpected)).To(MatchError(wakeErr))
		wakeErr = nil
		Expect(m.PostClose(func() error { ran = append(ran, 2); return nil })).To(Succeed())
		Expect(m.PostClose(unexpected)).To(MatchError(ErrFull))
		Expect(notify).To(Receive())
		Expect(m.Drain()).To(BeFalse())
		Expect(ran).To(Equal([]int{1, 2}))
		m.Stop()
		Expect(m.PostClose(unexpected)).To(MatchError(ErrClosed))
	})

	It("rolls back only the failed post and releases its reference", func() {
		var ran []int
		Expect(m.Post(func() error { ran = append(ran, 1); return nil })).To(Succeed())
		failure := errors.New("platform wake failed")
		wakeErr = failure
		Expect(m.Post(unexpected)).To(MatchError(failure))
		wakeErr = nil
		Expect(m.Post(func() error { ran = append(ran, 2); return nil })).To(Succeed())
		Expect(notify).To(Receive())
		quit, err := m.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(quit).To(BeFalse())
		Expect(ran).To(Equal([]int{1, 2}))
		Expect(m.queue).To(BeZero())
	})

	It("does not expose a failed publication to an already-awake UI thread", func() {
		waking := make(chan struct{})
		release := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(release) })
		DeferCleanup(unblock)
		failure := errors.New("platform wake failed")
		m = New(func() error {
			close(waking)
			<-release
			return failure
		})
		posted := make(chan error, 1)
		go func(box *Mailbox) { posted <- box.Post(unexpected) }(m)
		Eventually(waking).Should(BeClosed())

		draining := make(chan struct{})
		drained := make(chan error, 1)
		go func(box *Mailbox) {
			close(draining)
			_, err := box.Drain()
			drained <- err
		}(m)
		Eventually(draining).Should(BeClosed())
		Consistently(drained).ShouldNot(Receive())
		unblock()
		Eventually(posted).Should(Receive(MatchError(failure)))
		Eventually(drained).Should(Receive(Succeed()))
		Expect(m.queue).To(BeZero())
	})

	It("permits unqueued claims until a close wake succeeds", func() {
		Expect(m.Claim()).To(BeTrue())
		Expect(wakeCall).To(BeZero())
		wakeErr = errors.New("platform wake failed")
		Expect(m.Close()).To(MatchError(wakeErr))
		Expect(m.Claim()).To(BeTrue())
		wakeErr = nil
		Expect(m.Close()).To(Succeed())
		Expect(m.Claim()).To(BeFalse())
	})

	It("preserves queued work after a failed close and allows a retry", func() {
		ran := false
		Expect(m.Post(func() error { ran = true; return nil })).To(Succeed())
		failure := errors.New("platform wake failed")
		wakeErr = failure
		Expect(m.Close()).To(MatchError(failure))
		Expect(notify).To(Receive())
		quit, err := m.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(quit).To(BeFalse())
		Expect(ran).To(BeTrue())

		wakeErr = nil
		Expect(m.Close()).To(Succeed())
		Expect(notify).To(Receive())
		quit, err = m.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(quit).To(BeTrue())
	})

	It("closes at capacity and notifies only for the first successful close", func() {
		for range 256 {
			Expect(m.Post(unexpected)).To(Succeed())
		}
		Expect(m.Close()).To(Succeed())
		Expect(m.Close()).To(Succeed())
		Expect(m.Post(noop)).To(MatchError(ErrClosed))
		Expect(wakeCall).To(Equal(257))
		Expect(notify).To(Receive())
		quit, err := m.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(quit).To(BeTrue())
		Expect(m.queue).To(BeZero())
	})

	It("keeps reentrant posts for the next turn and wakes that turn", func() {
		ran := 0
		var postAgain func() error
		postAgain = func() error {
			ran++
			return m.Post(postAgain)
		}
		Expect(m.Post(postAgain)).To(Succeed())
		Expect(m.Post(func() error {
			Expect(ran).To(Equal(1))
			return nil
		})).To(Succeed())
		for want := 1; want <= 260; want++ {
			Expect(notify).To(Receive())
			quit, err := m.Drain()
			Expect(err).NotTo(HaveOccurred())
			Expect(quit).To(BeFalse())
			Expect(ran).To(Equal(want))
		}
		m.Stop()
		Expect(m.queue).To(BeZero())
	})

	It("allows a callback to close and cancel both the batch and newly queued work", func() {
		Expect(m.Post(func() error {
			Expect(m.Post(unexpected)).To(Succeed())
			Expect(m.Close()).To(Succeed())
			Expect(m.Post(noop)).To(MatchError(ErrClosed))
			return nil
		})).To(Succeed())
		Expect(m.Post(unexpected)).To(Succeed())
		Expect(notify).To(Receive())
		quit, err := m.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(quit).To(BeTrue())
		Expect(m.queue).To(BeZero())
	})

	It("stops on callback failure and discards both the batch and newly queued work", func() {
		failure := errors.New("callback failed")
		Expect(m.Post(func() error {
			Expect(m.Post(unexpected)).To(Succeed())
			return failure
		})).To(Succeed())
		Expect(m.Post(unexpected)).To(Succeed())
		Expect(notify).To(Receive())
		quit, err := m.Drain()
		Expect(err).To(MatchError(failure))
		Expect(quit).To(BeFalse())
		Expect(m.queue).To(BeZero())
		Expect(m.Post(noop)).To(MatchError(ErrClosed))
		Expect(m.Close()).To(Succeed())
		Expect(wakeCall).To(Equal(3))
	})

	DescribeTable("cancels work while a callback is in progress",
		func(stop bool) {
			started := make(chan struct{})
			resume := make(chan struct{})
			DeferCleanup(func() {
				select {
				case <-resume:
				default:
					close(resume)
				}
			})
			Expect(m.Post(func() error {
				close(started)
				<-resume
				return nil
			})).To(Succeed())
			for range 255 {
				Expect(m.Post(unexpected)).To(Succeed())
			}
			Expect(notify).To(Receive())
			type result struct {
				quit bool
				err  error
			}
			done := make(chan result, 1)
			go func() {
				quit, err := m.Drain()
				done <- result{quit, err}
			}()
			Eventually(started).Should(BeClosed())
			// Exactly the callback already started has freed its slot.
			Expect(m.Post(unexpected)).To(Succeed())
			Expect(m.Post(noop)).To(MatchError(ErrFull))
			wakeErr = errors.New("wake unavailable during teardown")
			if stop {
				m.Stop()
				m.Stop()
				Expect(m.Close()).To(Succeed())
				Expect(wakeCall).To(Equal(257))
			} else {
				Expect(m.Close()).To(MatchError(wakeErr))
				Expect(m.Post(noop)).To(MatchError(ErrFull))
				wakeErr = nil
				Expect(m.Close()).To(Succeed())
				Expect(wakeCall).To(Equal(259))
			}
			Expect(m.queue).To(BeZero())
			Expect(m.Post(noop)).To(MatchError(ErrClosed))
			close(resume)
			Eventually(done).Should(Receive(Equal(result{quit: true})))
		},
		Entry("on unconditional stop without another platform wake", true),
		Entry("on a graceful close only after its wake succeeds", false),
	)
})
