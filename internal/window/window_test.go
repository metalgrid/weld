package window

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestWindow(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Retained Window Suite")
}

var testViewport = ui.Size{Width: 100, Height: 60}

type fakePlatform struct {
	events []sdl3.EventResult
	idle   []func()
	size   ui.Size
	focus  bool
	intent ui.TextInputIntent
	area   ui.TextInputArea

	frames, skips, retries, measures, shapes int
	commands                                 []ui.PaintCommand
	wakeErr, sizeErr, drawErr                error
	waitErr, ownerErr, areaErr               error
}

func (p *fakePlatform) PollEventResult() (sdl3.EventResult, bool) {
	if len(p.events) == 0 {
		return sdl3.EventResult{}, false
	}
	event := p.events[0]
	p.events = p.events[1:]
	return event, true
}

func (p *fakePlatform) Wake() error {
	if p.wakeErr != nil {
		return p.wakeErr
	}
	for _, event := range p.events {
		if event.Wake {
			return nil
		}
	}
	p.events = append(p.events, sdl3.EventResult{Wake: true})
	return nil
}

func (p *fakePlatform) WaitEvent() (sdl3.EventResult, error) {
	if p.waitErr != nil {
		return sdl3.EventResult{}, p.waitErr
	}
	if len(p.idle) == 0 {
		return sdl3.EventResult{}, errors.New("unexpected idle wait")
	}
	step := p.idle[0]
	p.idle = p.idle[1:]
	step()
	event, ok := p.PollEventResult()
	Expect(ok).To(BeTrue(), "idle step must produce an event")
	return event, nil
}

func (p *fakePlatform) WaitEventTimeout(timeout time.Duration) (sdl3.EventResult, bool, error) {
	Expect(timeout).To(BeNumerically(">", 0))
	Expect(timeout).To(BeNumerically("<=", 16*time.Millisecond))
	p.retries++
	Expect(p.area).To(BeZero(), "a skipped frame must discard prior geometry before retrying")
	return sdl3.EventResult{}, false, p.waitErr
}

func (p *fakePlatform) FrameSize() (ui.Size, error) { return p.size, p.sizeErr }

func (p *fakePlatform) MeasureText(string, string, float32) (ui.Size, error) {
	p.measures++
	return ui.Size{}, nil
}

func (p *fakePlatform) ShapeText(string, string, float32) (ui.TextGeometry, error) {
	p.shapes++
	return ui.TextGeometry{}, nil
}

func (p *fakePlatform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	Expect(clear.A).To(Equal(uint8(255)))
	Expect(capture).To(BeFalse())
	p.commands = commands
	p.frames++
	if p.drawErr != nil {
		return sdl3.FrameResult{}, p.drawErr
	}
	return sdl3.FrameResult{Presented: p.frames > p.skips}, nil
}

func (p *fakePlatform) SetTextInput(intent ui.TextInputIntent) error {
	if !p.focus {
		intent = ui.TextInputIntent{}
	}
	if p.intent != intent {
		p.area = ui.TextInputArea{}
	}
	p.intent = intent
	return p.ownerErr
}

func (p *fakePlatform) SyncTextInputArea(frame *ui.PaintContext) error {
	p.area = ui.TextInputArea{}
	if frame != nil {
		p.area, _ = frame.TextInputArea(p.intent.Owner)
	}
	return p.areaErr
}

func (p *fakePlatform) send(events ...ui.Event) {
	for _, event := range events {
		p.events = append(p.events, sdl3.EventResult{Event: event})
	}
}

func (p *fakePlatform) quit() { p.send(ui.Event{Type: ui.EventQuit}) }

type testElement struct {
	id     ui.ID
	intent ui.TextInputIntent
	event  func(*ui.EventContext, ui.Event) bool
	layout func(*ui.LayoutContext, ui.Constraints) (ui.Size, error)
	paint  func(*ui.PaintContext)
}

