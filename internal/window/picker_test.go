package window

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/picker"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type pickerPlatform struct {
	fakePlatform
	parent string
}

func (p *pickerPlatform) PickerParent() string { return p.parent }

var _ = Describe("Window picker", func() {
	var w *window
	var h *Handle
	var p *pickerPlatform
	var calls atomic.Int32
	var wake chan struct{}
	BeforeEach(func() {
		p = &pickerPlatform{parent: "wayland:test"}
		wake = make(chan struct{}, 1024)
		w = newWindowWithMailbox(p, mailbox.New(func() error { wake <- struct{}{}; return nil }))
		h = &Handle{}
		h.core.Store(w)
		calls.Store(0)
		DeferCleanup(func() { w.mailbox.Stop(); w.picker.stop() })
	})
	drain := func() {
		GinkgoHelper()
		_, err := w.mailbox.Drain()
		Expect(err).NotTo(HaveOccurred())
	}
	It("rejects a second request and permits another in the callback", func() {
		started := make(chan string, 2)
		w.picker.open = func(ctx context.Context, parent string, dir bool) (string, error) {
			if dir {
				started <- parent + "/dir"
				return "", picker.ErrCancelled
			}
			started <- parent
			return "/tmp/one", nil
		}
		done := func(path string, err error) {
			calls.Add(1)
			Expect(err).To(MatchError(picker.ErrCancelled))
			Expect(path).To(BeEmpty())
		}
		Expect(h.Pick(false, func(path string, err error) {
			Expect(err).NotTo(HaveOccurred())
			Expect(path).To(Equal("/tmp/one"))
			Expect(h.Pick(true, done)).To(Succeed())
			calls.Add(1)
		})).To(Succeed())
		Expect(h.Pick(true, done)).To(MatchError(picker.ErrBusy))
		drain()
		Eventually(started).Should(Receive(Equal(p.parent)))
		Eventually(wake).Should(HaveLen(2))
		Expect(calls.Load()).To(BeZero())
		w.dirty = false
		drain()
		Expect(w.dirty).To(BeTrue())
		Expect(calls.Load()).To(Equal(int32(1)))
		drain()
		Eventually(started).Should(Receive(Equal(p.parent + "/dir")))
		Eventually(wake).Should(HaveLen(4))
		drain()
		Expect(calls.Load()).To(Equal(int32(2)))
		Expect(w.dirty).To(BeTrue())
	})
	It("does not launch a dialog without a parent", func() {
		p.parent = ""
		w.picker.open = func(context.Context, string, bool) (string, error) { return "", errors.New("unexpected open") }
		Expect(h.Pick(false, func(_ string, err error) { Expect(err).To(MatchError(picker.ErrUnavailable)); calls.Add(1) })).To(Succeed())
		Expect(calls.Load()).To(BeZero())
		drain()
		Expect(calls.Load()).To(Equal(int32(1)))
	})
	It("cancels the worker and discards a late result on teardown", func() {
		started := make(chan struct{})
		stopped := make(chan struct{})
		w.picker.open = func(ctx context.Context, _ string, _ bool) (string, error) {
			close(started)
			<-ctx.Done()
			close(stopped)
			return "/tmp/late", nil
		}
		Expect(h.Pick(true, func(string, error) { calls.Add(1) })).To(Succeed())
		drain()
		Eventually(started).Should(BeClosed())
		w.mailbox.Stop()
		w.picker.stop()
		Eventually(stopped).Should(BeClosed())
		Expect(h.Pick(false, func(string, error) {})).To(MatchError(mailbox.ErrClosed))
		drain()
		Expect(calls.Load()).To(BeZero())
	})
	It("discards a queued selection when the window closes before dispatch", func() {
		w.picker.open = func(context.Context, string, bool) (string, error) { return "/tmp/one", nil }
		Expect(h.Pick(false, func(string, error) { calls.Add(1) })).To(Succeed())
		drain()
		Eventually(wake).Should(HaveLen(2))
		Expect(h.Close()).To(Succeed())
		drain()
		Expect(calls.Load()).To(BeZero())
	})
	It("releases the busy flag on failed admission", func() {
		Expect(h.Pick(false, nil)).To(MatchError(mailbox.ErrNilCallback))
		for range 256 {
			Expect(h.Post(func() error { return nil })).To(Succeed())
		}
		Expect(h.Pick(true, func(string, error) {})).To(MatchError(mailbox.ErrFull))
		drain()
		Expect(h.Pick(false, func(string, error) {})).To(Succeed())
	})
	DescribeTable("reserves space for one completion without consuming ordinary capacity", func(shared bool) {
		var m windowMailbox
		aw := &applicationWake{signal: func() error { return nil }}
		if shared {
			m = &applicationMailbox{wake: aw}
		} else {
			m = mailbox.New(func() error { return nil })
		}
		for range 2 {
			for range 256 {
				Expect(m.Post(func() error { return nil })).To(Succeed())
			}
			Expect(m.PostCompletion(func() error { calls.Add(1); return nil })).To(Succeed())
			Expect(m.PostCompletion(func() error { return nil })).To(MatchError(mailbox.ErrFull))
			Expect(m.Post(func() error { return nil })).To(MatchError(mailbox.ErrFull))
			if shared {
				aw.consume()
			}
			for range 17 {
				_, err := m.Drain()
				Expect(err).NotTo(HaveOccurred())
			}
		}
		Expect(calls.Load()).To(Equal(int32(2)))
	}, Entry("standalone", false), Entry("shared", true))
	It("retries a transient wake failure without starting a second dialog", func() {
		var n atomic.Int32
		w.mailbox = mailbox.New(func() error {
			if n.Add(1) == 2 {
				return errors.New("temporary")
			}
			return nil
		})
		w.picker.open = func(context.Context, string, bool) (string, error) { return "/tmp/a", nil }
		Expect(h.Pick(false, func(string, error) { calls.Add(1) })).To(Succeed())
		drain()
		Eventually(n.Load, time.Second).Should(Equal(int32(3)))
		drain()
		Expect(calls.Load()).To(Equal(int32(1)))
	})
})
