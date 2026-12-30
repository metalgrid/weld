package window

import (
	"errors"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func (p *fakePlatform) Fullscreen() bool { return p.fullscreen }
func (p *fakePlatform) SetFullscreen(on bool) error {
	p.requests = append(p.requests, on)
	return p.fullscreenErr
}

var _ = Describe("Desktop fullscreen", func() {
	It("queues requests in order and reports only observed changes", func() {
		p := &fakePlatform{size: testViewport, fullscreen: true}
		w := newWindowCore(p)
		h := &Handle{}
		h.core.Store(w)
		Expect(h.Fullscreen()).To(BeTrue())
		posted := make(chan error, 1)
		go func() { posted <- h.SetFullscreen(false) }()
		Expect(<-posted).To(Succeed())
		Expect(h.Post(func() error {
			Expect(p.requests).To(Equal([]bool{false}))
			Expect(h.Fullscreen()).To(BeTrue())
			return nil
		})).To(Succeed())
		Expect(h.SetFullscreen(true)).To(Succeed())
		Expect(p.requests).To(BeEmpty())
		_, err := w.mailbox.Drain()
		Expect(err).NotTo(HaveOccurred())
		Expect(p.requests).To(Equal([]bool{false, true}))
		p.fullscreen = false
		Expect(w.routeNative(sdl3.EventResult{FullscreenChanged: true, GeometryChanged: true})).To(Succeed())
		Expect(h.Fullscreen()).To(BeFalse())
		p.fullscreen = true
		Expect(w.routeNative(sdl3.EventResult{FullscreenChanged: true})).To(Succeed())
		Expect(h.Fullscreen()).To(BeTrue())
		Expect(h.Close()).To(Succeed())
		Expect(h.Fullscreen()).To(BeFalse())
		Expect(h.SetFullscreen(false)).To(MatchError(mailbox.ErrClosed))
	})
	It("shares queue capacity and drops unstarted requests on close", func() {
		p := &fakePlatform{}
		h := &Handle{}
		w := newWindowCore(p)
		h.core.Store(w)
		for range 256 {
			Expect(h.SetFullscreen(true)).To(Succeed())
		}
		Expect(h.SetFullscreen(false)).To(MatchError(mailbox.ErrFull))
		Expect(h.Close()).To(Succeed())
		Expect(w.mailbox.Drain()).To(BeTrue())
		Expect(p.requests).To(BeEmpty())
	})
	It("returns a native submission error from the event loop", func() {
		failure := errors.New("native request failed")
		p := &fakePlatform{size: testViewport, fullscreenErr: failure}
		err := runWindow(p, ui.Color{}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			Expect(h.SetFullscreen(true)).To(Succeed())
			return ui.NewColumn("root"), nil
		})
		Expect(err).To(MatchError(failure))
	})
	It("stops both windows on a shared native request failure", func() {
		f := &dispatcherFixture{}
		f.dispatcher = newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		failure := errors.New("native request failed")
		var a, b *Handle
		err := f.dispatcher.run(func() error {
			a = f.openWindow(false, nil)
			b = f.openWindow(false, nil)
			f.platforms[0].fullscreenErr = failure
			Expect(a.SetFullscreen(true)).To(Succeed())
			return a.SetFullscreen(false)
		})
		Expect(err).To(MatchError(failure))
		Expect(f.platforms[0].requests).To(Equal([]bool{true}))
		for i, h := range []*Handle{a, b} {
			Expect(f.platforms[i].closed).To(Equal(1))
			Expect(h.SetFullscreen(true)).To(MatchError(mailbox.ErrClosed))
		}
	})
	It("keeps reports local to the target in a shared session", func() {
		f := &dispatcherFixture{}
		d := newApplicationDispatcher(&f.source, f.open, f.source.wake, func() bool { return true })
		f.dispatcher = d
		var a, b *Handle
		f.source.idle = func() (applicationEvent, error) {
			Expect(a.Fullscreen()).To(BeTrue())
			Expect(b.Fullscreen()).To(BeFalse())
			Expect(f.platforms[0].requests).To(BeEmpty())
			Expect(f.platforms[1].requests).To(Equal([]bool{true}))
			return applicationEvent{quit: true}, nil
		}
		Expect(d.run(func() error {
			a = f.openWindow(false, nil)
			b = f.openWindow(false, nil)
			f.platforms[0].fullscreen = true
			f.source.push(applicationEvent{target: f.platforms[0], result: sdl3.EventResult{FullscreenChanged: true, GeometryChanged: true}})
			return b.SetFullscreen(true)
		})).To(Succeed())
		Expect(a.Fullscreen()).To(BeFalse())
	})
})
