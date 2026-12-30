package wltransfer

import (
	"errors"
	"unsafe"

	"github.com/metalgrid/weld/internal/drag"
	"golang.org/x/sys/unix"
)

// Client owns the data device on a connection that SDL imports at startup.
// Only the SDL thread uses the protocol objects. SDL pumps the display after Open.
type Client struct {
	active localDrag
	next   uint64
	emit   func(uintptr, drag.Event)

	w                                                  *wire
	registry, seat, manager, device, pointer, keyboard uintptr
	seatName, managerName                              uintptr
	serial, focus, press                               uintptr
	clipboard                                          selection
	formats                                            map[uintptr][]string
	failed                                             error
}

func Open(emit func(uintptr, drag.Event)) (*Client, error) {
	c := &Client{emit: emit, formats: make(map[uintptr][]string)}
	w, err := openWire(c.event)
	if err != nil {
		return nil, err
	}
	c.w = w
	if err = c.initialize(); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) initialize() error {
	var err error
	c.registry, err = c.w.create(uintptr(c.w.display), 1, "wl_registry", 1, 0)
	if err != nil {
		return err
	}
	if err = c.w.roundtrip(); err != nil {
		return err
	}
	if c.failed != nil {
		return c.failed
	}
	if c.seat == 0 || c.manager == 0 {
		return errors.New("wltransfer: need a seat and data device manager v3")
	}
	c.device, err = c.w.create(c.manager, 1, "wl_data_device", 3, 0, c.seat)
	if err != nil {
		return err
	}
	if err = c.w.roundtrip(); err != nil {
		return err
	}
	return c.failed
}

func (c *Client) Display() unsafe.Pointer { return c.w.display }
func (c *Client) Close() {
	c.Cancel(c.active.id)
	c.clipboard.close(c.w)
	c.w.close()
}

func (c *Client) ReadClipboard() (string, error) {
	if c.failed != nil {
		return "", c.failed
	}
	return c.clipboard.read(c.w)
}

func (c *Client) WriteClipboard(text string) error {
	if c.failed != nil {
		return c.failed
	}
	return c.clipboard.write(c.w, c.manager, c.device, c.serial, text)
}

func (c *Client) global(a arguments) {
	if c.failed != nil {
		return
	}
	name, ok := a.text(1, 128)
	if !ok {
		return
	}
	id, version := a.word(0), a.word(2)
	switch name {
	case "wl_seat":
		if version < 3 || c.seat != 0 {
			return
		}
		c.seatName = id
		c.seat, c.failed = c.w.create(c.registry, 0, name, 3, id, uintptr(unsafe.Pointer(unsafe.StringData("wl_seat\x00"))), 3, 0)
	case "wl_data_device_manager":
		if version < 3 || c.manager != 0 {
			return
		}
		c.managerName = id
		c.manager, c.failed = c.w.create(c.registry, 0, name, 3, id, uintptr(unsafe.Pointer(unsafe.StringData("wl_data_device_manager\x00"))), 3, 0)
	}
}

func (c *Client) capabilities(mask uintptr) {
	if mask&1 == 0 {
		c.w.destroy(c.pointer, 1)
		c.pointer, c.focus, c.press = 0, 0, 0
	} else if c.pointer == 0 && c.failed == nil {
		c.pointer, c.failed = c.w.create(c.seat, 0, "wl_pointer", 3, 0)
	}
	if mask&2 == 0 {
		c.w.destroy(c.keyboard, 0)
		c.keyboard = 0
	} else if c.keyboard == 0 && c.failed == nil {
		c.keyboard, c.failed = c.w.create(c.seat, 1, "wl_keyboard", 3, 0)
	}
}

func (c *Client) event(proxy uintptr, op uint32, a arguments) {
	switch proxy {
	case c.registry:
		if op == 0 {
			c.global(a)
		} else if op == 1 && (a.word(0) == c.seatName || a.word(0) == c.managerName) {
			c.failed = errors.New("wltransfer: data device removed")
		}
	case c.seat:
		if op == 0 {
			c.capabilities(a.word(0))
		}
	case c.keyboard:
		switch op {
		case 0: // The keymap belongs to this keyboard, not SDL's keyboard.
			_ = unix.Close(int(a.word(1)))
		case 1, 3:
			c.serial = a.word(0)
		}
	case c.pointer:
		switch op {
		case 0:
			c.focus = a.word(1)
			c.serial = a.word(0)
		case 1:
			c.focus, c.press = 0, 0
		case 3:
			c.serial = a.word(0)
			if a.word(2) == 0x110 { // Linux BTN_LEFT
				c.press = 0
				if a.word(3) == 1 {
					c.press = c.serial
				}
			}
		}
	case c.device:
		c.deviceEvent(op, a)
	case c.active.source:
		c.sourceEvent(op, a)
	default:
		if formats, ok := c.formats[proxy]; ok {
			if op == 0 && len(formats) < 128 {
				if mime, valid := a.text(0, 256); valid {
					c.formats[proxy] = append(formats, mime)
				}
			}
			return
		}
		c.clipboard.event(c.w, proxy, op, a)
	}
}

func (c *Client) deviceEvent(op uint32, a arguments) {
	switch op {
	case 0: // data_offer precedes enter or selection.
		offer := a.word(0)
		if err := c.w.watch(offer); err != nil {
			c.failed = err
			return
		}
		c.formats[offer] = nil
	case 1:
		c.enter(a)
	case 2:
		c.leave()
	case 3:
		if d := &c.active; d.offer != 0 && d.pipe == nil && !d.released {
			d.at = position(a, 1)
			c.emit(d.destination, drag.Event{ID: d.id, Phase: drag.Motion, At: d.at})
		}
	case 4:
		c.drop()
	case 5:
		offer := a.word(0)
		c.clipboard.changed(c.w, offer, c.formats[offer])
		delete(c.formats, offer)
	}
}
