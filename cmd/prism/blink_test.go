package main

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

type blinkNativePlatform struct {
	nativePlatform
	idle  func() sdl3.EventResult
	timed func(time.Duration) (sdl3.EventResult, bool)
}

func (n *blinkNativePlatform) KeyboardFocused() bool { return n.focused }

func (n *blinkNativePlatform) WaitEvent() (sdl3.EventResult, error) {
	return n.idle(), nil
}

func (n *blinkNativePlatform) WaitEventTimeout(timeout time.Duration) (sdl3.EventResult, bool, error) {
	result, ok := n.timed(timeout)
	return result, ok, nil
}

func TestPrismInteractiveCaretBlink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = 500 * time.Millisecond
		const wakeAfter = 200 * time.Millisecond
		const editor ui.ID = "editor"
		const sample ui.ID = "sample"
		g, err := newGallery(testThemeDir, css.ThemeLight)
		if err != nil {
			t.Fatal(err)
		}
		n := &blinkNativePlatform{nativePlatform: nativePlatform{
			size: ui.Size{Width: defaultWidth, Height: maxDimension}, focused: true,
		}}
		p := &prism{platform: n, gallery: g, dirty: true, layoutDirty: true}
		checkPaint := func(owner ui.ID, visible bool) {
			t.Helper()
			if n.intent.Owner != owner || n.area.Owner != owner || g.focus != owner {
				t.Fatalf("paint lost editor %q: focus=%q intent=%+v area=%+v", owner, g.focus, n.intent, n.area)
			}
			if got := slices.ContainsFunc(n.drawn, func(c ui.PaintCommand) bool {
				return c.Type == ui.PaintRect && c.Rect.Width == 1 && c.Rect.X == n.area.Cursor && c.Rect.Y >= n.area.Bounds.Y && c.Rect.Y < n.area.Bounds.Y+n.area.Bounds.Height
			}); got != visible {
				t.Fatalf("caret painted = %v, want %v", got, visible)
			}
		}
		if frame, err := p.drawFrame(true); err != nil || !frame.Presented {
			t.Fatalf("capture did not present: %+v, %v", frame, err)
		}
		checkPaint(editor, true)
		if p.blinkOwner != "" || p.blinkDeadlines != nil {
			t.Fatal("capture started interactive blinking")
		}
		// The first recording has the editor offscreen and needs a second pass.
		g.scroll = 5000
		quit := sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}
		waits := 0
		var area ui.TextInputArea
		n.timed = func(timeout time.Duration) (sdl3.EventResult, bool) {
			waits++
			want := interval
			if waits == 2 {
				want -= wakeAfter
			}
			if timeout != want {
				t.Fatalf("wait %d = %s, want %s", waits, timeout, want)
			}
			switch waits {
			case 1:
				checkPaint(editor, true)
				area = n.area
				time.Sleep(wakeAfter)
				return sdl3.EventResult{Wake: true}, true
			case 2:
				checkPaint(editor, true)
			case 3:
				checkPaint(editor, false)
				if n.area != area {
					t.Fatalf("hidden caret changed geometry: %+v to %+v", area, n.area)
				}
				h, ok := g.find(sample)
				if !ok {
					t.Fatal("sample editor is missing")
				}
				return sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown,
					Pointer: ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}}}, true
			case 4:
				checkPaint(sample, true)
			case 5:
				checkPaint(sample, false)
				n.focused = false
				return sdl3.EventResult{FocusLost: true, Redraw: true}, true
			case 6:
				checkPaint(sample, true)
				return sdl3.EventResult{Event: ui.Event{Type: ui.EventPointerDown}}, true
			default:
				t.Fatalf("unexpected timed wait %d", waits)
			}
			time.Sleep(timeout)
			return sdl3.EventResult{}, false
		}
		idle := 0
		n.idle = func() sdl3.EventResult {
			idle++
			if n.intent.Mode != ui.TextInputNone || n.area != (ui.TextInputArea{}) {
				t.Fatalf("inactive editor retained native input: %+v, %+v", n.intent, n.area)
			}
			switch idle {
			case 1:
				if waits != 5 || g.focus != sample || n.draws != 7 {
					t.Fatalf("blur did not leave logical focus at idle: waits=%d focus=%q draws=%d", waits, g.focus, n.draws)
				}
				return sdl3.EventResult{}
			case 2:
				if n.draws != 7 {
					t.Fatalf("inactive idle caused more draws: %d", n.draws)
				}
				n.focused = true
				return sdl3.EventResult{Redraw: true}
			case 3:
				if waits != 6 || g.focus == sample || n.draws != 9 {
					t.Fatalf("owner loss did not stop blinking: waits=%d focus=%q draws=%d", waits, g.focus, n.draws)
				}
				return quit
			default:
				t.Fatalf("unexpected idle %d", idle)
				return quit
			}
		}
		if err := p.runEventLoop(); err != nil {
			t.Fatal(err)
		}
		if waits != 6 || idle != 3 || p.blinkDeadlines != nil || p.blinkOwner != "" {
			t.Fatalf("loop did not complete and tear down blink: waits=%d idle=%d owner=%q", waits, idle, p.blinkOwner)
		}
	})
}
