package wltransfer

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

const marshalDestroy uint32 = 1 // WL_MARSHAL_FLAG_DESTROY

// wire owns the connection and the proxies on which it installs a dispatcher.
// Calls and event handlers for a wire run on its owner's thread. Once the
// display is handed off, the owner of the event loop dispatches its queue.
type wire struct {
	wireABI
	display unsafe.Pointer
	library uintptr
	token   uintptr
	watched map[uintptr]struct{}
	handle  func(proxy uintptr, opcode uint32, args arguments)
}

type wireABI struct {
	connect       func(*byte) unsafe.Pointer
	disconnect    func(unsafe.Pointer)
	displayError  func(unsafe.Pointer) int32
	displayRound  func(unsafe.Pointer) int32
	displayFlush  func(unsafe.Pointer) int32
	addDispatcher func(proxy, callback, implementation, data uintptr) int32
	marshal       func(proxy uintptr, opcode uint32, iface uintptr, version, flags uint32, args *uintptr) uintptr
	proxyDestroy  func(uintptr)
	proxyVersion  func(uintptr) uint32
	lookup        func(string) (uintptr, error)
}

var (
	wireSessions sync.Map // Native session token -> *wire.
	wireTokens   atomic.Uintptr

	// purego cannot release callbacks. Reuse one without capturing a session.
	wireCallback = sync.OnceValues(func() (callback uintptr, err error) {
		defer func() {
			if failure := recover(); failure != nil {
				err = fmt.Errorf("wltransfer: register native dispatcher: %v", failure)
			}
		}()
		return purego.NewCallback(dispatchWire), nil
	})
)

func openWire(handle func(proxy uintptr, opcode uint32, args arguments)) (*wire, error) {
	if handle == nil {
		return nil, errors.New("wltransfer: no event handler")
	}
	library, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("wltransfer: load libwayland-client: %w", err)
	}
	w := &wire{library: library, watched: make(map[uintptr]struct{}), handle: handle}
	w.lookup = func(name string) (uintptr, error) { return purego.Dlsym(library, name) }
	if err := w.bind(); err != nil {
		w.close()
		return nil, err
	}
	w.display = w.connect(nil)
	if w.display == nil {
		w.close()
		return nil, errors.New("wltransfer: cannot connect to the Wayland display")
	}
	w.token = wireTokens.Add(1)
	wireSessions.Store(w.token, w)
	return w, nil
}

func (w *wireABI) bind() error {
	for _, binding := range []struct {
		name string
		fn   any
	}{
		{"wl_display_connect", &w.connect},
		{"wl_display_disconnect", &w.disconnect},
		{"wl_display_get_error", &w.displayError},
		{"wl_display_roundtrip", &w.displayRound},
		{"wl_display_flush", &w.displayFlush},
		{"wl_proxy_add_dispatcher", &w.addDispatcher},
		{"wl_proxy_marshal_array_flags", &w.marshal},
		{"wl_proxy_destroy", &w.proxyDestroy},
		{"wl_proxy_get_version", &w.proxyVersion},
	} {
		address, err := w.lookup(binding.name)
		if err != nil {
			return fmt.Errorf("wltransfer: resolve %s: %w", binding.name, err)
		}
		if address == 0 {
			return fmt.Errorf("wltransfer: null symbol %s", binding.name)
		}
		purego.RegisterFunc(binding.fn, address)
	}
	return nil
}

// create marshals a constructor. Its arguments include a zero word for the
// new ID. Pointer arguments must stay valid for the duration of the call.
//
//go:uintptrescapes
func (w *wire) create(parent uintptr, opcode uint32, iface string, version uint32, args ...uintptr) (uintptr, error) {
	if _, watched := w.watched[parent]; w.display == nil || (!watched && parent != uintptr(w.display)) {
		return 0, errors.New("wltransfer: no owned parent for constructor")
	}
	name := iface + "_interface"
	address, err := w.lookup(name)
	if err != nil {
		return 0, fmt.Errorf("wltransfer: resolve %s: %w", name, err)
	}
	if address == 0 {
		return 0, fmt.Errorf("wltransfer: null symbol %s", name)
	}
	proxy := w.marshal(parent, opcode, address, version, 0, unsafe.SliceData(args))
	// libwayland can allocate the proxy before discovering a marshalling error.
	if proxy == 0 {
		return 0, w.operationError("create " + iface)
	}
	if code := w.displayError(w.display); code > 0 {
		w.proxyDestroy(proxy)
		return 0, fmt.Errorf("wltransfer: create %s: %w", iface, syscall.Errno(code))
	}
	if err := w.watch(proxy); err != nil {
		w.proxyDestroy(proxy)
		return 0, err
	}
	return proxy, nil
}

