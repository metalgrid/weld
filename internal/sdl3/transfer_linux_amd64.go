package sdl3

import (
	"cmp"
	"os"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/wltransfer"
)

const displayProperty = "SDL.video.wayland.wl_display"

// Do not consume an inherited socket or replace a caller's display.
// Explicit non-Wayland drivers, including the dummy driver, need no connection.
func useWaylandTransfer() bool {
	driver := cmp.Or(os.Getenv("SDL_VIDEO_DRIVER"), os.Getenv("SDL_VIDEODRIVER"))
	return os.Getenv("WAYLAND_SOCKET") == "" && os.Getenv("WAYLAND_DISPLAY") != "" && (driver == "" || strings.SplitN(driver, ",", 2)[0] == "wayland")
}

func (s *Session) prepareTransfer() transferClient {
	if !useWaylandTransfer() {
		return nil
	}
	props := sdl.GetGlobalProperties()
	if props == 0 || sdl.GetPointerProperty(props, displayProperty, nil) != nil {
		return nil
	}
	client, err := wltransfer.Open(s.queueDrag, func() { _ = s.Wake() })
	if err != nil {
		return nil
	}
	if !sdl.SetPointerProperty(props, displayProperty, client.Display()) {
		client.Close()
		return nil
	}
	return client
}
