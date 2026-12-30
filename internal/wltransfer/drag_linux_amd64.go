package wltransfer

import (
	"context"
	"crypto/rand"
	"io"
	"maps"
	"os"
	"slices"
	"time"
	"unsafe"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/sys/unix"
)

type offerActions struct {
	allowed, selected       ui.DragAction
	advertised, actionKnown bool
}

// A transfer has a source only for a drag that started in this process.
// The destination changes as the pointer crosses window boundaries.
type transfer struct {
	id                   uint64
	source, origin       uintptr
	marker               string
	providers            map[string]func(context.Context, io.Writer) error
	writes               *outgoing
	localWrite           *outgoing
	localPipe            unix.Stat_t
	actions, action      ui.DragAction
	performed, confirmed bool

	offerActions
	offer, destination, serial uintptr
	receivingDevice            uintptr
	formats                    []string
	at                         ui.Point
	chosen                     ui.DragAction
	mime                       string
	dropped, released          bool
	pipe                       *os.File
	stop                       context.CancelFunc
	read                       <-chan readResult
	timeout                    *time.Timer
	expired                    <-chan struct{}
}

func (c *Client) Start(surface uintptr, data ui.DragData) uint64 {
	if c.failed != nil || c.emit == nil || surface == 0 || surface != c.focus || c.press == 0 || c.active.id != 0 {
		return 0
	}
	actions := data.Actions
	if actions == 0 {
		actions = ui.DragCopy
	}
	if actions & ^(ui.DragCopy|ui.DragMove) != 0 {
		return 0
	}
	providers, err := drag.Export(data)
	if err != nil || len(providers) == 0 && data.Value == nil {
		return 0
	}
	source, err := c.w.create(c.manager, 0, "wl_data_source", 3, 0)
	if err != nil {
		return 0
	}
	c.next++
	d := &c.active
	*d = transfer{id: c.next, source: source, origin: surface, actions: actions, providers: providers}
	// Some compositors omit the action event. A single allowed action is unambiguous.
	if actions == ui.DragCopy || actions == ui.DragMove {
		d.action = actions
	}
	if data.Value != nil {
		d.marker = "application/x-weld-" + rand.Text()
		c.w.request(source, 0, uintptr(unsafe.Pointer(unsafe.StringData(d.marker+"\x00"))))
	}
	for _, name := range slices.Sorted(maps.Keys(providers)) {
		c.w.request(source, 0, uintptr(unsafe.Pointer(unsafe.StringData(name+"\x00"))))
	}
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
	if d.id != id || d.destination != surface || d.offer == 0 || d.dropped {
		return
	}
	action := choice.Action
	mime := d.marker
	if choice.Format != "" {
		mime = drag.Format(d.formats, choice)
	}
	if action != ui.DragCopy && action != ui.DragMove || action&d.actions == 0 || mime == "" {
		action, mime = 0, ""
	}
	if d.chosen == action && d.mime == mime {
		return
	}
	d.chosen, d.mime = action, mime
	if action == 0 {
		c.w.request(d.offer, 0, d.serial, 0)
	} else {
		c.w.request(d.offer, 0, d.serial, uintptr(unsafe.Pointer(unsafe.StringData(mime+"\x00"))))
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
	if d.timeout != nil {
		d.timeout.Stop()
	}
	if d.stop != nil {
		d.stop()
	}
	if d.pipe != nil {
		d.pipe.Close()
	}
	if d.localWrite != nil {
		d.localWrite.close()
	}
	if d.writes != nil {
		d.writes.close()
	}
	c.w.destroy(d.offer, 2)
	c.w.destroy(d.source, 1)
	*d = transfer{}
}

func (c *Client) CancelResult(id uint64) ui.DragResult {
	result := ui.DragResult{Status: ui.DragCancelled}
	if d := &c.active; d.id == id && d.writes != nil {
		result, _ = d.writes.result(false, ui.DragNone)
	}
	c.Cancel(id)
	return result
}

func (c *Client) abort() {
	d := c.active
	if d.id == 0 {
		return
	}
	result := c.CancelResult(d.id)
	if d.source != 0 && result.Status != ui.DragCancelled {
		c.emit(d.origin, drag.Event{ID: d.id, Phase: drag.Complete, Result: result})
	} else {
		c.emit(d.owner(), drag.Event{ID: d.id, Phase: drag.Cancel})
	}
}

func (d *transfer) owner() uintptr {
	if d.origin != 0 {
		return d.origin
	}
	return d.destination
}

func (c *Client) leave() {
	d := &c.active
	if d.offer == 0 || d.dropped {
		return
	}
	c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Leave})
	c.w.destroy(d.offer, 2)
	if d.source == 0 {
		*d = transfer{}
		return
	}
	d.offer, d.destination, d.chosen, d.mime = 0, 0, 0, ""
}

