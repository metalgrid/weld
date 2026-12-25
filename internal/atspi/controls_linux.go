package atspi

import (
	"math"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

const windowCoordinates uint32 = 1

type extents struct {
	X, Y, Width, Height int32
}

// windowExtents rounds outwards so fractional logical bounds remain visible.
// Clamp before narrowing; snapshots may contain any finite float32 bounds.
func windowExtents(r ui.Rect) extents {
	x, y := math.Floor(float64(r.X)), math.Floor(float64(r.Y))
	w, h := float64(r.Width), float64(r.Height)
	if w != 0 {
		w = math.Ceil(float64(r.X) - x + w)
	}
	if h != 0 {
		h = math.Ceil(float64(r.Y) - y + h)
	}
	return extents{
		int32(min(max(x, math.MinInt32), math.MaxInt32)),
		int32(min(max(y, math.MinInt32), math.MaxInt32)),
		int32(min(w, math.MaxInt32)), int32(min(h, math.MaxInt32)),
	}
}

type component struct{ *Bridge }

func (c component) GetExtents(msg dbus.Message, coordinates uint32) (extents, *dbus.Error) {
	v, err := c.messageView(msg)
	if err != nil {
		return extents{}, err
	}
	if coordinates != windowCoordinates {
		return extents{}, dbus.NewError("org.freedesktop.DBus.Error.NotSupported", []any{"only window coordinates are available"})
	}
	return windowExtents(v.node.Bounds), nil
}

func (c component) GetPosition(msg dbus.Message, coordinates uint32) (int32, int32, *dbus.Error) {
	r, err := c.GetExtents(msg, coordinates)
	return r.X, r.Y, err
}

func (c component) GetSize(msg dbus.Message) (int32, int32, *dbus.Error) {
	r, err := c.GetExtents(msg, windowCoordinates)
	return r.Width, r.Height, err
}

func (c component) Contains(msg dbus.Message, x, y int32, coordinates uint32) (bool, *dbus.Error) {
	r, err := c.GetExtents(msg, coordinates)
	return err == nil && x >= r.X && y >= r.Y &&
		int64(x)-int64(r.X) < int64(r.Width) && int64(y)-int64(r.Y) < int64(r.Height), err
}

func (c component) GrabFocus(msg dbus.Message) (bool, *dbus.Error) {
	path, _ := msg.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	return c.forward(path, semantics.ActionFocus), nil
}

type actionInfo struct {
	Name, Description, KeyBinding string
}

type actionMethods struct{ *Bridge }

func (a actionMethods) GetActions(msg dbus.Message) ([]actionInfo, *dbus.Error) {
	v, err := a.messageView(msg)
	if err != nil {
		return nil, err
	}
	if !v.hasAction() {
		return nil, new(dbus.MakeUnknownInterfaceError(actionInterface))
	}
	if v.actionCount() != 0 {
		return []actionInfo{{Name: "activate", Description: "Activate the control"}}, nil
	}
	return []actionInfo{}, nil
}

func (a actionMethods) at(msg dbus.Message, index int32) (actionInfo, *dbus.Error) {
	items, err := a.GetActions(msg)
	if err != nil {
		return actionInfo{}, err
	}
	if index < 0 || int(index) >= len(items) {
		return actionInfo{}, dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{"action index out of range"})
	}
	return items[index], nil
}

func (a actionMethods) GetName(msg dbus.Message, index int32) (string, *dbus.Error) {
	info, err := a.at(msg, index)
	return info.Name, err
}

func (a actionMethods) GetLocalizedName(msg dbus.Message, index int32) (string, *dbus.Error) {
	return a.GetName(msg, index)
}

func (a actionMethods) GetDescription(msg dbus.Message, index int32) (string, *dbus.Error) {
	info, err := a.at(msg, index)
	return info.Description, err
}

func (a actionMethods) GetKeyBinding(msg dbus.Message, index int32) (string, *dbus.Error) {
	info, err := a.at(msg, index)
	return info.KeyBinding, err
}

func (a actionMethods) DoAction(msg dbus.Message, index int32) (bool, *dbus.Error) {
	path, _ := msg.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	return index == 0 && a.forward(path, semantics.ActionActivate), nil
}
