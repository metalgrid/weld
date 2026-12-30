package wltransfer

import (
	"context"
	"io"
	"os"
	"strings"
	"time"
	"unsafe"

	"github.com/metalgrid/weld/internal/editor"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/sys/unix"
)

var _ = Describe("Wayland clipboard selection", func() {
	const (
		manager = uintptr(10)
		device  = uintptr(20)
		offer   = uintptr(30)
		serial  = uintptr(42)
	)
	var (
		w         *wire
		s         selection
		next      uintptr
		calls     []wireMarshalCall
		advertise map[uintptr][]string
		receive   func(string, int)
	)

	BeforeEach(func() {
		w = fakeWire()
		s = selection{}
		next = 100
		calls = nil
		advertise = make(map[uintptr][]string)
		receive = nil
		for _, proxy := range []uintptr{manager, device, offer} {
			Expect(w.watch(proxy)).To(Succeed())
		}
		w.lookup = func(symbol string) (uintptr, error) {
			Expect(symbol).To(Equal("wl_data_source_interface"))
			return 900, nil
		}
		w.displayFlush = func(unsafe.Pointer) int32 { return 0 }
		w.displayRound = func(unsafe.Pointer) int32 { Fail("clipboard must not dispatch the display queue"); return -1 }
		w.marshal = func(proxy uintptr, opcode uint32, iface uintptr, version, flags uint32, args *uintptr) uintptr {
			call := wireMarshalCall{proxy: proxy, opcode: opcode, iface: iface, version: version, flags: flags}
			defer func() { calls = append(calls, call) }()
			switch {
			case flags == marshalDestroy:
				Expect(args).To(BeNil())
			case iface != 0:
				Expect(*args).To(BeZero())
				next++
				return next
			case proxy == device:
				call.words = append(call.words, unsafe.Slice(args, 2)...)
			default:
				arg := arguments{slots: unsafe.Pointer(args), signature: unsafe.StringData("sh\x00")}
				mime, ok := arg.text(0, 256)
				Expect(ok).To(BeTrue())
				if opcode == 0 {
					advertise[proxy] = append(advertise[proxy], mime)
				} else {
					Expect(opcode).To(Equal(uint32(1)))
					Expect(receive).NotTo(BeNil())
					receive(mime, int(arg.word(1)))
				}
			}
			return 0
		}
		DeferCleanup(func() { s.close(w) })
	})

	It("uses UTF-8 before plain text and destroys only selection offers", func() {
		const second = offer + 1
		const drag = offer + 2
		Expect(w.watch(second)).To(Succeed())
		Expect(w.watch(drag)).To(Succeed())
		s.changed(w, offer, []string{selectionPlain, selectionUTF8})
		receive = func(mime string, fd int) {
			Expect(mime).To(Equal(selectionUTF8))
			_, err := unix.Write(fd, []byte("clipboard ✓"))
			Expect(err).NotTo(HaveOccurred())
		}
		Expect(s.read(w)).To(Equal("clipboard ✓"))

		s.changed(w, second, []string{selectionPlain})
		receive = func(mime string, _ int) { Expect(mime).To(Equal(selectionPlain)) }
		Expect(s.read(w)).To(BeEmpty())
		s.changed(w, 0, nil)
		_, err := s.read(w)
		Expect(err).To(MatchError(ContainSubstring("no clipboard selection")))
		Expect(calls[1]).To(Equal(wireMarshalCall{proxy: offer, opcode: 2, version: 3, flags: marshalDestroy}))
		Expect(calls[3]).To(Equal(wireMarshalCall{proxy: second, opcode: 2, version: 3, flags: marshalDestroy}))
		Expect(w.watched).To(HaveKey(drag))
	})

	It("refuses an offer that does not advertise text", func() {
		s.changed(w, offer, []string{"text/uri-list"})
		_, err := s.read(w)
		Expect(err).To(MatchError(ContainSubstring("does not offer text")))
		Expect(calls).To(BeEmpty())
	})

	DescribeTable("rejects malformed or oversized text without exposing the payload", func(payload, want string) {
		Expect(s.write(w, manager, device, serial, payload)).To(MatchError(ContainSubstring(want)))
		Expect(calls).To(BeEmpty())
		s.changed(w, offer, []string{selectionUTF8})
		receive = func(_ string, fd int) {
			// Simulate libwayland duplicating the descriptor at marshal time.
			dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 3)
			Expect(err).NotTo(HaveOccurred())
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), pipeTestTimeout)
				defer cancel()
				_ = writePipe(ctx, dup, func(_ context.Context, w io.Writer) error {
					_, err := io.WriteString(w, payload)
					return err
				})
			}()
		}
		text, err := s.read(w)
		Expect(text).To(BeEmpty())
		Expect(err).To(MatchError(And(ContainSubstring(want), Not(ContainSubstring("private")))))
	},
		Entry("embedded NUL", "private\x00value", "contains NUL"),
		Entry("invalid UTF-8", "private\xff", "not UTF-8"),
		Entry("more than the byte limit", "private"+strings.Repeat("x", editor.ClipboardLimit), "exceeds"),
	)

	It("times out an idle sender and closes the receive pipe", func() {
		s.changed(w, offer, []string{selectionUTF8})
		var dup int
		receive = func(_ string, fd int) {
			var err error
			dup, err = unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 3)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(func() { _ = unix.Close(dup) })
		}
		text, err := s.read(w)
		Expect(text).To(BeEmpty())
		Expect(err).To(MatchError(context.DeadlineExceeded))
		_, err = unix.Write(dup, []byte("private"))
		Expect(err).To(MatchError(unix.EPIPE))
	})

	It("pastes local text without dispatching and distinguishes echoed source generations", func() {
		Expect(s.write(w, manager, device, serial, "first")).To(Succeed())
		first := next
		Expect(calls[0]).To(Equal(wireMarshalCall{proxy: manager, iface: 900, version: 3}))
		Expect(advertise[first]).To(ConsistOf(selectionUTF8, selectionPlain, HavePrefix("application/x-weld-selection-")))
		Expect(calls[4]).To(Equal(wireMarshalCall{proxy: device, opcode: 1, version: 3, words: []uintptr{first, serial}}))
		Expect(s.read(w)).To(Equal("first"))
		Expect(s.write(w, manager, device, serial+1, "second")).To(Succeed())
		second := next
		Expect(s.read(w)).To(Equal("second"))
		Expect(w.watched).To(HaveKey(first))

		// The older source can still receive requests while replacement is in flight.
		r, args := selectionSendPipe(selectionPlain)
		Expect(s.event(w, first, 1, args)).To(BeTrue())
		Expect(io.ReadAll(r)).To(Equal([]byte("first")))
		s.changed(w, offer, advertise[first])
		Expect(s.read(w)).To(Equal("first"))
		Expect(s.event(w, first, 2, arguments{})).To(BeTrue())
		Expect(w.watched).NotTo(HaveKey(first))
		_, err := s.read(w)
		Expect(err).To(MatchError(ContainSubstring("source is no longer available")))

		nextOffer := offer + 1
		Expect(w.watch(nextOffer)).To(Succeed())
		s.changed(w, nextOffer, advertise[second])
		Expect(s.read(w)).To(Equal("second"))
		// The server may publish an external offer before it cancels our source.
		external := offer + 2
		Expect(w.watch(external)).To(Succeed())
		s.changed(w, external, []string{selectionUTF8})
		receive = func(_ string, fd int) {
			_, err := unix.Write(fd, []byte("external"))
			Expect(err).NotTo(HaveOccurred())
		}
		Expect(s.read(w)).To(Equal("external"))
		Expect(s.event(w, second, 2, arguments{})).To(BeTrue())
		Expect(s.read(w)).To(Equal("external"))
		Expect(s.event(w, first, 2, arguments{})).To(BeFalse())
	})

	It("does not publish a new source when a serial, device, or flush is invalid", func() {
		Expect(s.write(w, manager, device, 0, "private")).To(MatchError(ContainSubstring("input serial")))
		Expect(s.write(w, manager, device+1, serial, "private")).To(MatchError(ContainSubstring("no owned clipboard data device")))
		Expect(calls).To(BeEmpty())
		Expect(s.write(w, manager, device, serial, "original")).To(Succeed())
		w.displayFlush = func(unsafe.Pointer) int32 { return -1 }
		Expect(s.write(w, manager, device, serial+1, "private")).To(MatchError(ContainSubstring("set clipboard selection")))
		Expect(calls[len(calls)-1]).To(Equal(wireMarshalCall{proxy: next, opcode: 1, version: 3, flags: marshalDestroy}))
		Expect(s.read(w)).To(Equal("original"))
	})

	It("bounds outstanding sources and releases them on close", func() {
		for i := range selectionSourceLimit {
			Expect(s.write(w, manager, device, serial+uintptr(i), "text")).To(Succeed())
		}
		Expect(s.write(w, manager, device, serial, "private")).To(MatchError(ContainSubstring("too many pending clipboard sources")))
		s.changed(w, offer, advertise[next])
		s.close(w)
		Expect(w.watched).To(HaveLen(2)) // Manager and device belong to the caller.
		Expect(s.event(w, next, 2, arguments{})).To(BeFalse())
		_, err := s.read(w)
		Expect(err).To(MatchError(ContainSubstring("no clipboard selection")))
	})

	It("closes unexpected send FDs and bounds asynchronous writers under backpressure", func() {
		Expect(s.write(w, manager, device, serial, strings.Repeat("x", editor.ClipboardLimit))).To(Succeed())
		r, args := selectionSendPipe("text/uri-list")
		Expect(s.event(w, next, 1, args)).To(BeTrue())
		Expect(io.ReadAll(r)).To(BeEmpty())

		var readers []*os.File
		for range selectionWriterLimit {
			r, args := selectionSendPipe(selectionUTF8)
			readers = append(readers, r)
			Expect(s.event(w, next, 1, args)).To(BeTrue())
		}
		r, args = selectionSendPipe(selectionUTF8)
		Expect(s.event(w, next, 1, args)).To(BeTrue())
		Expect(io.ReadAll(r)).To(BeEmpty())
		Expect(len(s.writers)).To(Equal(selectionWriterLimit))
		s.close(w)
		for _, reader := range readers {
			data, err := io.ReadAll(reader)
			Expect(err).NotTo(HaveOccurred())
			Expect(len(data)).To(BeNumerically("<", editor.ClipboardLimit))
		}
		Eventually(func() int { return len(s.writers) }).Should(BeZero())
	})
})

func selectionSendPipe(mime string) (*os.File, arguments) {
	var fds [2]int
	Expect(unix.Pipe2(fds[:], unix.O_CLOEXEC|unix.O_NONBLOCK)).To(Succeed())
	reader := os.NewFile(uintptr(fds[0]), "selection test reader")
	DeferCleanup(func() { _ = reader.Close() })
	Expect(reader.SetReadDeadline(time.Now().Add(pipeTestTimeout))).To(Succeed())
	// Use a typed pointer field to keep MIME storage live across fake dispatch.
	slots := &struct {
		mime *byte
		fd   int64
	}{unsafe.StringData(mime + "\x00"), int64(fds[1])}
	return reader, arguments{slots: unsafe.Pointer(slots), signature: unsafe.StringData("sh\x00")}
}
