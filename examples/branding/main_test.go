package main

import (
	"bytes"
	"errors"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

func TestWindowBranding(t *testing.T) {
	for _, appID := range []string{defaultAppID, ""} {
		options, err := (branding{appID: appID}).options()
		if err != nil {
			t.Fatal(err)
		}
		if options.AppID != appID || options.Icon.Size() != image.Pt(48, 48) {
			t.Fatalf("app ID = %q, icon size = %v; want %q and (48,48)", options.AppID, options.Icon.Size(), appID)
		}
		if len(options.Cursors) != 2 {
			t.Fatalf("got %d custom cursors; want 2", len(options.Cursors))
		}
		for _, kind := range []ui.Cursor{ui.CursorDefault, ui.CursorPointer} {
			c := options.Cursors[kind]
			if c.Hotspot != image.Pt(4, 11) || c.Image.Size() != image.Pt(28, 28) || c.Image2x.Size() != image.Pt(56, 56) {
				t.Errorf("cursor %v: hotspot %v, sizes %v and %v", kind, c.Hotspot, c.Image.Size(), c.Image2x.Size())
			}
		}
	}
}

func TestCursorArtwork(t *testing.T) {
	art := cursorArtwork()
	for _, scale := range []int{1, 2} {
		arrow, pointer := art[0].raster(scale), art[1].raster(scale)
		if bytes.Equal(arrow.Pix, pointer.Pix) {
			t.Errorf("at %d×, the default and pointer cursors have identical pixels", scale)
		}
	}
	for _, a := range art {
		t.Run(a.name, func(t *testing.T) {
			for _, scale := range []int{1, 2} {
				raster := a.raster(scale)
				tip := image.Pt(4, 11).Mul(scale)
				if raster.RGBAAt(tip.X, tip.Y).A != 255 || raster.RGBAAt(tip.X-1, tip.Y).A != 0 {
					t.Errorf("at %d×, cursor tip is not at %v", scale, tip)
				}
				if raster.RGBAAt(0, 0).A != 0 {
					t.Errorf("at %d×, cursor corner is not transparent", scale)
				}
			}
			regular, highDPI := a.raster(1), a.raster(2)
			for y := range highDPI.Bounds().Dy() {
				for x := range highDPI.Bounds().Dx() {
					if highDPI.RGBAAt(x, y) != regular.RGBAAt(x/2, y/2) {
						return
					}
				}
			}
			t.Error("2× artwork simply duplicates 1× pixels")
		})
	}
}

func TestThemedCursorAndButtonBehavior(t *testing.T) {
	for _, palette := range []struct {
		name   string
		light  bool
		accent ui.Color
	}{
		{"dark", false, ui.Color{R: 107, G: 244, B: 196, A: 255}},
		{"light", true, ui.Color{R: 8, G: 96, B: 75, A: 255}},
	} {
		t.Run(palette.name, func(t *testing.T) {
			demo := branding{light: palette.light}
			options, err := demo.options()
			if err != nil {
				t.Fatal(err)
			}
			root, err := demo.build(&windowProbe{}, options.Icon)
			if err != nil {
				t.Fatal(err)
			}
			size := ui.Size{Width: windowWidth, Height: windowHeight}
			if _, err := root.Layout(nil, ui.Constraints{Min: size, Max: size}); err != nil {
				t.Fatal(err)
			}
			frame := ui.NewPaintContext(ui.Point{})
			frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
			frame.EnableAccessibilityBounds()
			root.Paint(frame)
			var themedStatus, paintedIcon bool
			for _, cmd := range frame.Commands() {
				themedStatus = themedStatus || cmd.Text == "No signals sent yet." && cmd.Color == palette.accent
				paintedIcon = paintedIcon || cmd.Image != nil && cmd.Image.Image == options.Icon
			}
			if !themedStatus || !paintedIcon {
				t.Fatalf("CSS-colored status painted = %t; matching window icon painted = %t", themedStatus, paintedIcon)
			}

			point := func(id ui.ID) ui.Point {
				t.Helper()
				box, ok := frame.AccessibilityBounds(id)
				if !ok || box.Width < 150 || box.Height < 40 {
					t.Fatalf("%q is missing or clipped: %v", id, box)
				}
				return ui.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
			}
			send, locked := point("send"), point("locked")
			cursor := root.(ui.CursorProvider)
			if cursor.CursorAt(send) != ui.CursorPointer || cursor.CursorAt(locked) != ui.CursorDefault || cursor.CursorAt(ui.Point{X: 2, Y: 2}) != ui.CursorDefault {
				t.Fatal("want pointer on the enabled action and default on the disabled action and background")
			}

			var router ui.Router
			registerTree(t, &router, root)
			click := func(p ui.Point, wantHandled bool) {
				t.Helper()
				for _, event := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
					handled, err := router.Route(ui.Event{Type: event, Pointer: p, Target: root.ID()})
					if err != nil || handled != wantHandled {
						t.Fatalf("event %v at %v: handled = %t, err = %v; want handled = %t", event, p, handled, err, wantHandled)
					}
				}
			}
			assertOneSignal := func() {
				t.Helper()
				if _, err := root.Layout(nil, ui.Constraints{Min: size, Max: size}); err != nil {
					t.Fatal(err)
				}
				updated := ui.NewPaintContext(ui.Point{})
				root.Paint(updated)
				for _, cmd := range updated.Commands() {
					if cmd.Text == "Signals sent: 1" {
						return
					}
				}
				t.Fatal("status should report exactly one signal sent")
			}
			click(send, true)
			assertOneSignal()
			click(locked, false)
			assertOneSignal()
			if err := router.Focus("locked"); err == nil {
				t.Fatal("the disabled action accepted keyboard focus")
			}
		})
	}
}

