package wltransfer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/sys/unix"
)

const pipeTestTimeout = 2 * time.Second

var _ = Describe("reading a transfer pipe", func() {
	DescribeTable("returns only complete input within the limit", func(input string, limit int64, wantErr error) {
		r, w, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = r.Close(); _ = w.Close() })
		fd := r.Fd()
		_, err = io.WriteString(w, input)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.Close()).To(Succeed())

		ctx, cancel := context.WithTimeout(context.Background(), pipeTestTimeout)
		defer cancel()
		data, err := readPipe(ctx, r, limit)
		if wantErr == nil {
			Expect(err).NotTo(HaveOccurred())
			Expect(string(data)).To(Equal(input))
		} else {
			Expect(err).To(MatchError(wantErr))
			Expect(err.Error()).NotTo(ContainSubstring(input))
			Expect(data).To(BeNil())
		}
		_, err = unix.FcntlInt(fd, unix.F_GETFD, 0)
		Expect(err).To(MatchError(unix.EBADF))
	},
		Entry("accepts EOF exactly at the limit", "data", int64(4), nil),
		Entry("accepts empty input at a zero limit", "", int64(0), nil),
		Entry("accepts a limit as large as MaxInt64", "data", int64(math.MaxInt64), nil),
		Entry("refuses oversized input without disclosing it", "private", int64(6), errPipeLimit),
		Entry("rejects a negative limit", "data", int64(-1), os.ErrInvalid),
	)

	It("rejects excess input without waiting for the peer to close", func() {
		r, w, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = r.Close(); _ = w.Close() })
		_, err = io.WriteString(w, "private")
		Expect(err).NotTo(HaveOccurred())
		ctx, cancel := context.WithTimeout(context.Background(), pipeTestTimeout)
		defer cancel()
		data, err := readPipe(ctx, r, 0)
		Expect(err).To(MatchError(errPipeLimit))
		Expect(data).To(BeNil())
		_, err = io.WriteString(w, "more")
		Expect(err).To(MatchError(unix.EPIPE))
	})

	It("cancels without a deadline while waiting for EOF at the limit", func() {
		r, w, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = r.Close(); _ = w.Close() })
		// Observing the descriptor puts the read end back into blocking mode.
		fd := r.Fd()
		capacity, err := unix.FcntlInt(fd, unix.F_GETPIPE_SZ, 0)
		Expect(err).NotTo(HaveOccurred())
		payload := bytes.Repeat([]byte("x"), capacity+1)
		Expect(w.SetWriteDeadline(time.Now().Add(pipeTestTimeout))).To(Succeed())

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		type result struct {
			data []byte
			err  error
		}
		done := make(chan result, 1)
		go func() {
			data, err := readPipe(ctx, r, int64(len(payload)))
			done <- result{data, err}
		}()
		// The write cannot finish until the helper has consumed some bytes.
		_, err = w.Write(payload)
		Expect(err).NotTo(HaveOccurred())
		cancel()
		var got result
		Eventually(done).WithTimeout(pipeTestTimeout).Should(Receive(&got))
		Expect(got.err).To(MatchError(context.Canceled))
		Expect(got.data).To(BeNil())
		_, err = unix.FcntlInt(fd, unix.F_GETFD, 0)
		Expect(err).To(MatchError(unix.EBADF))
	})

	It("honors a deadline when the writer is idle", func() {
		r, w, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = r.Close(); _ = w.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := readPipe(ctx, r, 1)
			done <- err
		}()
		Eventually(done).WithTimeout(pipeTestTimeout).Should(Receive(MatchError(context.DeadlineExceeded)))
		_, err = io.WriteString(w, "data")
		Expect(err).To(MatchError(unix.EPIPE))
	})
})

