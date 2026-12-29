package window

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type cursorPlatform struct {
	fakePlatform
	mouse  ui.Point
	inside bool
	shape  ui.Cursor
}

func (p *cursorPlatform) MousePosition() (ui.Point, bool) { return p.mouse, p.inside }
func (p *cursorPlatform) SetCursor(c ui.Cursor)           { p.shape = c }

type cursorElement struct {
	testElement
	shape    ui.Cursor
	local    ui.Point
	disabled bool
}

func (e *cursorElement) CursorAt(pt ui.Point) ui.Cursor { e.local = pt; return e.shape }
func (e *cursorElement) StateMetadata() ui.StateMetadata {
	return ui.StateMetadata{Disabled: e.disabled}
}

var _ = Describe("Retained cursor", func() {
	It("resolves the topmost local point and updates without a synthetic move", func() {
		p := &cursorPlatform{fakePlatform: fakePlatform{size: testViewport}, mouse: ui.Point{X: 12, Y: 8}, inside: true}
		back := &cursorElement{testElement: testElement{id: "back"}, shape: ui.CursorPointer}
		front := &cursorElement{testElement: testElement{id: "front"}, shape: ui.CursorText}
		front.event = func(*ui.EventContext, ui.Event) bool { Fail("synthetic event"); return false }
		spaced := ui.NewSpaced(front, ui.Edges{Left: 4, Top: 3}, ui.Edges{})
		root := ui.NewStack("stack", back, spaced)
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.layout(testViewport)).To(Succeed())
		w.dirty = false
		Expect(w.routeNative(sdl3.EventResult{MouseEntered: true})).To(Succeed())
		Expect(p.shape).To(Equal(ui.CursorText))
		Expect(front.local).To(Equal(ui.Point{X: 8, Y: 5}))
		Expect(w.dirty).To(BeFalse())
		Expect(p.frames).To(BeZero())
		front.disabled = true
		w.invalidate()
		Expect(w.draw(testViewport)).To(BeTrue())
		Expect(p.shape).To(Equal(ui.CursorDefault))
		front.disabled = false
		front.shape = ui.CursorEWResize
		w.invalidate()
		Expect(w.draw(testViewport)).To(BeTrue())
		Expect(p.shape).To(Equal(ui.CursorEWResize))
		Expect(w.routeNative(sdl3.EventResult{MouseLeft: true})).To(Succeed())
		Expect(p.shape).To(Equal(ui.CursorDefault))
	})
	It("clears hover on mouse leave without interrupting a press or changing focus", func() {
		p := &fakePlatform{size: testViewport}
		var clicks int
		button := widget.NewButton("button", "Button", widget.DefaultStyle(), func() { clicks++ })
		w, err := newWindow(p, button)
		Expect(err).NotTo(HaveOccurred())
		send := func(kind ui.EventType) {
			Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: kind, Pointer: ui.Point{X: 4, Y: 4}}})).To(Succeed())
		}
		leave := sdl3.EventResult{MouseLeft: true}

		send(ui.EventPointerMove)
		Expect(button.StateMetadata().Hover).To(BeTrue())
		send(ui.EventPointerDown)
		Expect(button.StateMetadata().Active).To(BeTrue())
		Expect(w.router.Focused()).To(Equal(button.ID()))
		w.dirty = false

		Expect(w.routeNative(leave)).To(Succeed())
		Expect(button.StateMetadata().Hover).To(BeFalse())
		Expect(w.dirty).To(BeTrue())
		Expect(button.StateMetadata().Active).To(BeTrue())
		Expect(w.router.Focused()).To(Equal(button.ID()))

		w.dirty = false
		Expect(w.routeNative(leave)).To(Succeed())
		Expect(w.dirty).To(BeFalse())
		Expect(clicks).To(BeZero())
		send(ui.EventPointerUp)
		Expect(clicks).To(Equal(1))
	})

	It("keeps the selection cursor until release or cancellation", func() {
		p := &cursorPlatform{fakePlatform: fakePlatform{size: testViewport}, mouse: ui.Point{X: 4, Y: 4}, inside: true}
		e := &cursorElement{testElement: testElement{id: "edit"}, shape: ui.CursorText}
		e.event = func(ctx *ui.EventContext, event ui.Event) bool {
			if event.Type == ui.EventPointerDown {
				editor.Capture(ctx)
			}
			return true
		}
		w, err := newWindow(p, e)
		Expect(err).NotTo(HaveOccurred())
		send := func(kind ui.EventType) {
			Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: kind, Pointer: p.mouse}})).To(Succeed())
		}
		for _, end := range []ui.EventType{ui.EventPointerUp, ui.EventPointerCancel} {
			e.shape = ui.CursorText
			send(ui.EventPointerDown)
			Expect(p.shape).To(Equal(ui.CursorText))
			Expect(w.routeNative(sdl3.EventResult{MouseLeft: true})).To(Succeed())
			Expect(editor.CapturedCursor(&w.router)).To(Equal(editor.CaptureCursor(ui.CursorText)))
			e.shape = ui.CursorPointer
			send(ui.EventPointerMove)
			Expect(p.shape).To(Equal(ui.CursorText))
			Expect(w.draw(testViewport)).To(BeTrue())
			Expect(p.shape).To(Equal(ui.CursorText))
			send(end)
			Expect(p.shape).To(Equal(ui.CursorPointer))
		}
	})
})
