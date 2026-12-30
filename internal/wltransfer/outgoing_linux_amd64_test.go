package wltransfer

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/sys/unix"
)

var _ = Describe("outgoing drag writers", func() {
	var sender *outgoing
	var wake chan struct{}
	var notify func()

	pipe := func() (*os.File, int) {
		var fds [2]int
		Expect(unix.Pipe2(fds[:], unix.O_CLOEXEC|unix.O_NONBLOCK)).To(Succeed())
		r := os.NewFile(uintptr(fds[0]), "drag test reader")
		DeferCleanup(r.Close)
		Expect(r.SetReadDeadline(time.Now().Add(pipeTestTimeout))).To(Succeed())
		return r, fds[1]
	}

	expectResult := func(o *outgoing, confirmed bool, action ui.DragAction, want ui.DragResult) {
		GinkgoHelper()
		result, ready := o.result(confirmed, action)
		Expect(ready).To(BeTrue())
		Expect(result).To(Equal(want))
	}

	BeforeEach(func() {
		sender = new(outgoing)
		DeferCleanup(sender.close)
		wake = make(chan struct{}, 8)
		notify = func() { wake <- struct{}{} }
	})

	It("waits for the writer and reports the confirmed action only after success", func() {
		r, fd := pipe()
		release := make(chan struct{})
		sender.send(fd, func(ctx context.Context, w io.Writer) error {
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
			_, err := io.WriteString(w, "payload")
			return err
		}, notify)
		_, ready := sender.result(true, ui.DragMove)
		Expect(ready).To(BeFalse())
		close(release)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(Equal([]byte("payload")))
		expectResult(sender, true, ui.DragMove, ui.DragResult{Status: ui.DragCompleted, Action: ui.DragMove})
	})

	It("fails confirmation with no send and reports a clean cancellation otherwise", func() {
		result, ready := sender.result(true, ui.DragMove)
		Expect(ready).To(BeTrue())
		Expect(result.Status).To(Equal(ui.DragFailed))
		Expect(result.Action).To(Equal(ui.DragNone))
		Expect(result.Err).To(MatchError(ContainSubstring("no outbound drag send")))
		expectResult(sender, false, ui.DragMove, ui.DragResult{Status: ui.DragCancelled})
	})

	It("accepts an empty send but refuses an invalid confirmed action", func() {
		r, fd := pipe()
		sender.send(fd, func(context.Context, io.Writer) error { return nil }, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(BeEmpty())
		expectResult(sender, true, ui.DragCopy, ui.DragResult{Status: ui.DragCompleted, Action: ui.DragCopy})
		result, ready := sender.result(true, ui.DragCopy|ui.DragMove)
		Expect(ready).To(BeTrue())
		Expect(result.Status).To(Equal(ui.DragFailed))
		Expect(result.Action).To(Equal(ui.DragNone))
		Expect(result.Err).To(MatchError(ContainSubstring("invalid outbound drag action")))
	})

	It("marks an active send unconfirmed and cancels without waiting for it", func() {
		r, fd := pipe()
		started := make(chan struct{})
		canceled := make(chan error, 1)
		sender.send(fd, func(ctx context.Context, _ io.Writer) error {
			close(started)
			<-ctx.Done()
			canceled <- ctx.Err()
			return ctx.Err()
		}, notify)
		Eventually(started).WithTimeout(pipeTestTimeout).Should(BeClosed())
		expectResult(sender, false, ui.DragMove, ui.DragResult{Status: ui.DragUnconfirmed})
		Eventually(canceled).WithTimeout(pipeTestTimeout).Should(Receive(MatchError(context.Canceled)))
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(BeEmpty())
	})

	It("remembers a partial write even when a timed-out provider ignores the writer error", func() {
		r, fd := pipe()
		capacity, err := unix.FcntlInt(uintptr(fd), unix.F_GETPIPE_SZ, 0)
		Expect(err).NotTo(HaveOccurred())
		sender.send(fd, func(_ context.Context, w io.Writer) error {
			_, _ = w.Write(make([]byte, 3*capacity))
			return nil
		}, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(HaveLen(capacity))
		result, ready := sender.result(true, ui.DragMove)
		Expect(ready).To(BeTrue())
		Expect(result.Status).To(Equal(ui.DragFailed))
		Expect(result.Action).To(Equal(ui.DragNone))
		Expect(result.Err).To(MatchError(ContainSubstring("outbound drag send failed")))
		expectResult(sender, false, ui.DragMove, ui.DragResult{Status: ui.DragUnconfirmed})
	})

	It("fails when a provider swallows a pipe write error", func() {
		var fds [2]int
		Expect(unix.Pipe2(fds[:], unix.O_CLOEXEC)).To(Succeed())
		Expect(unix.Close(fds[0])).To(Succeed())
		sender.send(fds[1], func(_ context.Context, w io.Writer) error {
			_, _ = io.WriteString(w, "payload")
			return nil
		}, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		result, ready := sender.result(true, ui.DragMove)
		Expect(ready).To(BeTrue())
		Expect(result.Status).To(Equal(ui.DragFailed))
		Expect(result.Action).To(Equal(ui.DragNone))
		Expect(result.Err).To(MatchError("wltransfer: outbound drag send failed"))
		expectResult(sender, false, ui.DragMove, ui.DragResult{Status: ui.DragCancelled})
	})

	It("closes the descriptor and fails confirmation when no provider is supplied", func() {
		r, fd := pipe()
		sender.send(fd, nil, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(BeEmpty())
		result, ready := sender.result(true, ui.DragMove)
		Expect(ready).To(BeTrue())
		Expect(result.Status).To(Equal(ui.DragFailed))
		Expect(result.Action).To(Equal(ui.DragNone))
		Expect(result.Err).To(MatchError("wltransfer: outbound drag send failed"))
	})

	DescribeTable("keeps application values out of the result", func(panics bool) {
		r, fd := pipe()
		cause := errors.New("private application value")
		sender.send(fd, func(context.Context, io.Writer) error {
			if panics {
				panic(cause)
			}
			return cause
		}, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(BeEmpty())
		result, ready := sender.result(true, ui.DragMove)
		Expect(ready).To(BeTrue())
		Expect(result.Status).To(Equal(ui.DragFailed))
		Expect(result.Action).To(Equal(ui.DragNone))
		Expect(result.Err).To(MatchError("wltransfer: outbound drag send failed"))
		Expect(errors.Is(result.Err, cause)).To(BeFalse())
	},
		Entry("on error", false),
		Entry("on panic", true),
	)

	It("limits writers across gestures and frees their slots after cleanup", func() {
		senders := []*outgoing{sender, new(outgoing)}
		DeferCleanup(senders[1].close)
		started := make(chan struct{}, 4)
		provider := func(ctx context.Context, _ io.Writer) error {
			started <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		}
		for i := range 4 {
			_, fd := pipe()
			senders[i%len(senders)].send(fd, provider, notify)
		}
		for range 4 {
			Eventually(started).WithTimeout(pipeTestTimeout).Should(Receive())
		}
		r, fd := pipe()
		rejected := new(outgoing)
		DeferCleanup(rejected.close)
		rejected.send(fd, provider, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(started).NotTo(Receive())
		Expect(io.ReadAll(r)).To(BeEmpty())
		result, ready := rejected.result(true, ui.DragMove)
		Expect(ready).To(BeTrue())
		Expect(result.Status).To(Equal(ui.DragFailed))
		Expect(result.Action).To(Equal(ui.DragNone))
		Expect(result.Err).To(MatchError(ContainSubstring("too many outbound drag writers")))

		for _, current := range senders {
			current.close()
		}
		for range 4 {
			Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		}
		r, fd = pipe()
		fresh := new(outgoing)
		DeferCleanup(fresh.close)
		fresh.send(fd, func(context.Context, io.Writer) error { return nil }, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(BeEmpty())
		expectResult(fresh, true, ui.DragCopy, ui.DragResult{Status: ui.DragCompleted, Action: ui.DragCopy})
	})

	It("closes late descriptors without invoking their providers", func() {
		sender.close()
		sender.close()
		r, fd := pipe()
		called := make(chan struct{}, 1)
		sender.send(fd, func(context.Context, io.Writer) error {
			called <- struct{}{}
			return nil
		}, notify)
		Eventually(wake).WithTimeout(pipeTestTimeout).Should(Receive())
		Expect(io.ReadAll(r)).To(BeEmpty())
		Expect(called).NotTo(Receive())
	})
})
