package window

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

var testCaretColor = ui.Color{R: 202, G: 19, B: 108, A: 255}

// The fake wait uses the clock owned by each synctest bubble, so both the
// scheduler and the paint path see the same times without wall-clock sleeps.
type caretPlatform struct {
	fakePlatform
	wait  func() (sdl3.EventResult, error)
	timed func(time.Duration) (sdl3.EventResult, bool, error)
}

func (p *caretPlatform) KeyboardFocused() bool                { return p.focus }
func (p *caretPlatform) WaitEvent() (sdl3.EventResult, error) { return p.wait() }
func (p *caretPlatform) WaitEventTimeout(d time.Duration) (sdl3.EventResult, bool, error) {
	return p.timed(d)
}
func (p *caretPlatform) Close() error { return nil }
func (p *caretPlatform) ShapeText(string, string, float32) (ui.TextGeometry, error) {
	return ui.TextGeometry{}, ui.ErrTextShapeUnsupported
}
func (p *caretPlatform) MeasureText(string, string, float32) (ui.Size, error) {
	p.measures++
	return ui.Size{Width: 12, Height: 10}, nil
}
func (p *caretPlatform) DrawFrame(_ ui.Color, commands []ui.PaintCommand, _ bool) (sdl3.FrameResult, error) {
	p.commands = commands
	p.frames++
	return sdl3.FrameResult{Presented: p.frames > p.skips}, nil
}
func (p *caretPlatform) checkCaret(t *testing.T, shown bool) {
	t.Helper()
	for _, cmd := range p.commands {
		if cmd.Type == ui.PaintRect && cmd.Color == testCaretColor {
			if !shown {
				t.Fatalf("frame %d unexpectedly painted the caret", p.frames)
			}
			return
		}
	}
	if shown {
		t.Fatalf("frame %d did not paint the caret", p.frames)
	}
}

func TestSingleWindowCaretBlink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &caretPlatform{fakePlatform: fakePlatform{size: testViewport, focus: true, skips: 1}}
		root := widget.NewInputBox("field", widget.NewTextState(), widget.Style{FontSize: 10, TextColor: testCaretColor}, nil)
		w, err := newWindow(p, root)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.router.Focus(root.ID()); err != nil {
			t.Fatal(err)
		}
		steps := [...]struct {
			wait  time.Duration
			shown bool
		}{
			{16 * time.Millisecond, true},  // Initial presentation retry.
			{500 * time.Millisecond, true}, // First presented frame.
			{500 * time.Millisecond, false},
			{400 * time.Millisecond, false}, // An unrelated redraw did not reset the clock.
			{500 * time.Millisecond, true},  // A commit restored the hidden caret immediately.
			{500 * time.Millisecond, false},
			{500 * time.Millisecond, true}, // Native focus returned.
		}
		var waits, idle, measured int
		var area ui.TextInputArea
		p.timed = func(d time.Duration) (sdl3.EventResult, bool, error) {
			i := waits
			waits++
			if i >= len(steps) || d != steps[i].wait {
				t.Fatalf("timed wait %d = %v; expected steps %v", i, d, steps)
			}
			p.checkCaret(t, steps[i].shown)
			switch i {
			case 0:
				if !w.deadlines.Next().IsZero() || p.area.Owner != "" {
					t.Fatal("an unpresented frame armed blink or retained input geometry")
				}
			case 1:
				measured, area = p.measures, p.area
				if area.Owner != root.ID() {
					t.Fatalf("visible frame has no input geometry: %+v", area)
				}
			case 2, 3:
				if p.measures != measured || p.area != area {
					t.Fatalf("blink/redraw changed layout or IME geometry: measures=%d, area=%+v", p.measures, p.area)
				}
			}
			switch i {
			case 2:
				time.Sleep(100 * time.Millisecond)
				return sdl3.EventResult{Redraw: true}, true, nil
			case 3:
				time.Sleep(100 * time.Millisecond)
				return sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Text: "a"}}, true, nil
			case 5:
				p.focus = false
				return sdl3.EventResult{FocusLost: true, Redraw: true}, true, nil
			case 6:
				closed := make(chan error, 1)
				go func() { closed <- w.Close() }()
				if err := <-closed; err != nil {
					t.Fatal(err)
				}
				if w.deadlines.Next().IsZero() {
					t.Fatal("concurrent Close changed UI-thread blink deadlines")
				}
				event, ok := p.PollEventResult()
				return event, ok, nil
			default:
				time.Sleep(d)
				return sdl3.EventResult{}, false, nil
			}
		}
		p.wait = func() (sdl3.EventResult, error) {
			idle++
			if waits != 6 || idle != 1 || !w.deadlines.Next().IsZero() {
				t.Fatalf("unexpected blocking wait after %d timed waits", waits)
			}
			p.focus = true
			return sdl3.EventResult{Redraw: true}, nil
		}
		if err := w.run(); err != nil {
			t.Fatal(err)
		}
		if waits != len(steps) || idle != 1 || !w.deadlines.Next().IsZero() {
			t.Fatalf("incomplete blink/teardown sequence: %d timed waits, %d blocking waits", waits, idle)
		}
	})
}

