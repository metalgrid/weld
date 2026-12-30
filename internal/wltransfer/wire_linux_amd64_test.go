package wltransfer

import (
	"errors"
	"syscall"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestWaylandTransfer(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Wayland transfers")
}

type wireMarshalCall struct {
	proxy, iface           uintptr
	opcode, version, flags uint32
	words                  []uintptr
}

func fakeWire() *wire {
	w := &wire{
		display: unsafe.Pointer(new(byte)),
		token:   wireTokens.Add(1),
		watched: make(map[uintptr]struct{}),
		handle:  func(uintptr, uint32, arguments) {},
		wireABI: wireABI{
			disconnect:    func(unsafe.Pointer) {},
			displayError:  func(unsafe.Pointer) int32 { return 0 },
			addDispatcher: func(uintptr, uintptr, uintptr, uintptr) int32 { return 0 },
			proxyDestroy:  func(uintptr) {},
			proxyVersion:  func(uintptr) uint32 { return 3 },
		},
	}
	wireSessions.Store(w.token, w)
	DeferCleanup(w.close)
	return w
}

var _ = Describe("Wayland wire", func() {
	It("reports a missing ABI symbol without registering a null function", func() {
		w := &wire{wireABI: wireABI{lookup: func(string) (uintptr, error) {
			return 0, errors.New("not exported")
		}}}
		Expect(w.bind()).To(MatchError(ContainSubstring("resolve wl_display_connect: not exported")))
		Expect(w.connect).To(BeNil())
		w.close()
		Expect(w.wireABI.lookup).To(BeNil())
	})

	It("marshals constructors, requests, and destructors with their ABI arguments", func() {
		w := fakeWire()
		parent := uintptr(w.display)
		w.lookup = func(symbol string) (uintptr, error) {
			Expect(symbol).To(Equal("wl_data_device_interface"))
			return 900, nil
		}
		var calls []wireMarshalCall
		w.marshal = func(proxy uintptr, opcode uint32, iface uintptr, version, flags uint32, args *uintptr) uintptr {
			call := wireMarshalCall{proxy: proxy, opcode: opcode, iface: iface, version: version, flags: flags}
			if args != nil {
				call.words = append(call.words, unsafe.Slice(args, 2)...)
			}
			calls = append(calls, call)
			return 100
		}
		var watched []uintptr
		w.addDispatcher = func(proxy, callback, implementation, data uintptr) int32 {
			Expect(callback).NotTo(BeZero())
			Expect(implementation).To(Equal(w.token))
			Expect(data).To(BeZero())
			watched = append(watched, proxy)
			return 0
		}
		var destroyed []uintptr
		w.proxyDestroy = func(proxy uintptr) { destroyed = append(destroyed, proxy) }

		proxy, err := w.create(parent, 1, "wl_data_device", 2, 0, 700)
		Expect(err).NotTo(HaveOccurred())
		Expect(proxy).To(Equal(uintptr(100)))
		Expect(w.watch(proxy)).To(Succeed()) // Idempotent.
		Expect(w.watch(200)).To(Succeed())   // Server-created offer.
		w.request(proxy, 1, 200, 17)
		w.destroy(proxy, 2)
		w.destroy(proxy, -1) // Already destroyed by the marshal flag.
		w.request(proxy, 1, 200, 17)
		w.destroy(200, -1)

		Expect(watched).To(Equal([]uintptr{100, 200}))
		Expect(calls).To(Equal([]wireMarshalCall{
			{proxy: parent, opcode: 1, iface: 900, version: 2, words: []uintptr{0, 700}},
			{proxy: 100, opcode: 1, version: 3, words: []uintptr{200, 17}},
			{proxy: 100, opcode: 2, version: 3, flags: 1},
		}))
		Expect(destroyed).To(Equal([]uintptr{200}))
	})

	It("rolls back a constructed proxy if installing the dispatcher fails", func() {
		w := fakeWire()
		w.lookup = func(string) (uintptr, error) { return 900, nil }
		w.marshal = func(uintptr, uint32, uintptr, uint32, uint32, *uintptr) uintptr { return 100 }
		w.addDispatcher = func(uintptr, uintptr, uintptr, uintptr) int32 { return -1 }
		var destroyed []uintptr
		w.proxyDestroy = func(proxy uintptr) { destroyed = append(destroyed, proxy) }

		proxy, err := w.create(uintptr(w.display), 1, "wl_registry", 1, 0)
		Expect(proxy).To(BeZero())
		Expect(err).To(MatchError(ContainSubstring("cannot watch proxy")))
		w.close()
		Expect(destroyed).To(Equal([]uintptr{100}))
	})

	It("rejects an unavailable constructor interface", func() {
		w := fakeWire()
		w.lookup = func(string) (uintptr, error) { return 0, errors.New("not exported") }
		proxy, err := w.create(uintptr(w.display), 1, "wl_registry", 1, 0)
		Expect(proxy).To(BeZero())
		Expect(err).To(MatchError(ContainSubstring("resolve wl_registry_interface")))
	})

	It("reuses one native callback without routing closed sessions to new sessions", func() {
		first, next := fakeWire(), fakeWire()
		var firstCallback, nextCallback uintptr
		first.addDispatcher = func(_, callback, _, _ uintptr) int32 {
			firstCallback = callback
			return 0
		}
		next.addDispatcher = func(_, callback, _, _ uintptr) int32 {
			nextCallback = callback
			return 0
		}
		const proxy = uintptr(100)
		Expect(first.watch(proxy)).To(Succeed())
		Expect(next.watch(proxy)).To(Succeed())
		Expect(nextCallback).To(Equal(firstCallback))

		// Use the C trampoline without a display or compositor.
		msg := &wlMessage{signature: unsafe.StringData("3u\x00")}
		slot := new(uintptr(17))
		var gotProxy, gotWord uintptr
		var gotOpcode uint32
		next.handle = func(p uintptr, opcode uint32, args arguments) {
			gotProxy, gotOpcode, gotWord = p, opcode, args.word(0)
		}
		staleToken := first.token
		first.close()
		result, _, _ := purego.SyscallN(firstCallback, staleToken, proxy, 5, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(slot)))
		Expect(int32(result)).To(Equal(int32(-1)))
		Expect(gotProxy).To(BeZero())
		result, _, _ = purego.SyscallN(nextCallback, next.token, proxy, 5, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(slot)))
		Expect(int32(result)).To(BeZero())
		Expect(gotProxy).To(Equal(proxy))
		Expect(gotOpcode).To(Equal(uint32(5)))
		Expect(gotWord).To(Equal(uintptr(17)))
		wToken := next.token
		next.destroy(proxy, -1)
		Expect(dispatchWire(wToken, proxy, 6, nil, nil)).To(Equal(int32(-1)))
	})

	It("releases remaining proxies before disconnecting and tolerates repeated close", func() {
		w := fakeWire()
		var calls []string
		w.proxyDestroy = func(uintptr) { calls = append(calls, "destroy") }
		w.disconnect = func(unsafe.Pointer) { calls = append(calls, "disconnect") }
		Expect(w.watch(100)).To(Succeed())
		w.close()
		w.close()
		Expect(calls).To(Equal([]string{"destroy", "disconnect"}))
		Expect(w.display == nil).To(BeTrue())
		Expect(w.flush()).To(MatchError(ContainSubstring("closed display")))
		Expect(w.roundtrip()).To(MatchError(ContainSubstring("closed display")))
	})

	It("reports display failures from roundtrip and flush", func() {
		w := fakeWire()
		w.displayRound = func(unsafe.Pointer) int32 { return -1 }
		w.displayFlush = func(unsafe.Pointer) int32 { return -1 }
		w.displayError = func(unsafe.Pointer) int32 { return int32(syscall.EPIPE) }
		Expect(errors.Is(w.roundtrip(), syscall.EPIPE)).To(BeTrue())
		Expect(errors.Is(w.flush(), syscall.EPIPE)).To(BeTrue())
	})
})

