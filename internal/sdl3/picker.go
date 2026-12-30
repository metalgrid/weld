package sdl3

import (
	"strconv"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// PickerParent copies the portal identifier. No SDL object goes to a worker.
func (p *Platform) PickerParent() string {
	if p.window == nil {
		return ""
	}
	props := sdl.GetWindowProperties(p.window)
	switch sdl.GetCurrentVideoDriver() {
	case "wayland":
		if handle := sdl.GetStringProperty(props, "SDL.window.wayland.xdg_toplevel_export_handle", ""); handle != "" {
			return "wayland:" + handle
		}
	case "x11":
		if xid := sdl.GetNumberProperty(props, "SDL.window.x11.window", 0); xid > 0 {
			return "x11:" + strconv.FormatInt(xid, 16)
		}
	}
	return ""
}
