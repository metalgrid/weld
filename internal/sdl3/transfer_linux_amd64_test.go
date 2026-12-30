package sdl3

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/drag"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Wayland transfer activation", func() {
	It("leaves inherited sockets and other video drivers alone", func() {
		t := GinkgoT()
		t.Setenv("WAYLAND_DISPLAY", "wayland-test")
		t.Setenv("WAYLAND_SOCKET", "9")
		t.Setenv("SDL_VIDEO_DRIVER", "wayland")
		Expect(useWaylandTransfer()).To(BeFalse())
		t.Setenv("WAYLAND_SOCKET", "")
		t.Setenv("SDL_VIDEO_DRIVER", "dummy")
		Expect(useWaylandTransfer()).To(BeFalse())
		t.Setenv("SDL_VIDEO_DRIVER", "x11,wayland")
		Expect(useWaylandTransfer()).To(BeFalse())
	})
	It("retries a full SDL queue without dropping the release", func() {
		s := &Session{}
		p := &Platform{session: s, windowID: 4}
		s.platforms = map[sdl.WindowID]*Platform{4: p}
		q := &s.transfers
		q.typ = 0x8800
		q.enqueue(p, drag.Event{ID: 1, Phase: drag.Release}, func(*sdl.Event) bool { return false })
		var raw sdl.Event
		q.retry(func(e *sdl.Event) bool { raw = *e; return true })
		Expect(s.dequeueDrag(&raw).Result.Drag).To(Equal(&drag.Event{ID: 1, Phase: drag.Release}))
		Expect(s.dequeueDrag(&raw)).To(BeZero())
	})
})
