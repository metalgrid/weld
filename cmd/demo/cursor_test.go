package main

import (
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type cursorDemoPlatform struct {
	*loopPlatform
	mouse  ui.Point
	inside bool
	cursor ui.Cursor
}

func (p *cursorDemoPlatform) MousePosition() (ui.Point, bool) { return p.mouse, p.inside }
func (p *cursorDemoPlatform) SetCursor(cursor ui.Cursor)      { p.cursor = cursor }

type cursorDemoElement struct {
	*loopElement
	local ui.Point
}

func (e *cursorDemoElement) CursorAt(local ui.Point) ui.Cursor {
	e.local = local
	return ui.CursorText
}

var _ = Describe("Demo cursor routing", func() {
	It("uses the shell hit geometry without dispatching input or redrawing on mouse enter and leave", func() {
		size := ui.Size{Width: 640, Height: 480}
		p := &cursorDemoPlatform{loopPlatform: &loopPlatform{viewport: size}, inside: true}
		probe := &cursorDemoElement{loopElement: &loopElement{id: "probe"}}
		title := widget.NewLabel("title", "Demo", widget.DefaultStyle())
		closeLabel := widget.NewLabel("close", "Close", widget.DefaultStyle())
		shell := newDemoShell("shell", probe, title, []ui.Element{closeLabel}, nil, nil, nil)
		d := &demo{platform: p, content: shell, tabState: widget.NewTabState()}
		Expect(d.router.Register(shell)).To(Succeed())
		Expect(d.layout(size)).To(Succeed())
		cell := shell.rects[probe.ID()]
		p.mouse = ui.Point{X: cell.X + 3, Y: cell.Y + 5}

		Expect(d.routeNative(sdl3.EventResult{MouseEntered: true})).To(Succeed())
		Expect(p.cursor).To(Equal(ui.CursorText))
		Expect(probe.local).To(Equal(ui.Point{X: 3, Y: 5}))
		Expect(d.routeNative(sdl3.EventResult{MouseLeft: true})).To(Succeed())
		Expect(p.cursor).To(Equal(ui.CursorDefault))
		Expect(d.dirty).To(BeFalse())
		Expect(probe.events).To(BeEmpty())
		Expect(probe.sizes).To(HaveLen(1))

		Expect(d.routeNative(sdl3.EventResult{
			Event: ui.Event{Type: ui.EventPointerMove, Pointer: p.mouse},
		})).To(Succeed())
		Expect(p.cursor).To(Equal(ui.CursorText))
		Expect(probe.events).To(HaveLen(1))

		Expect(d.routeNative(sdl3.EventResult{
			Event: ui.Event{Type: ui.EventPointerMove, Pointer: ui.Point{X: 639, Y: 479}},
		})).To(Succeed())
		Expect(p.cursor).To(Equal(ui.CursorDefault))

		// With no new mouse event, a regular frame refreshes the shape from
		// the native position and the newly laid-out shell.
		frame, err := d.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(frame.Presented).To(BeTrue())
		Expect(p.cursor).To(Equal(ui.CursorText))
	})
})
