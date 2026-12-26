package window

import (
	"errors"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type clearRecorder struct {
	fakePlatform
	clear ui.Color
}

func (p *clearRecorder) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	p.clear = clear
	return p.fakePlatform.DrawFrame(clear, commands, capture)
}

var _ = Describe("Window runtime adapter", func() {
	It("queues work during build, draws with the supplied clear color, and detaches the handle", func() {
		p := &clearRecorder{fakePlatform: fakePlatform{size: testViewport}}
		p.idle = []func(){p.quit}
		background := ui.Color{R: 12, G: 34, B: 56, A: 255}
		var handle *Handle
		built, called := false, false
		Expect(runWindow(p, background, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			handle = h
			Expect(h.Post(func() error {
				Expect(built).To(BeTrue())
				called = true
				return nil
			})).To(Succeed())
			Expect(called).To(BeFalse())
			built = true
			return &testElement{id: "root"}, nil
		})).To(Succeed())
		Expect(called).To(BeTrue())
		Expect(p.frames).To(Equal(1))
		Expect(p.clear).To(Equal(background))
		Expect(handle.core.Load()).To(BeNil())
		Expect(handle.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		Expect(handle.Close()).To(Succeed())
	})

	It("retires the mailbox and deadlines when discovery rejects the tree", func() {
		p := &fakePlatform{}
		var handle *Handle
		var core *window
		at := time.Unix(1, 0)
		Expect(runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			handle, core = h, h.core.Load()
			Expect(h.Post(func() error { Fail("callback escaped failed discovery"); return nil })).To(Succeed())
			Expect(core.schedule("build", at, func(time.Time) error { Fail("timer escaped failed discovery"); return nil })).To(BeTrue())
			return ui.NewColumn("root", &testElement{id: "duplicate"}, &testElement{id: "duplicate"}), nil
		})).To(MatchError(ContainSubstring(`duplicate element ID "duplicate"`)))
		Expect(core.deadlines.Next()).To(BeZero())
		Expect(core.deadlines.Schedule("stale", at, func(time.Time) error { return nil })).To(BeFalse())
		Expect(handle.core.Load()).To(BeNil())
		Expect(handle.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		Expect(p.frames).To(BeZero())
	})

	It("detaches the handle when the loop fails or application code panics", func() {
		waitErr := errors.New("test wait failure")
		p := &fakePlatform{size: testViewport, waitErr: waitErr}
		var handle *Handle
		Expect(runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
			handle = h
			return &testElement{id: "root"}, nil
		})).To(MatchError(waitErr))
		Expect(handle.core.Load()).To(BeNil())

		const failure = "test application panic"
		Expect(func() {
			_ = runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(h *Handle) (ui.Element, error) {
				handle = h
				Expect(h.Post(func() error { panic(failure) })).To(Succeed())
				return &testElement{id: "root"}, nil
			})
		}).To(PanicWith(failure))
		Expect(handle.core.Load()).To(BeNil())
		Expect(handle.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
	})
})
