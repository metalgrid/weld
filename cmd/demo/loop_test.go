package main

import (
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type loopPlatform struct {
	ui.LayoutContext
	viewport    ui.Size
	queue       []sdl3.EventResult
	waits       int
	wait        func() sdl3.EventResult
	timedWait   func(time.Duration) (sdl3.EventResult, bool)
	draw        func()
	skip        int
	attempts    int
	presents    int
	areaCleared bool
}

func (p *loopPlatform) PollEventResult() (sdl3.EventResult, bool) {
	if len(p.queue) == 0 {
		return sdl3.EventResult{}, false
	}
	result := p.queue[0]
	p.queue = p.queue[1:]
	return result, true
}

func (p *loopPlatform) WaitEvent() (sdl3.EventResult, error) {
	Expect(p.wait).NotTo(BeNil(), "unexpected untimed wait")
	p.waits++
	return p.wait(), nil
}

func (p *loopPlatform) WaitEventTimeout(timeout time.Duration) (sdl3.EventResult, bool, error) {
	Expect(p.timedWait).NotTo(BeNil(), "unexpected timed wait")
	Expect(timeout).To(BeNumerically(">", 0))
	Expect(timeout).To(BeNumerically("<=", 16*time.Millisecond))
	result, ok := p.timedWait(timeout)
	if !ok {
		time.Sleep(timeout)
	}
	return result, ok, nil
}

func (p *loopPlatform) FrameSize() (ui.Size, error) { return p.viewport, nil }

func (p *loopPlatform) DrawFrame(ui.Color, []ui.PaintCommand, bool) (sdl3.FrameResult, error) {
	p.attempts++
	if p.draw != nil {
		p.draw()
	}
	if p.skip > 0 {
		p.skip--
		return sdl3.FrameResult{}, nil
	}
	p.presents++
	return sdl3.FrameResult{Presented: true}, nil
}

func (p *loopPlatform) SetTextInput(ui.TextInputIntent) error { return nil }

func (p *loopPlatform) SyncTextInputArea(frame *ui.PaintContext) error {
	p.areaCleared = frame == nil
	return nil
}

type loopElement struct {
	id     ui.ID
	sizes  []ui.Size
	paints int
	events []ui.Event
}

func (e *loopElement) ID() ui.ID { return e.id }

func (e *loopElement) Layout(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	e.sizes = append(e.sizes, c.Max)
	return c.Max, nil
}

func (e *loopElement) Paint(*ui.PaintContext) { e.paints++ }

func (e *loopElement) HandleEvent(_ *ui.EventContext, event ui.Event) bool {
	e.events = append(e.events, event)
	return true
}

var _ = Describe("Demo interactive loop", func() {
	var p *loopPlatform
	var e *loopElement
	var d *demo
	quit := sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}

	BeforeEach(func() {
		p = &loopPlatform{viewport: ui.Size{Width: 640, Height: 480}}
		e = &loopElement{id: "probe"}
		d = &demo{platform: p, content: e}
		Expect(d.router.Register(e)).To(Succeed())
		Expect(d.router.Focus(e.ID())).To(Succeed())
	})

	It("does no layout, paint, or presentation at stable idle and redraws once for a wake burst", func() {
		wakes := 0
		d.onWake = func() error { wakes++; return nil }
		p.draw = func() {
			if p.attempts == 2 {
				Expect(wakes).To(Equal(2), "wake work must run before presentation")
			}
		}
		p.wait = func() sdl3.EventResult {
			frames := 1
			if p.waits == 4 {
				frames = 2
			}
			Expect(e.sizes).To(HaveLen(frames))
			Expect(e.paints).To(Equal(frames))
			Expect(p.presents).To(Equal(frames))
			switch p.waits {
			case 1, 2:
				return sdl3.EventResult{} // A consumed, unmapped event is not an invalidation.
			case 3:
				p.queue = []sdl3.EventResult{{Wake: true}, {Redraw: true}}
				return sdl3.EventResult{Wake: true}
			default:
				return quit
			}
		}
		Expect(d.runEventLoop()).To(Succeed())
		Expect(p.presents).To(Equal(2), "quit must not present another frame")
	})

	It("routes the first waited event in order and counts it against the native batch limit", func() {
		const maxEventBatch = 256
		var inputsPerFrame []int
		p.draw = func() { inputsPerFrame = append(inputsPerFrame, len(e.events)) }
		p.wait = func() sdl3.EventResult {
			if p.waits == 2 {
				return quit
			}
			for range maxEventBatch {
				p.queue = append(p.queue, sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "queued"}})
			}
			return sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "waited"}}
		}
		Expect(d.runEventLoop()).To(Succeed())
		Expect(inputsPerFrame).To(Equal([]int{0, maxEventBatch, maxEventBatch + 1}))
		Expect(e.events[0].Key).To(Equal(ui.Key("waited")))
	})

	It("exits on a queued quit without drawing or routing later native events", func() {
		p.queue = []sdl3.EventResult{{Wake: true}, quit, {Event: ui.Event{Type: ui.EventKeyDown}}}
		Expect(d.runEventLoop()).To(Succeed())
		Expect(e.events).To(BeEmpty())
		Expect(e.sizes).To(BeEmpty())
		Expect(p.attempts).To(BeZero())
	})

	It("hit-tests a tab at its resized location before painting the batch", func() {
		d = newRoutingDemo()
		d.platform = p
		d.layoutRouting(routingSizes[0])
		point := d.pointerForTab("gallery")
		d.layoutRouting(routingSizes[1])
		Expect(d.pointerForTab("gallery")).NotTo(Equal(point))
		p.viewport = routingSizes[1]
		p.wait = func() sdl3.EventResult {
			if p.waits == 2 {
				return quit
			}
			p.viewport = routingSizes[0]
			p.queue = []sdl3.EventResult{
				{Event: ui.Event{Type: ui.EventPointerDown, Pointer: point}},
				{Event: ui.Event{Type: ui.EventPointerUp, Pointer: point}},
			}
			return sdl3.EventResult{GeometryChanged: true, Redraw: true}
		}
		Expect(d.runEventLoop()).To(Succeed())
		Expect(d.tabState.Selected()).To(Equal(ui.ID("gallery")))
		Expect(p.presents).To(Equal(2))
	})

	It("lays out a changed tab before the next hit in the same batch", func() {
		d.tabState = widget.NewTabState()
		d.tabs = widget.NewTabs("tabs", []widget.TabItem{{ID: "empty", Label: "Empty"}, {ID: "probe-tab", Label: "Probe", Content: e}}, d.tabState, widget.DefaultStyle(), nil)
		d.content = d.tabs
		Expect(d.router.Register(d.tabs)).To(Succeed())
		Expect(d.router.Focus(d.tabs.ID())).To(Succeed())
		p.wait = func() sdl3.EventResult {
			if p.waits == 2 {
				return quit
			}
			p.queue = []sdl3.EventResult{{Event: ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: 40, Y: 150}}}}
			return sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "ArrowRight"}}
		}
		p.draw = func() {
			if p.attempts == 2 {
				Expect(e.sizes).To(HaveLen(2), "layout ran for the hit and for the frame")
				Expect(e.events).To(HaveLen(1))
				Expect(e.events[0].Type).To(Equal(ui.EventPointerDown))
			}
		}
		Expect(d.runEventLoop()).To(Succeed())
	})

	It("waits with a bounded timeout after skips and returns to blocking idle after presenting", func() {
		p.skip = 2
		timedWaits := 0
		p.timedWait = func(time.Duration) (sdl3.EventResult, bool) {
			timedWaits++
			Expect(p.attempts).To(Equal(timedWaits))
			Expect(p.areaCleared).To(BeTrue())
			return sdl3.EventResult{}, false
		}
		p.wait = func() sdl3.EventResult {
			Expect(p.presents).To(Equal(1))
			return quit
		}
		Expect(d.runEventLoop()).To(Succeed())
		Expect(timedWaits).To(Equal(2))
	})

	DescribeTable("cancels a button press when it observes a zero drawable", func(drawWhileHidden bool) {
		clicks := 0
		button := widget.NewButton("button", "Click", widget.DefaultStyle(), func() { clicks++ })
		d.content = button
		Expect(d.router.Register(button)).To(Succeed())
		down := sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown}}
		up := sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerUp}}
		move := sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerMove}}
		Expect(d.routeNative(down)).To(Succeed())
		Expect(button.StateMetadata().Active).To(BeTrue())

		visible := p.viewport
		p.viewport = ui.Size{}
		Expect(d.routeNative(sdl3.EventResult{GeometryChanged: true})).To(Succeed())
		if drawWhileHidden {
			frame, err := d.drawFrame(false)
			Expect(err).NotTo(HaveOccurred())
			Expect(frame.Presented).To(BeFalse())
			Expect(button.StateMetadata().Active).To(BeFalse())
		}
		Expect(d.routeNative(up)).To(Succeed())
		Expect(button.StateMetadata().Active).To(BeFalse())

		p.viewport = visible
		Expect(d.routeNative(sdl3.EventResult{GeometryChanged: true, Redraw: true})).To(Succeed())
		Expect(d.routeNative(move)).To(Succeed())
		Expect(d.routeNative(up)).To(Succeed())
		Expect(clicks).To(BeZero())
		Expect(d.routeNative(down)).To(Succeed())
		Expect(d.routeNative(up)).To(Succeed())
		Expect(clicks).To(Equal(1))
	},
		Entry("while preparing a frame", true),
		Entry("while routing the hidden release before any frame", false),
	)

	It("preserves editor focus and preedit when hidden without native blur", func() {
		state := widget.NewTextState()
		input := widget.NewInputBox("editor", state, widget.DefaultStyle(), nil)
		d.content = input
		Expect(d.router.Register(input)).To(Succeed())
		Expect(d.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown}})).To(Succeed())
		Expect(input.StateMetadata().Active).To(BeTrue())
		Expect(d.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "preedit"}})).To(Succeed())
		intent := d.router.TextInput()
		Expect(intent.Owner).To(Equal(input.ID()))

		visible := p.viewport
		p.viewport = ui.Size{}
		Expect(d.routeNative(sdl3.EventResult{GeometryChanged: true, CancelPointer: true})).To(Succeed())
		Expect(input.StateMetadata().Active).To(BeFalse())
		Expect(d.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerUp}})).To(Succeed())
		_, err := d.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(p.areaCleared).To(BeTrue())
		Expect(d.router.Focused()).To(Equal(input.ID()))
		Expect(d.router.TextInput()).To(Equal(intent))

		p.viewport = visible
		Expect(d.routeNative(sdl3.EventResult{GeometryChanged: true, Redraw: true})).To(Succeed())
		frame, err := d.drawFrame(false)
		Expect(err).NotTo(HaveOccurred())
		Expect(frame.Presented).To(BeTrue())
		Expect(d.paintCommands).To(ContainElement(HaveField("Text", "preedit")))
		Expect(state.Text()).To(BeEmpty())
		Expect(d.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Text: "committed"}})).To(Succeed())
		Expect(state.Text()).To(Equal("committed"))
	})

	It("cancels a slider drag when hide and restore arrive in the same batch", func() {
		state := widget.NewSliderState()
		slider := widget.NewSlider("slider", state, 0, 100, 1, widget.DefaultStyle(), nil)
		d.content = slider
		Expect(d.router.Register(slider)).To(Succeed())
		Expect(d.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: 160, Y: 40}}})).To(Succeed())
		Expect(slider.StateMetadata().Active).To(BeTrue())
		pressedValue := state.Value()
		Expect(pressedValue).To(BeNumerically(">", 0))
		Expect(pressedValue).To(BeNumerically("<", 100))

		// SDL's live size can already be visible by the time we dequeue hide.
		p.queue = []sdl3.EventResult{
			{GeometryChanged: true, CancelPointer: true},
			{GeometryChanged: true, Redraw: true},
			{Event: ui.Event{Type: ui.EventPointerMove, Pointer: ui.Point{X: 320, Y: 40}}},
			{Event: ui.Event{Type: ui.EventPointerUp, Pointer: ui.Point{X: 480, Y: 40}}},
		}
		p.wait = func() sdl3.EventResult { return quit }
		Expect(d.runEventLoop()).To(Succeed())
		Expect(p.queue).To(BeEmpty())
		Expect(slider.StateMetadata().Active).To(BeFalse())
		Expect(state.Value()).To(Equal(pressedValue))
	})

	It("suspends a pending retry when the drawable disappears and redraws on restore", func() {
		visible := p.viewport
		p.skip = 1
		p.timedWait = func(time.Duration) (sdl3.EventResult, bool) {
			Expect(p.attempts).To(Equal(1))
			p.viewport = ui.Size{} // FrameSize maps hidden, minimized and zero drawable to this.
			return sdl3.EventResult{GeometryChanged: true}, true
		}
		p.wait = func() sdl3.EventResult {
			if p.waits == 2 {
				Expect(p.presents).To(Equal(1))
				return quit
			}
			Expect(e.sizes).To(HaveLen(1))
			Expect(e.paints).To(Equal(1))
			Expect(p.attempts).To(Equal(1))
			Expect(p.areaCleared).To(BeTrue())
			p.viewport = visible
			return sdl3.EventResult{Redraw: true, GeometryChanged: true}
		}
		Expect(d.runEventLoop()).To(Succeed())
		Expect(p.presents).To(Equal(1))
	})
})