var _ = Describe("Wayland event arguments", func() {
	It("decodes 32-bit words and new proxy pointers with signature bounds", func() {
		slots := []uintptr{0xfeedface_00000042, 0x12345678_90abcdef}
		args := arguments{slots: unsafe.Pointer(unsafe.SliceData(slots)), signature: unsafe.StringData("12u?n\x00")}
		Expect(args.word(-1)).To(BeZero())
		Expect(args.word(0)).To(Equal(uintptr(0x42)))
		Expect(args.word(1)).To(Equal(slots[1]))
		Expect(args.word(2)).To(BeZero())
		Expect(arguments{}.word(0)).To(BeZero())
	})

	It("returns owned text only for strings terminated within the byte limit", func() {
		text := []byte("text\x00")
		slots := [2]*byte{unsafe.SliceData(text), nil}
		args := arguments{slots: unsafe.Pointer(&slots), signature: unsafe.StringData("s?s\x00")}
		value, ok := args.text(0, 5)
		Expect(ok).To(BeTrue())
		text[0] = 'T'
		Expect(value).To(Equal("text"))
		for _, tc := range []struct{ index, limit int }{{0, 4}, {0, 0}, {-1, 5}, {1, 5}, {2, 5}} {
			value, ok := args.text(tc.index, tc.limit)
			Expect(ok).To(BeFalse())
			Expect(value).To(BeEmpty())
		}
		args.signature = unsafe.StringData("o\x00")
		_, ok = args.text(0, 5)
		Expect(ok).To(BeFalse())
	})
})
