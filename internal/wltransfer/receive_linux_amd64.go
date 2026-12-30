package wltransfer

import (
	"context"
	"os"
	"time"
	"unsafe"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/sys/unix"
)

type readResult struct {
	data []byte
	err  error
}

// Background workers publish to gesture-specific channels. Only Drain touches
// the active gesture and native proxies. A late wake cannot revive a transfer.
func (c *Client) notify() {
	if c.wake != nil {
		c.wake()
	}
}

func (c *Client) armTimeout() {
	d := &c.active
	if d.timeout != nil {
		return
	}
	expired := make(chan struct{})
	d.expired = expired
	d.timeout = time.AfterFunc(15*time.Second, func() { close(expired); c.notify() })
}

func (c *Client) receivePipe() (*os.File, error) {
	d := &c.active
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	c.w.request(d.offer, 1, uintptr(unsafe.Pointer(unsafe.StringData(d.mime+"\x00"))), w.Fd())
	w.Close()
	if err := c.w.flush(); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// Receive starts exactly one read after the target rechecks its choice.
func (c *Client) Receive(surface uintptr, id uint64, limit int64) {
	d := &c.active
	if d.id != id || d.destination != surface || !d.dropped || d.mime == d.marker || d.read != nil || d.released {
		return
	}
	if limit <= 0 {
		c.abort()
		return
	}
	r, err := c.receivePipe()
	if err != nil {
		c.abort()
		return
	}
	if d.source != 0 {
		if unix.Fstat(int(r.Fd()), &d.localPipe) != nil {
			r.Close()
			c.abort()
			return
		}
		d.localWrite = &outgoing{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	ch := make(chan readResult, 1)
	d.stop, d.read = cancel, ch
	go func() {
		defer cancel()
		data, err := readPipe(ctx, r, limit)
		ch <- readResult{data, err}
		c.notify()
	}()
}

func (c *Client) Drain() {
	d := &c.active
	if d.id == 0 || d.released {
		return
	}
	if d.confirmed {
		result, ready := d.writes.result(true, d.action)
		if !ready {
			select {
			case <-d.expired:
				c.abort()
			default:
			}
			return
		}
		if d.action == ui.DragNone {
			result = ui.DragResult{Status: ui.DragUnconfirmed}
		}
		origin, id := d.origin, d.id
		c.Cancel(id)
		c.emit(origin, drag.Event{ID: id, Phase: drag.Complete, Result: result})
		return
	}
	select {
	case <-d.expired:
		c.abort()
		return
	default:
	}
	// For a same-process MIME transfer, EOF alone is not enough. A provider
	// can write a prefix and then fail. Wait for its result before delivery.
	if d.localWrite != nil && d.read != nil {
		result, ready := d.localWrite.result(true, d.chosen)
		if !ready || result.Err == errOutgoingEmpty {
			return
		}
		if result.Status != ui.DragCompleted {
			origin, id := d.origin, d.id
			c.Cancel(id)
			c.emit(origin, drag.Event{ID: id, Phase: drag.Complete, Result: result})
			return
		}
	}
	select {
	case r := <-d.read:
		d.read = nil
		if r.err != nil {
			c.abort()
			return
		}
		d.released = true
		c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Release, At: d.at, Data: r.data})
	default:
	}
}

func (c *Client) Forget(surface uintptr) {
	if surface == 0 {
		return
	}
	if c.focus == surface {
		c.focus, c.press = 0, 0
	}
	if c.active.origin == surface || c.active.destination == surface {
		c.abort()
	}
}
