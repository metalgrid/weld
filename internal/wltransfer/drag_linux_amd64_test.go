package wltransfer

import (
	"os"
	"runtime"
	"unsafe"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/sys/unix"
)

var _ = Describe("Private Wayland handoff", func() {
	var c *Client
	var phases []drag.Phase
	var last drag.Event
	var finished bool
	var sent int
	BeforeEach(func() {
		phases = nil
		finished = false
		sent = -1
		w := fakeWire()
		c = &Client{w: w, device: 11, manager: 12, focus: 21, press: 42, formats: make(map[uintptr][]string), emit: func(_ uintptr, e drag.Event) { last = e; phases = append(phases, e.Phase) }}
		for _, proxy := range []uintptr{11, 12, 13} {
			Expect(w.watch(proxy)).To(Succeed())
		}
		w.lookup = func(string) (uintptr, error) { return 900, nil }
		w.displayFlush = func(unsafe.Pointer) int32 { return 0 }
		w.marshal = func(proxy uintptr, op uint32, iface uintptr, version, flags uint32, args *uintptr) uintptr {
			if iface != 0 {
				return 14
			}
			if proxy == 13 && op == 3 {
				finished = true
			}
			if proxy == 13 && op == 1 {
				var err error
				sent, err = unix.Dup(int(unsafe.Slice(args, 2)[1]))
				Expect(err).NotTo(HaveOccurred())
			}
			return 0
		}
		DeferCleanup(func() {
			c.Cancel(c.active.id)
			if sent >= 0 {
				unix.Close(sent)
			}
		})
	})
	enter := func(marker string) {
		c.formats[13] = []string{marker}
		words := []uintptr{10, 22, 384, 512, 13}
		c.deviceEvent(1, arguments{slots: unsafe.Pointer(&words[0]), signature: unsafe.StringData("uoffo\x00")})
	}
	send := func(fd int) {
		mime := c.active.marker + "\x00"
		words := []uintptr{uintptr(unsafe.Pointer(unsafe.StringData(mime))), uintptr(fd)}
		c.sourceEvent(1, arguments{slots: unsafe.Pointer(&words[0]), signature: unsafe.StringData("sh\x00")})
		runtime.KeepAlive(mime)
	}
	It("routes one drop when two data devices receive the same gesture", func() {
		c.trailing = 15
		c.formats[13] = []string{"text/plain"}
		c.formats[16] = []string{"text/plain"}
		Expect(c.w.watch(16)).To(Succeed())
		words := []uintptr{10, 22, 384, 512, 13}
		args := arguments{slots: unsafe.Pointer(&words[0]), signature: unsafe.StringData("uoffo\x00")}
		c.routeDevice(c.trailing, 1, args)
		words[4] = 16
		c.routeDevice(c.device, 1, args)
		c.routeDevice(c.device, 2, arguments{})
		c.Choose(22, last.ID, ui.DropChoice{Action: ui.DragCopy, Format: ui.DropText})
		c.routeDevice(c.device, 4, arguments{})
		Expect(phases).To(Equal([]drag.Phase{drag.Enter}))
		c.routeDevice(c.trailing, 4, arguments{})
		Expect(phases).To(Equal([]drag.Phase{drag.Enter, drag.Receive}))
		Expect(c.w.watched).NotTo(HaveKey(uintptr(16)))
	})
	It("rejects a compositor move for a copy-only target before reading", func() {
		c.offers = map[uintptr]offerActions{13: {allowed: ui.DragCopy | ui.DragMove, advertised: true, selected: ui.DragMove, actionKnown: true}}
		enter("text/uri-list")
		c.Choose(22, last.ID, ui.DropChoice{Action: ui.DragCopy, Format: ui.DropFiles})
		c.drop()
		Expect(phases).To(Equal([]drag.Phase{drag.Enter, drag.Cancel}))
		Expect(sent).To(Equal(-1))
		Expect(finished).To(BeFalse())
	})
	It("keeps an already confirmed write when the watchdog also fires", func() {
		id := c.Start(21, ui.DragData{Text: "test"})
		expired := make(chan struct{})
		close(expired)
		c.active.expired = expired
		c.active.writes = &outgoing{started: true, written: 4}
		c.active.performed = true
		c.sourceEvent(4, arguments{})
		Expect(last.ID).To(Equal(id))
		Expect(last.Result).To(Equal(ui.DragResult{Action: ui.DragCopy, Status: ui.DragCompleted}))
	})
	It("does not revoke a queued private release on late protocol events", func() {
		id := c.Start(21, ui.DragData{Value: 123})
		enter(c.active.marker)
		c.Choose(22, id, ui.DropChoice{Action: ui.DragCopy})
		c.drop()
		send(sent)
		sent = -1
		c.sourceEvent(2, arguments{})
		c.Drain()
		Expect(phases).To(Equal([]drag.Phase{drag.Enter, drag.Release}))
		c.Finish(id, true)
		Expect(finished).To(BeTrue())
	})
	It("reads a foreign offer only after the target confirms its limit", func() {
		enter("text/plain")
		Expect(last.Offer.HasText()).To(BeTrue())
		id := last.ID
		c.Choose(22, id, ui.DropChoice{Action: ui.DragCopy, Format: ui.DropText})
		Expect(sent).To(Equal(-1))
		c.drop()
		c.leave()
		Expect(last.Phase).To(Equal(drag.Receive))
		Expect(sent).To(Equal(-1))
		c.Receive(22, id, 4)
		Expect(sent).To(BeNumerically(">=", 0))
		_, err := unix.Write(sent, []byte("test"))
		Expect(err).NotTo(HaveOccurred())
		unix.Close(sent)
		sent = -1
		Eventually(func() drag.Phase { c.Drain(); return last.Phase }).Should(Equal(drag.Release))
		Expect(last.Data).To(Equal([]byte("test")))
		Expect(finished).To(BeFalse())
		c.Finish(id, true)
		Expect(finished).To(BeTrue())
	})
	It("rejects oversized data without finishing the offer", func() {
		enter("text/plain")
		id := last.ID
		c.Choose(22, id, ui.DropChoice{Action: ui.DragCopy, Format: ui.DropText})
		c.drop()
		c.Receive(22, id, 2)
		_, err := unix.Write(sent, []byte("test"))
		Expect(err).NotTo(HaveOccurred())
		Eventually(func() drag.Phase { c.Drain(); return last.Phase }).Should(Equal(drag.Cancel))
		Expect(finished).To(BeFalse())
	})
	It("never guesses move for an ambiguous external completion", func() {
		id := c.Start(21, ui.DragData{Text: "test", Actions: ui.DragCopy | ui.DragMove})
		Expect(id).NotTo(BeZero())
		r, w, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		defer r.Close()
		fd, err := unix.Dup(int(w.Fd()))
		w.Close()
		Expect(err).NotTo(HaveOccurred())
		mime := "text/plain\x00"
		words := []uintptr{uintptr(unsafe.Pointer(unsafe.StringData(mime))), uintptr(fd)}
		c.sourceEvent(1, arguments{slots: unsafe.Pointer(&words[0]), signature: unsafe.StringData("sh\x00")})
		runtime.KeepAlive(mime)
		var buf [4]byte
		n, err := r.Read(buf[:])
		Expect(err).NotTo(HaveOccurred())
		Expect(string(buf[:n])).To(Equal("test"))
		c.sourceEvent(3, arguments{})
		c.sourceEvent(4, arguments{})
		Eventually(func() drag.Phase { c.Drain(); return last.Phase }).Should(Equal(drag.Complete))
		Expect(last.Result.Status).To(Equal(ui.DragUnconfirmed))
		Expect(last.Result.Action).To(Equal(ui.DragNone))
	})
	It("requires the pressed surface and rejects a different marker", func() {
		data := ui.DragData{Value: 123}
		Expect(c.Start(22, data)).To(BeZero())
		Expect(c.Start(21, data)).NotTo(BeZero())
		enter("application/x-weld-other")
		Expect(phases).To(BeEmpty())
		Expect(c.w.watched).NotTo(HaveKey(uintptr(13)))
	})
	It("requires the matching pipe before release, even with a matching MIME name", func() {
		id := c.Start(21, ui.DragData{Value: 123})
		enter(c.active.marker)
		Expect(c.active.at).To(Equal(ui.Point{X: 1.5, Y: 2}))
		c.Choose(22, id, ui.DropChoice{Action: ui.DragCopy})
		c.drop()
		Expect(sent).To(BeNumerically(">=", 0))
		c.leave()
		r, w, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		defer r.Close()
		defer w.Close()
		other, err := unix.Dup(int(w.Fd()))
		Expect(err).NotTo(HaveOccurred())
		send(other)
		Expect(phases).To(Equal([]drag.Phase{drag.Enter}))
		send(sent)
		sent = -1
		Expect(phases).To(Equal([]drag.Phase{drag.Enter, drag.Release}))
		Expect(finished).To(BeFalse())
		c.Finish(id, true)
		Expect(finished).To(BeTrue())
		Expect(c.active.id).To(BeZero())
	})
	It("does not finish a cancelled transfer or reuse the press serial", func() {
		data := ui.DragData{Value: 123}
		id := c.Start(21, data)
		enter(c.active.marker)
		c.Choose(22, id, ui.DropChoice{Action: ui.DragMove})
		c.drop()
		Expect(phases).To(Equal([]drag.Phase{drag.Enter, drag.Cancel}))
		Expect(c.Start(21, data)).To(BeZero())
		Expect(finished).To(BeFalse())
	})
})