// watch installs the dispatcher on an unowned server-created proxy or a newly
// constructed one. Ownership passes to the wire on success.
func (w *wire) watch(proxy uintptr) error {
	if w.display == nil || proxy == 0 {
		return errors.New("wltransfer: no proxy to watch")
	}
	if _, ok := w.watched[proxy]; ok {
		return nil
	}
	callback, err := wireCallback()
	if err != nil {
		return err
	}
	if w.addDispatcher(proxy, callback, w.token, 0) < 0 {
		return fmt.Errorf("wltransfer: cannot watch proxy %#x", proxy)
	}
	w.watched[proxy] = struct{}{}
	return nil
}

// request marshals a non-constructor on a watched proxy. Pointer arguments
// must stay valid for the duration of the call.
//
//go:uintptrescapes
func (w *wire) request(proxy uintptr, opcode uint32, args ...uintptr) {
	if _, ok := w.watched[proxy]; ok {
		w.marshal(proxy, opcode, 0, w.proxyVersion(proxy), 0, unsafe.SliceData(args))
	}
}

// destroy releases a watched proxy. A nonnegative opcode also sends the
// protocol destructor; -1 releases the local proxy only.
func (w *wire) destroy(proxy uintptr, opcode int) {
	if _, ok := w.watched[proxy]; !ok || opcode < -1 {
		return
	}
	delete(w.watched, proxy)
	if opcode == -1 {
		w.proxyDestroy(proxy)
		return
	}
	w.marshal(proxy, uint32(opcode), 0, w.proxyVersion(proxy), marshalDestroy, nil)
}

// roundtrip is for startup only, before handing off queue dispatch.
func (w *wire) roundtrip() error {
	if w.display == nil {
		return errors.New("wltransfer: cannot roundtrip a closed display")
	}
	if w.displayRound(w.display) < 0 {
		return w.operationError("roundtrip")
	}
	return nil
}

// flush sends buffered requests without reading the event queue.
func (w *wire) flush() error {
	if w.display == nil {
		return errors.New("wltransfer: cannot flush a closed display")
	}
	if w.displayFlush(w.display) < 0 {
		return w.operationError("flush")
	}
	return nil
}

func (w *wire) operationError(op string) error {
	if code := w.displayError(w.display); code > 0 {
		return fmt.Errorf("wltransfer: %s: %w", op, syscall.Errno(code))
	}
	return fmt.Errorf("wltransfer: %s failed", op)
}

// close runs after the event-loop owner has finished using the display. It
// releases any remaining local proxies even if the connection has failed.
func (w *wire) close() {
	if w.token != 0 {
		wireSessions.Delete(w.token)
		w.token = 0
	}
	if w.display != nil {
		for proxy := range w.watched {
			w.proxyDestroy(proxy)
		}
		w.disconnect(w.display)
		w.display = nil
	}
	clear(w.watched)
	w.handle = nil
	if w.library != 0 {
		_ = purego.Dlclose(w.library)
		w.library = 0
	}
	w.wireABI = wireABI{}
}

// wlMessage mirrors struct wl_message from wayland-util.h.
type wlMessage struct {
	name      *byte
	signature *byte
	types     unsafe.Pointer
}

func dispatchWire(token, proxy uintptr, opcode uint32, message *wlMessage, slots unsafe.Pointer) int32 {
	session, ok := wireSessions.Load(token)
	if !ok {
		return -1
	}
	w := session.(*wire)
	if _, ok := w.watched[proxy]; !ok {
		return -1
	}
	args := arguments{slots: slots}
	if message != nil {
		args.signature = message.signature
	}
	w.handle(proxy, opcode, args)
	return 0
}

// arguments borrows the libwayland union wl_argument array for the duration
// of the dispatch. Each slot is 8 bytes on Linux amd64.
type arguments struct {
	slots     unsafe.Pointer
	signature *byte
}

func (a arguments) slot(i int) (unsafe.Pointer, byte) {
	if i < 0 || a.slots == nil || a.signature == nil {
		return nil, 0
	}
	index := 0
	for p := unsafe.Pointer(a.signature); ; p = unsafe.Add(p, 1) {
		kind := *(*byte)(p)
		switch kind {
		case '?', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			// These qualify arguments but do not occupy a union slot.
		case 'i', 'u', 'f', 's', 'o', 'n', 'a', 'h':
			if index == i {
				return unsafe.Add(a.slots, index*8), kind
			}
			index++
		default:
			return nil, 0
		}
	}
}

func (a arguments) word(i int) uintptr {
	slot, kind := a.slot(i)
	switch kind {
	case 'i', 'u', 'f', 'h':
		return uintptr(*(*uint32)(slot))
	case 's', 'o', 'n', 'a':
		// The client resolves event new IDs to proxy pointers before dispatch.
		return *(*uintptr)(slot)
	default:
		return 0
	}
}

// text returns a Go-owned copy if the string terminates within limit bytes.
func (a arguments) text(i, limit int) (string, bool) {
	slot, kind := a.slot(i)
	if kind != 's' || limit <= 0 {
		return "", false
	}
	p := *(*unsafe.Pointer)(slot)
	if p == nil {
		return "", false
	}
	for n := range limit {
		if *(*byte)(unsafe.Add(p, n)) == 0 {
			return string(unsafe.Slice((*byte)(p), n)), true
		}
	}
	return "", false
}
