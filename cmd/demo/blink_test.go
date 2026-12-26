package main

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

type blinkPlatform struct {
	loopPlatform
	focus  bool
	intent ui.TextInputIntent
	area   ui.TextInputArea
}

func (p *blinkPlatform) KeyboardFocused() bool { return p.focus }

func (p *blinkPlatform) SetTextInput(intent ui.TextInputIntent) error {
	p.intent = intent
	return nil
}

func (p *blinkPlatform) SyncTextInputArea(ctx *ui.PaintContext) error {
	p.area = ui.TextInputArea{}
	if ctx != nil {
		p.area, _ = ctx.TextInputArea(p.intent.Owner)
	}
	return nil
}

func (p *blinkPlatform) WaitEvent() (sdl3.EventResult, error) {
	return p.wait(), nil
}

func (p *blinkPlatform) WaitEventTimeout(timeout time.Duration) (sdl3.EventResult, bool, error) {
	result, ok := p.timedWait(timeout)
	return result, ok, nil
}

func TestDemoInteractiveCaretBlink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = 500 * time.Millisecond
		const wakeAfter = 125 * time.Millisecond
		const owner ui.ID = "editor"
		size := ui.Size{Width: 320, Height: 240}
		p := &blinkPlatform{loopPlatform: loopPlatform{viewport: size, skip: 1}, focus: true}
		state := widget.NewTextState()
		state.SetText("a b")
		editor := widget.NewInputBox(owner, state, widget.DefaultStyle(), nil)
		d := &demo{platform: p, content: editor, tabState: widget.NewTabState()}
		if err := d.router.Register(editor); err != nil {
			t.Fatal(err)
		}
		if err := d.router.Focus(owner); err != nil {
			t.Fatal(err)
		}
		checkPaint := func(text string, visible bool) {
			t.Helper()
			if p.intent.Owner != owner || p.area.Owner != owner {
				t.Fatalf("paint lost editor intent or area: %+v, %+v", p.intent, p.area)
			}
			if !slices.ContainsFunc(d.paintCommands, func(c ui.PaintCommand) bool { return c.Type == ui.PaintText && c.Text == text }) {
				t.Fatalf("paint missing text %q", text)
			}
			if got := slices.ContainsFunc(d.paintCommands, func(c ui.PaintCommand) bool {
				return c.Type == ui.PaintRect && c.Rect.Width == 1 && c.Rect.X == p.area.Cursor && c.Color == widget.DefaultStyle().TextColor
			}); got != visible {
				t.Fatalf("caret painted = %v, want %v", got, visible)
			}
		}
		quit := sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}
		waits := 0
		var area ui.TextInputArea
		p.timedWait = func(timeout time.Duration) (sdl3.EventResult, bool) {
			waits++
			want := interval
			switch waits {
			case 1:
				want = frameDelay
			case 3:
				want = interval - wakeAfter
			}
			if timeout != want {
				t.Fatalf("wait %d = %s, want %s", waits, timeout, want)
			}
			switch waits {
			case 1:
				if p.presents != 0 || p.area != (ui.TextInputArea{}) {
					t.Fatal("skipped frame published its caret geometry")
				}
			case 2:
				checkPaint("a b", true)
				area = p.area
				time.Sleep(wakeAfter)
				return sdl3.EventResult{Wake: true}, true
			case 3:
				checkPaint("a b", true)
			case 4:
				checkPaint("a b", false)
				if p.area != area {
					t.Fatalf("hidden caret changed geometry: %+v to %+v", area, p.area)
				}
				time.Sleep(20 * time.Millisecond)
				return sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Text: "  "}}, true
			case 5:
				checkPaint("a b  ", true)
				if p.area.Cursor <= area.Cursor || p.area.Bounds != area.Bounds {
					t.Fatalf("space insertion did not advance caret within the same field: %+v to %+v", area, p.area)
				}
			case 6:
				checkPaint("a b  ", false)
				p.viewport = ui.Size{}
				return sdl3.EventResult{GeometryChanged: true, CancelPointer: true}, true
			case 7:
				checkPaint("a b  ", true)
				return quit, true
			default:
				t.Fatalf("unexpected timed wait %d", waits)
			}
			time.Sleep(timeout)
			return sdl3.EventResult{}, false
		}
		idle := 0
		p.wait = func() sdl3.EventResult {
			idle++
			if idle != 1 || waits != 6 || p.presents != 5 || p.area != (ui.TextInputArea{}) {
				t.Fatalf("unexpected idle %d after %d timed waits and %d presents, area %+v", idle, waits, p.presents, p.area)
			}
			p.viewport = size
			return sdl3.EventResult{GeometryChanged: true, Redraw: true}
		}
		if err := d.runEventLoop(); err != nil {
			t.Fatal(err)
		}
		if waits != 7 || idle != 1 || d.blinkDeadlines != nil || d.blinkOwner != "" {
			t.Fatalf("loop did not complete and tear down blink: waits=%d idle=%d owner=%q", waits, idle, d.blinkOwner)
		}
	})
}