func (e *testElement) ID() ui.ID { return e.id }

func (e *testElement) TextInputIntent(*ui.EventContext) ui.TextInputIntent { return e.intent }

func (e *testElement) Layout(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
	if e.layout != nil {
		return e.layout(ctx, bounds)
	}
	return bounds.Max, nil
}

func (e *testElement) Paint(ctx *ui.PaintContext) {
	if e.paint != nil {
		e.paint(ctx)
	}
}

func (e *testElement) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	return e.event != nil && e.event(ctx, event)
}

var _ = Describe("Retained window", func() {
	var p *fakePlatform
	var root *testElement

	BeforeEach(func() {
		p = &fakePlatform{size: testViewport, focus: true}
		root = &testElement{id: "root"}
	})

	It("requires a platform and unique nonempty IDs for the root and each registered descendant", func() {
		_, err := newWindow((*fakePlatform)(nil), root)
		Expect(err).To(MatchError(ContainSubstring("missing platform")))
		_, err = newWindow(p, (*testElement)(nil))
		Expect(err).To(MatchError(ContainSubstring("register root: nil element")))
		_, err = newWindow(p, &testElement{})
		Expect(err).To(MatchError(ContainSubstring("register root: ui: element ID must not be empty")))
		_, err = newWindow(p, root, &testElement{})
		Expect(err).To(MatchError(ContainSubstring("register descendant: ui: element ID must not be empty")))
		_, err = newWindow(p, root, &testElement{id: root.id})
		Expect(err).To(MatchError(ContainSubstring(`duplicate element ID "root"`)))
	})

	It("refreshes the logical hit layout within an event batch and routes keyboard and IME through the focused descendant", func() {
		editor := &testElement{id: "focus", intent: ui.TextInputIntent{Owner: "editor", Mode: ui.TextInputText}}
		var hitX, hitFrom float32 = 120, 120
		var received []ui.EventType
		root.layout = func(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
			Expect(bounds).To(Equal(ui.Constraints{Min: testViewport, Max: testViewport}))
			Expect(ctx.MeasureText("text", "", 12)).Error().NotTo(HaveOccurred())
			Expect(ctx.ShapeText("text", "", 12)).Error().NotTo(HaveOccurred())
			hitFrom = hitX
			return bounds.Max, nil
		}
		root.event = func(ctx *ui.EventContext, event ui.Event) bool {
			Expect(event.Target).To(Equal(root.id))
			return event.Pointer.X >= hitFrom && ctx.HandleEvent(editor, event)
		}
		editor.event = func(ctx *ui.EventContext, event ui.Event) bool {
			received = append(received, event.Type)
			if event.Type == ui.EventPointerDown {
				Expect(ctx.Focus(editor.id)).To(Succeed())
			} else {
				Expect(p.intent).To(Equal(editor.intent))
			}
			return true
		}
		root.paint = func(ctx *ui.PaintContext) {
			child := ctx.Child(ui.Point{X: 85, Y: 40})
			child.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: 30, Height: 30}})
			child.ReportTextInputArea(ui.TextInputArea{Owner: "editor", Bounds: ui.Rect{Width: 30, Height: 30}, Cursor: 26})
			ctx.Append(child.Commands())
		}
		w, err := newWindow(p, root, editor)
		Expect(err).NotTo(HaveOccurred())
		p.idle = []func(){
			func() {
				Expect(p.frames).To(Equal(1))
				Expect(w.Post(func() error { hitX = 85; return nil })).To(Succeed())
				p.send(
					ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: 90}},
					ui.Event{Type: ui.EventPointerUp, Pointer: ui.Point{X: 90}},
					ui.Event{Type: ui.EventKeyDown, Key: "Left"},
					ui.Event{Type: ui.EventTextEditing, Text: "あ"},
					ui.Event{Type: ui.EventTextInput, Text: "あ"},
				)
			},
			func() {
				Expect(p.frames).To(Equal(2))
				Expect(p.commands).To(HaveLen(1))
				Expect(p.commands[0].Clip).To(HaveValue(Equal(ui.Rect{Width: 100, Height: 60})))
				Expect(p.area).To(Equal(ui.TextInputArea{Owner: "editor", Bounds: ui.Rect{X: 85, Y: 40, Width: 15, Height: 20}, Cursor: 100}))
				p.send(ui.Event{Type: ui.EventPointerDown}) // Misses the editor and blurs.
			},
			func() {
				Expect(p.intent).To(BeZero())
				Expect(p.area).To(BeZero())
				p.quit()
			},
		}
		Expect(w.run()).To(Succeed())
		Expect(received).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerUp, ui.EventKeyDown, ui.EventTextEditing, ui.EventTextInput}))
		Expect(p.measures).To(BeNumerically(">=", 3))
		Expect(p.shapes).To(Equal(p.measures))
	})

	It("runs reentrant posts on a new wake and synchronizes callback-only owner changes before the next native event", func() {
		first := &testElement{id: "first", intent: ui.TextInputIntent{Owner: "first", Mode: ui.TextInputText}}
		second := &testElement{id: "second", intent: ui.TextInputIntent{Owner: "second", Mode: ui.TextInputPassword}}
		var order []string
		root.event = func(_ *ui.EventContext, _ ui.Event) bool {
			Expect(p.intent).To(Equal(first.intent))
			order = append(order, "native")
			return true
		}
		root.paint = func(ctx *ui.PaintContext) {
			for _, id := range []ui.ID{first.id, second.id} {
				ctx.ReportTextInputArea(ui.TextInputArea{Owner: id, Bounds: ui.Rect{Width: 10, Height: 10}})
			}
		}
		w, err := newWindow(p, root, first, second)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.Post(func() error {
			order = append(order, "first")
			Expect(w.Post(func() error {
				order = append(order, "second")
				return w.router.Focus(second.id)
			})).To(Succeed())
			return w.router.Focus(first.id)
		})).To(Succeed())
		p.send(ui.Event{Type: ui.EventKeyUp, Target: root.id})
		p.idle = []func(){func() {
			Expect(p.area.Owner).To(Equal(second.id))
			Expect(p.frames).To(Equal(1))
			p.events = append(p.events, sdl3.EventResult{}, sdl3.EventResult{Wake: true}) // No new work.
		}, func() {
			Expect(p.frames).To(Equal(1))
			Expect(w.Close()).To(Succeed())
		}}
		Expect(w.run()).To(Succeed())
		Expect(order).To(Equal([]string{"first", "native", "second"}))
		Expect(p.intent).To(BeZero())
		Expect(p.area).To(BeZero())
	})

	DescribeTable("cancels the press and retains logical focus on native loss",
		func(loss sdl3.EventResult) {
			root.intent = ui.TextInputIntent{Owner: root.id, Mode: ui.TextInputText}
			var received []ui.EventType
			root.event = func(ctx *ui.EventContext, event ui.Event) bool {
				received = append(received, event.Type)
				if event.Type == ui.EventPointerDown {
					Expect(ctx.Focus(root.id)).To(Succeed())
				}
				if event.Type == ui.EventTextEditing {
					Expect(p.intent).To(Equal(root.intent), "cancel preedit before stopping native input")
				}
				return true
			}
			w, err := newWindow(p, root)
			Expect(err).NotTo(HaveOccurred())
			p.send(ui.Event{Type: ui.EventPointerDown})
			p.idle = []func(){func() {
				if loss.FocusLost {
					p.focus = false
				}
				if loss.CancelPointer {
					p.size = ui.Size{}
				}
				p.events = append(p.events, loss)
				p.send(ui.Event{Type: ui.EventPointerUp})
			}, func() {
				Expect(w.router.Focused()).To(Equal(root.id))
				if loss.FocusLost {
					Expect(received).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerCancel, ui.EventTextEditing}))
					Expect(p.intent).To(BeZero())
					p.focus = true
				} else {
					Expect(received).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerCancel}))
					Expect(p.frames).To(Equal(1), "hidden windows must not paint")
					p.size = testViewport
				}
				p.events = append(p.events, sdl3.EventResult{Redraw: true, GeometryChanged: loss.CancelPointer})
				p.send(ui.Event{Type: ui.EventPointerUp}) // A restore must not revive the press.
			}, func() {
				Expect(received).NotTo(ContainElement(ui.EventPointerUp))
				Expect(p.intent).To(Equal(root.intent))
				p.quit()
			}}
			Expect(w.run()).To(Succeed())
		},
		Entry("focus loss also cancels logical preedit", sdl3.EventResult{FocusLost: true, Event: ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}}),
		Entry("hiding suspends painting", sdl3.EventResult{CancelPointer: true, GeometryChanged: true}),
	)

	It("clears old text geometry on a skipped frame and retries with a timed wait without drawing at idle", func() {
		root.intent = ui.TextInputIntent{Owner: root.id, Mode: ui.TextInputText}
		root.paint = func(ctx *ui.PaintContext) {
			ctx.ReportTextInputArea(ui.TextInputArea{Owner: root.id, Bounds: ui.Rect{Width: 10, Height: 10}})
		}
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.Post(func() error { return w.router.Focus(root.id) })).To(Succeed())
		p.idle = []func(){func() {
			Expect(p.area.Owner).To(Equal(root.id))
			p.skips = 2 // The second frame will be skipped, the third will present.
			p.events = append(p.events, sdl3.EventResult{Redraw: true})
		}, func() {
			Expect(p.frames).To(Equal(3))
			Expect(p.retries).To(Equal(1))
			Expect(p.area.Owner).To(Equal(root.id))
			p.quit()
		}}
		Expect(w.run()).To(Succeed())
	})

	It("rolls back failed wake requests and cancels pending work on close", func() {
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		wakeErr := errors.New("injected wake error")
		p.wakeErr = wakeErr
		Expect(w.Post(func() error { Fail("failed post was run"); return nil })).To(MatchError(wakeErr))
		Expect(w.Close()).To(MatchError(wakeErr))
		p.wakeErr = nil
		Expect(w.Post(func() error { Fail("closed callback was run"); return nil })).To(Succeed())
		Expect(w.Close()).To(Succeed())
		Expect(w.run()).To(Succeed())
		Expect(p.frames).To(BeZero())
		Expect(w.Close()).To(Succeed())
		Expect(w.run()).To(MatchError(ContainSubstring("already run")))
		Expect(w.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
	})

	It("cancels queued work after a native quit", func() {
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		p.quit()
		Expect(w.Post(func() error { Fail("callback ran after quit"); return nil })).To(Succeed())
		Expect(w.run()).To(Succeed())
		Expect(w.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
	})

	It("propagates callback errors and cancels pending work and gestures", func() {
		var received []ui.EventType
		root.event = func(ctx *ui.EventContext, event ui.Event) bool {
			if event.Type == ui.EventPointerDown {
				Expect(ctx.Focus(root.id)).To(Succeed())
			}
			received = append(received, event.Type)
			return true
		}
		root.intent = ui.TextInputIntent{Owner: root.id, Mode: ui.TextInputText}
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		p.send(ui.Event{Type: ui.EventPointerDown})
		callbackErr := errors.New("callback failed")
		Expect(w.Post(func() error { return callbackErr })).To(Succeed())
		Expect(w.Post(func() error { Fail("callback ran after failure"); return nil })).To(Succeed())
		Expect(w.run()).To(MatchError(callbackErr))
		Expect(received).To(Equal([]ui.EventType{ui.EventPointerDown, ui.EventPointerCancel}))
		Expect(w.router.Focused()).To(BeZero())
		Expect(p.intent).To(BeZero())
		Expect(w.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
	})

	DescribeTable("reports failures and stops accepting work",
		func(inject func(*fakePlatform, *testElement, error)) {
			cause := errors.New("injected failure")
			inject(p, root, cause)
			w, err := newWindow(p, root)
			Expect(err).NotTo(HaveOccurred())
			Expect(w.run()).To(MatchError(cause))
			Expect(p.area).To(BeZero())
			Expect(w.Post(func() error { return nil })).To(MatchError(mailbox.ErrClosed))
		},
		Entry("frame size", func(p *fakePlatform, _ *testElement, err error) { p.sizeErr = err }),
		Entry("layout", func(_ *fakePlatform, e *testElement, err error) {
			e.layout = func(*ui.LayoutContext, ui.Constraints) (ui.Size, error) { return ui.Size{}, err }
		}),
		Entry("draw", func(p *fakePlatform, _ *testElement, err error) { p.drawErr = err }),
		Entry("blocking wait", func(p *fakePlatform, _ *testElement, err error) { p.waitErr = err }),
		Entry("retry wait", func(p *fakePlatform, _ *testElement, err error) { p.skips, p.waitErr = 1, err }),
		Entry("native owner sync", func(p *fakePlatform, _ *testElement, err error) { p.ownerErr = err }),
		Entry("native area sync", func(p *fakePlatform, _ *testElement, err error) { p.areaErr = err }),
	)
})

// sdlProof observes real frames and bounds native waits so a wake regression
// fails the spec instead of hanging the suite.
type sdlProof struct {
	*sdl3.Platform
	frames chan string
	idle   chan struct{}
}

func (p *sdlProof) WaitEvent() (sdl3.EventResult, error) {
	select {
	case p.idle <- struct{}{}:
	default:
	}
	event, ok, err := p.Platform.WaitEventTimeout(3 * time.Second)
	if err == nil && !ok {
		err = errors.New("SDL did not wake")
	}
	return event, err
}

func (p *sdlProof) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	result, err := p.Platform.DrawFrame(clear, commands, capture)
	if result.Presented {
		for _, command := range commands {
			if command.Type == ui.PaintText {
				select {
				case p.frames <- command.Text:
				default:
					return sdl3.FrameResult{}, errors.New("unexpected extra SDL frames")
				}
			}
		}
	}
	return result, err
}

