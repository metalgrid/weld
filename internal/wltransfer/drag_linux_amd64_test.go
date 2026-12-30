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
	var finished bool
	var sent int
	BeforeEach(func() {
		phases = nil
		finished = false
		sent = -1
		w := fakeWire()
		c = &Client{w: w, device: 11, manager: 12, focus: 21, press: 42, formats: make(map[uintptr][]string), emit: func(_ uintptr, e drag.Event) { phases = append(phases, e.Phase) }}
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