func TestWindowModes(t *testing.T) {
	for _, test := range []struct {
		name string
		demo branding
	}{
		{"default", branding{}},
		{"frameless", branding{frameless: true}},
		{"fixed", branding{fixed: true}},
		{"fullscreen", branding{fullscreen: true}},
		{"combined", branding{frameless: true, fixed: true, fullscreen: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			options, err := test.demo.options()
			if err != nil {
				t.Fatal(err)
			}
			if options.Frameless != test.demo.frameless || options.FixedSize != test.demo.fixed || options.Fullscreen != test.demo.fullscreen {
				t.Fatalf("options did not preserve the requested modes: %+v", options)
			}
			wantWidth, wantHeight := minWidth, minHeight
			if test.demo.fixed {
				wantWidth, wantHeight = 0, 0
			}
			if options.MinWidth != wantWidth || options.MinHeight != wantHeight || options.MaxWidth != 0 || options.MaxHeight != 0 {
				t.Errorf("size limits = min (%d, %d), max (%d, %d); want min (%d, %d), no max",
					options.MinWidth, options.MinHeight, options.MaxWidth, options.MaxHeight, wantWidth, wantHeight)
			}
		})
	}
}

func TestFullscreenShortcutsUseObservedState(t *testing.T) {
	demo := branding{fullscreen: true}
	options, err := demo.options()
	if err != nil {
		t.Fatal(err)
	}
	w := &windowProbe{fullscreen: true}
	if _, err := demo.build(w, options.Icon); err != nil {
		t.Fatal(err)
	}
	toggle, exit := w.shortcuts["F11"], w.shortcuts["Escape"]
	if toggle == nil || exit == nil {
		t.Fatal("expected window-wide F11 and Escape shortcuts")
	}

	exit()
	// The requests are queued: until the observer reports a change, F11
	// still sees fullscreen and requests another exit.
	toggle()
	w.fullscreen = false
	exit()
	toggle()
	w.fullscreen = true
	toggle()
	if want := []bool{false, false, true, false}; !slices.Equal(w.requests, want) {
		t.Errorf("fullscreen requests = %v; want %v", w.requests, want)
	}
	if w.closes != 0 {
		t.Errorf("fullscreen shortcuts closed the window %d times", w.closes)
	}
}