var _ = Describe("Retained window on SDL", func() {
	It("renders, wakes for a concurrent post, repaints, and exits without tearing down the platform", func(ctx SpecContext) {
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := sdl3.NewPlatform("retained-window", 160, 90)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		native := &sdlProof{Platform: p, frames: make(chan string, 4), idle: make(chan struct{}, 1)}
		label := widget.NewLabel("label", "initial", widget.DefaultStyle())
		w, err := newWindow(native, ui.NewColumn("root", label), label)
		Expect(err).NotTo(HaveOccurred())
		worker := make(chan error, 1)
		go func() {
			select {
			case <-native.idle:
			case <-ctx.Done():
				worker <- ctx.Err()
				return
			}
			if err := w.Post(func() error { label.SetText("updated"); return nil }); err != nil {
				worker <- err
				return
			}
			for _, want := range []string{"initial", "updated"} {
				select {
				case got := <-native.frames:
					if got != want {
						worker <- errors.New("unexpected SDL frame text: " + got)
						return
					}
				case <-ctx.Done():
					worker <- ctx.Err()
					return
				}
			}
			worker <- w.Close()
		}()
		Expect(w.run()).To(Succeed())
		Eventually(ctx, worker).Should(Receive(Succeed()))
		Expect(p.FrameSize()).To(Equal(ui.Size{Width: 160, Height: 90}))
	}, SpecTimeout(5*time.Second))
})