func position(a arguments, i int) ui.Point {
	return ui.Point{X: float32(int32(a.word(i))) / 256, Y: float32(int32(a.word(i+1))) / 256}
}

func (c *Client) enter(a arguments) {
	c.leave()
	offer := a.word(4)
	formats := c.formats[offer]
	info := c.offers[offer]
	delete(c.formats, offer)
	delete(c.offers, offer)
	d := &c.active
	if d.offer != 0 || a.word(1) == 0 || len(formats) == 0 || d.marker != "" && !slices.Contains(formats, d.marker) {
		c.w.destroy(offer, 2)
		return
	}
	var metadata ui.DragOffer
	if d.source == 0 {
		actions := info.allowed
		if !info.advertised {
			actions = ui.DragCopy
		}
		if actions == 0 {
			c.w.destroy(offer, 2)
			return
		}
		c.next++
		*d = transfer{id: c.next, actions: actions}
		metadata = drag.Foreign(formats, actions)
	}
	d.offerActions = info
	d.offer, d.destination, d.serial, d.at, d.formats = offer, a.word(1), a.word(0), position(a, 2), formats
	c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Enter, At: d.at, Offer: metadata})
}

func (c *Client) drop() {
	d := &c.active
	if d.offer == 0 || d.dropped {
		return
	}
	if d.chosen == 0 || d.actionKnown && d.selected != d.chosen {
		c.abort()
		return
	}
	d.dropped = true
	c.armTimeout()
	if d.mime != d.marker {
		c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Receive, At: d.at})
		return
	}
	r, err := c.receivePipe()
	if err != nil {
		c.abort()
		return
	}
	d.pipe = r
}

// Verify a private offer by matching the pipe returned to our source.
// Neither the advertised marker nor an arbitrary send authorizes a drop.
func (d *transfer) matches(fd int) bool {
	if d.pipe == nil {
		return false
	}
	var reader, writer unix.Stat_t
	return unix.Fstat(int(d.pipe.Fd()), &reader) == nil && unix.Fstat(fd, &writer) == nil && reader.Dev == writer.Dev && reader.Ino == writer.Ino
}

func (c *Client) sourceEvent(op uint32, a arguments) {
	d := &c.active
	// The queued release now belongs to the target. Only Finish or explicit
	// teardown can retire it. Always close descriptors on late sends.
	if d.released || d.confirmed {
		if op == 1 {
			unix.Close(int(a.word(1)))
		}
		return
	}
	switch op {
	case 1:
		fd := int(a.word(1))
		mime, ok := a.text(0, 256)
		if ok && mime == d.marker && d.matches(fd) {
			unix.Close(fd)
			d.pipe.Close()
			d.pipe = nil
			d.released = true
			c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Release, At: d.at})
			return
		}
		provider := d.providers[mime]
		if !ok || provider == nil {
			unix.Close(fd)
			return
		}
		if d.localWrite != nil && mime == d.mime {
			var st unix.Stat_t
			if unix.Fstat(fd, &st) == nil && st.Dev == d.localPipe.Dev && st.Ino == d.localPipe.Ino {
				d.localWrite.send(fd, provider, c.notify)
				return
			}
		}
		if d.writes == nil {
			d.writes = &outgoing{}
		}
		d.writes.send(fd, provider, c.notify)
	case 2:
		c.abort()
	case 3:
		d.performed = true
		c.armTimeout()
	case 4:
		if !d.performed || d.writes == nil {
			c.abort()
			return
		}
		d.confirmed = true
		c.Drain()
	case 5:
		d.action = ui.DragAction(a.word(0))
		if d.action&d.actions != d.action {
			d.action = ui.DragNone
		}
	}
}