func TestShortcutBindingFailureAbortsBuild(t *testing.T) {
	demo := branding{}
	options, err := demo.options()
	if err != nil {
		t.Fatal(err)
	}
	for _, shortcut := range []string{"F11", "Escape"} {
		t.Run(shortcut, func(t *testing.T) {
			w := &windowProbe{failBinding: shortcut}
			root, err := demo.build(w, options.Icon)
			if root != nil || !errors.Is(err, weld.ErrShortcutConflict) || !strings.Contains(err.Error(), "bind "+shortcut) {
				t.Errorf("build = (%v, %v); want a wrapped %s binding error", root, err, shortcut)
			}
		})
	}
}

func TestButtonsFitAtSmallActualSizes(t *testing.T) {
	for _, test := range []struct {
		name      string
		frameless bool
	}{{"framed", false}, {"frameless", true}} {
		t.Run(test.name, func(t *testing.T) {
			demo := branding{frameless: test.frameless}
			options, err := demo.options()
			if err != nil {
				t.Fatal(err)
			}
			w := &windowProbe{}
			root, err := demo.build(w, options.Icon)
			if err != nil {
				t.Fatal(err)
			}
			paint := func(size ui.Size) *ui.PaintContext {
				t.Helper()
				if _, err := root.Layout(nil, ui.Constraints{Min: size, Max: size}); err != nil {
					t.Fatal(err)
				}
				frame := ui.NewPaintContext(ui.Point{})
				frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
				frame.EnableAccessibilityBounds()
				root.Paint(frame)
				return frame
			}
			regular := paint(ui.Size{Width: windowWidth, Height: windowHeight})
			ids := []ui.ID{"send", "locked"}
			if demo.frameless {
				ids = append(ids, "close")
			}
			for _, size := range []ui.Size{{Width: minWidth, Height: minHeight}, {Width: 208, Height: 220}} {
				frame := paint(size)
				for _, id := range ids {
					want, _ := regular.AccessibilityBounds(id)
					got, visible := frame.AccessibilityBounds(id)
					if !visible || got.Height != want.Height || got.Width < 168 {
						t.Fatalf("at %v, %q bounds = %v (visible = %t); want height %v and width at least 168", size, id, got, visible, want.Height)
					}
				}
				if !demo.frameless {
					if _, visible := frame.AccessibilityBounds("close"); visible {
						t.Error("framed window showed the close button")
					}
					continue
				}
				if !slices.ContainsFunc(frame.Commands(), func(cmd ui.PaintCommand) bool { return cmd.Text == "Close window" }) {
					t.Error("frameless window did not paint the close caption")
				}
				box, _ := frame.AccessibilityBounds("close")
				point := ui.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
				if got := root.(ui.CursorProvider).CursorAt(point); got != ui.CursorPointer {
					t.Errorf("close cursor = %v; want pointer", got)
				}
				closes := w.closes
				var router ui.Router
				registerTree(t, &router, root)
				for _, event := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
					handled, err := router.Route(ui.Event{Type: event, Pointer: point, Target: root.ID()})
					if err != nil || !handled {
						t.Fatalf("close event %v: handled = %t, err = %v", event, handled, err)
					}
				}
				if w.closes != closes+1 {
					t.Errorf("close calls = %d; want %d", w.closes, closes+1)
				}
			}
		})
	}
}

type windowProbe struct {
	fullscreen  bool
	requests    []bool
	closes      int
	shortcuts   map[string]func()
	failBinding string
}

func (w *windowProbe) BindShortcut(key string, execute func(), _ ...weld.BindOption) error {
	if key == w.failBinding {
		return weld.ErrShortcutConflict
	}
	if w.shortcuts == nil {
		w.shortcuts = make(map[string]func())
	}
	w.shortcuts[key] = execute
	return nil
}

func (w *windowProbe) Fullscreen() bool { return w.fullscreen }

func (w *windowProbe) SetFullscreen(fullscreen bool) error {
	w.requests = append(w.requests, fullscreen)
	return nil
}

func (w *windowProbe) Close() error {
	w.closes++
	return nil
}

func registerTree(t *testing.T, router *ui.Router, element ui.Element) {
	t.Helper()
	if err := router.Register(element); err != nil {
		t.Fatal(err)
	}
	if parent, ok := element.(ui.InputChildrenProvider); ok {
		parent.InputChildren(func(child ui.Element, visible bool) bool {
			if visible {
				registerTree(t, router, child)
			}
			return true
		})
	}
}