var _ = Describe("writing a transfer pipe", func() {
	var reader *os.File
	var fd, capacity int

	BeforeEach(func() {
		var fds [2]int
		Expect(unix.Pipe2(fds[:], unix.O_CLOEXEC|unix.O_NONBLOCK)).To(Succeed())
		reader = os.NewFile(uintptr(fds[0]), "test reader")
		fd = fds[1]
		DeferCleanup(func() { _ = reader.Close() })
		// A received Wayland write fd need not be nonblocking.
		Expect(unix.SetNonblock(fd, false)).To(Succeed())
		var err error
		capacity, err = unix.FcntlInt(uintptr(fd), unix.F_GETPIPE_SZ, 0)
		Expect(err).NotTo(HaveOccurred())
		Expect(reader.SetReadDeadline(time.Now().Add(pipeTestTimeout))).To(Succeed())
	})

	AfterEach(func() {
		_, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
		if err == nil {
			_ = unix.Close(fd)
		}
		Expect(err).To(MatchError(unix.EBADF))
	})

	It("finishes a partial write through backpressure and closes at EOF", func() {
		ctx, cancel := context.WithTimeout(context.Background(), pipeTestTimeout)
		defer cancel()
		payload := bytes.Repeat([]byte("abc"), capacity)
		done := make(chan error, 1)
		go func() {
			done <- writePipe(ctx, fd, func(_ context.Context, w io.Writer) error {
				_, err := w.Write(payload)
				return err
			})
		}()
		var first [1]byte
		_, err := io.ReadFull(reader, first[:])
		Expect(err).NotTo(HaveOccurred())
		Expect(done).NotTo(Receive())
		rest, err := io.ReadAll(reader)
		Expect(err).NotTo(HaveOccurred())
		Expect(append(first[:], rest...)).To(Equal(payload))
		Eventually(done).WithTimeout(pipeTestTimeout).Should(Receive(BeNil()))
	})

	DescribeTable("unblocks a partially completed write", func(peerCloses bool, wantErr error) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		payload := make([]byte, 3*capacity)
		counts := make(chan int, 1)
		done := make(chan error, 1)
		go func() {
			done <- writePipe(ctx, fd, func(_ context.Context, w io.Writer) error {
				n, err := w.Write(payload)
				counts <- n
				return err
			})
		}()
		var first [1]byte
		_, err := io.ReadFull(reader, first[:])
		Expect(err).NotTo(HaveOccurred())
		if peerCloses {
			Expect(reader.Close()).To(Succeed())
		} else {
			cancel()
		}
		Eventually(done).WithTimeout(pipeTestTimeout).Should(Receive(MatchError(wantErr)))
		Expect(counts).To(Receive(And(BeNumerically(">", 0), BeNumerically("<", len(payload)))))
	},
		Entry("when canceled without a deadline", false, context.Canceled),
		Entry("when the reader closes early", true, unix.EPIPE),
	)

	It("honors a deadline when the reader does not drain the pipe", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		payload := make([]byte, 3*capacity)
		done := make(chan error, 1)
		go func() {
			done <- writePipe(ctx, fd, func(_ context.Context, w io.Writer) error {
				_, err := w.Write(payload)
				return err
			})
		}()
		Eventually(done).WithTimeout(pipeTestTimeout).Should(Receive(MatchError(context.DeadlineExceeded)))
	})

	It("closes a descriptor without calling the producer if already canceled", func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		called := false
		err := writePipe(ctx, fd, func(context.Context, io.Writer) error {
			called = true
			return nil
		})
		Expect(err).To(MatchError(context.Canceled))
		Expect(called).To(BeFalse())
		data, err := io.ReadAll(reader)
		Expect(err).NotTo(HaveOccurred())
		Expect(data).To(BeEmpty())
	})

	It("does not put producer error text in the transfer error", func() {
		cause := errors.New("private clipboard content")
		ctx, cancel := context.WithTimeout(context.Background(), pipeTestTimeout)
		defer cancel()
		err := writePipe(ctx, fd, func(context.Context, io.Writer) error { return cause })
		Expect(err).To(MatchError(cause))
		Expect(err).To(MatchError("wltransfer: pipe write failed"))
	})
})