func TestApplicationCaretBlink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &caretPlatform{fakePlatform: fakePlatform{size: testViewport, focus: true}}
		sibling := &caretPlatform{fakePlatform: fakePlatform{size: testViewport, focus: true}}
		available := []applicationPlatform{p, sibling}
		var source dispatcherSource
		dispatcher := newApplicationDispatcher(&source, func(applicationWindowOptions) (applicationPlatform, error) {
			if len(available) == 0 {
				return nil, errors.New("unexpected extra window")
			}
			opened := available[0]
			available = available[1:]
			return opened, nil
		}, source.wake, func() bool { return true })
		password := widget.NewPasswordBox("password", widget.NewTextState(), widget.Style{FontSize: 10, TextColor: testCaretColor}, nil)
		var clipped, ran bool
		root := &testElement{id: "root", layout: password.Layout, paint: func(ctx *ui.PaintContext) {
			child := ctx.Child(ui.Point{})
			if clipped {
				child = ctx.Child(ui.Point{X: 2 * testViewport.Width})
			}
			password.Paint(child)
			ctx.Append(child.Commands())
		}}
		custom := &testElement{id: "custom", intent: ui.TextInputIntent{Owner: "custom", Mode: ui.TextInputText}, paint: func(ctx *ui.PaintContext) {
			ctx.ReportTextInputArea(ui.TextInputArea{Owner: "custom", Bounds: ui.Rect{Width: 10, Height: 10}})
		}}
		var count, idle int
		var core *window
		source.timed = func(d time.Duration) (applicationEvent, bool, error) {
			count++
			if sibling.frames != 1 || d != 500*time.Millisecond || p.intent.Mode != ui.TextInputPassword {
				t.Fatalf("timed wait %d: sibling frames=%d, wait=%v, intent=%+v", count, sibling.frames, d, p.intent)
			}
			switch count {
			case 1:
				p.checkCaret(t, true)
				time.Sleep(d)
				return applicationEvent{}, false, nil
			case 2:
				p.checkCaret(t, false)
				// Hide before the next deadline, with unrelated work at the same time.
				if !core.schedule("other", time.Now().Add(d), func(time.Time) error { ran = true; return nil }) {
					t.Fatal("could not schedule unrelated work")
				}
				p.size = ui.Size{}
				return applicationEvent{target: p, result: sdl3.EventResult{GeometryChanged: true, CancelPointer: true}}, true, nil
			case 3:
				p.checkCaret(t, true)
				if !ran {
					t.Fatal("restore lost the suspended work")
				}
				clipped = true
				return applicationEvent{target: p, result: sdl3.EventResult{Redraw: true}}, true, nil
			default:
				t.Fatal("clipped editor or unrelated custom editor scheduled blink")
				return applicationEvent{}, false, nil
			}
		}
		source.idle = func() (applicationEvent, error) {
			idle++
			switch idle {
			case 1:
				if count != 2 || ran || p.area.Owner != "" {
					t.Fatal("hidden window did not park its deadlines and clear geometry")
				}
				time.Sleep(time.Second)
				p.size = testViewport
				return applicationEvent{target: p, result: sdl3.EventResult{GeometryChanged: true}}, nil
			case 2:
				if count != 3 || p.area.Owner != "" || sibling.area.Owner != custom.ID() {
					t.Fatal("clipped and custom editors must not keep the application polling")
				}
				return applicationEvent{quit: true}, nil
			default:
				return applicationEvent{}, errors.New("unexpected idle wait")
			}
		}
		err := dispatcher.run(func() error {
			h, err := dispatcher.app.newWindow(applicationWindowOptions{}, func(h *Handle) (ui.Element, error) {
				core = h.core.Load()
				// A fixed wrapper lets the test clip paint without removing input eligibility.
				return &caretTestTree{testElement: root, child: password}, nil
			})
			if err != nil {
				return err
			}
			if err := h.core.Load().router.Focus(password.ID()); err != nil {
				return err
			}
			h, err = dispatcher.app.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) { return custom, nil })
			if err != nil {
				return err
			}
			return h.core.Load().router.Focus(custom.ID())
		})
		if err != nil {
			t.Fatal(err)
		}
		if count != 3 || idle != 2 || !core.deadlines.Next().IsZero() {
			t.Fatalf("incomplete visibility/teardown sequence: %d timed waits, %d blocking waits", count, idle)
		}
	})
}

type caretTestTree struct {
	*testElement
	child ui.Element
}

func (tree *caretTestTree) InputChildren(yield func(ui.Element, bool) bool) {
	yield(tree.child, true)
}
