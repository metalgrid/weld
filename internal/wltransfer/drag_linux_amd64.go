package wltransfer

import (
	"crypto/rand"
	"os"
	"slices"
	"unsafe"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/sys/unix"
)

// A fresh marker identifies the offer, but does not authorize the drop.
// Commit only when the compositor sends our receiving pipe back to the
// source on this connection. The Go value never enters a pipe.
type localDrag struct {
	id                                         uint64
	source, origin, offer, destination, serial uintptr
	marker                                     string
	at                                         ui.Point
	actions, chosen                            ui.DragAction
	pipe                                       *os.File
	released                                   bool
}

func (c *Client) Start(surface uintptr, data ui.DragData) uint64 {
	if c.failed != nil || c.emit == nil || surface == 0 || surface != c.focus || c.press == 0 || c.active.source != 0 || data.Value == nil {
		return 0
	}
	actions := data.Actions
	if actions == 0 {
		actions = ui.DragCopy
	}
	if actions & ^(ui.DragCopy|ui.DragMove) != 0 {
		return 0
	}
	source, err := c.w.create(c.manager, 0, "wl_data_source", 3, 0)
	if err != nil {
		return 0
	}
	c.next++
	marker := "application/x-weld-" + rand.Text()
	c.active = localDrag{id: c.next, source: source, origin: surface, marker: marker, actions: actions}
	c.w.request(source, 0, uintptr(unsafe.Pointer(unsafe.StringData(marker+"\x00"))))
	c.w.request(source, 2, uintptr(actions))
	c.w.request(c.device, 0, source, surface, 0, c.press)
	c.press = 0
	if c.w.flush() != nil {
		c.Cancel(c.next)
		return 0
	}
	return c.next
}

func (c *Client) Choose(surface uintptr, id uint64, choice ui.DropChoice) {
	d := &c.active
	if d.id != id || d.destination != surface || d.offer == 0 || d.pipe != nil || d.released {
		return
	}
	action := choice.Action
	if action != ui.DragCopy && action != ui.DragMove || action&d.actions == 0 || choice.Format != "" {
		action = 0
	}
	if d.chosen == action {
		return
	}
	d.chosen = action
	if action == 0 {
		c.w.request(d.offer, 0, d.serial, 0)
	} else {
		c.w.request(d.offer, 0, d.serial, uintptr(unsafe.Pointer(unsafe.StringData(d.marker+"\x00"))))
	}
	c.w.request(d.offer, 4, uintptr(action), uintptr(action))
}

func (c *Client) Finish(id uint64, committed bool) {
	d := &c.active
	if d.id != id || id == 0 {
		return
	}
	if committed && d.released && d.offer != 0 {
		c.w.request(d.offer, 3)
	}
	c.Cancel(id)
}

func (c *Client) Cancel(id uint64) {
	d := &c.active
	if d.id != id || id == 0 {
		return
	}
	if d.pipe != nil {
		d.pipe.Close()
	}
	c.w.destroy(d.offer, 2)
	c.w.destroy(d.source, 1)
	*d = localDrag{}
}

func (c *Client) abort() {
	d := c.active
	if d.id != 0 {
		c.Cancel(d.id)
		c.emit(d.origin, drag.Event{ID: d.id, Phase: drag.Cancel})
	}
}

func (c *Client) leave() {
	d := &c.active
	if d.offer == 0 || d.pipe != nil || d.released {
		return
	}
	c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Leave})
	c.w.destroy(d.offer, 2)
	d.offer, d.destination, d.chosen = 0, 0, 0
}

func position(a arguments, i int) ui.Point {
	return ui.Point{X: float32(int32(a.word(i))) / 256, Y: float32(int32(a.word(i+1))) / 256}
}

func (c *Client) enter(a arguments) {
	c.leave()
	offer := a.word(4)
	formats := c.formats[offer]
	delete(c.formats, offer)
	d := &c.active
	if d.source == 0 || d.offer != 0 || a.word(1) == 0 || !slices.Contains(formats, d.marker) {
		c.w.destroy(offer, 2)
		return
	}
	d.offer, d.destination, d.serial, d.at = offer, a.word(1), a.word(0), position(a, 2)
	c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Enter, At: d.at})
}

func (c *Client) drop() {
	d := &c.active
	if d.offer == 0 || d.pipe != nil || d.released {
		return
	}
	if d.chosen == 0 {
		c.abort()
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		c.abort()
		return
	}
	d.pipe = r
	c.w.request(d.offer, 1, uintptr(unsafe.Pointer(unsafe.StringData(d.marker+"\x00"))), w.Fd())
	w.Close()
	if c.w.flush() != nil {
		c.abort()
	}
}

func (c *Client) sourceEvent(op uint32, a arguments) {
	d := &c.active
	switch op {
	case 1:
		fd := int(a.word(1))
		defer unix.Close(fd)
		mime, ok := a.text(0, 256)
		if !ok || mime != d.marker || d.pipe == nil {
			return
		}
		var reader, writer unix.Stat_t
		if unix.Fstat(int(d.pipe.Fd()), &reader) != nil || unix.Fstat(fd, &writer) != nil || reader.Dev != writer.Dev || reader.Ino != writer.Ino {
			return
		}
		d.pipe.Close()
		d.pipe = nil
		d.released = true
		c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Release, At: d.at})
	case 2, 4:
		c.abort()
	}
}
