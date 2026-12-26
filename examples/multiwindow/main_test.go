package main

import (
	"math"
	"testing"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	testWindowWidth  = 500
	testWindowHeight = 420
	testButtonWidth  = 190
	testButtonHeight = 40
)

func TestCounterWindowsLayoutAndPaint(t *testing.T) {
	for _, main := range []bool{true, false} {
		t.Run(map[bool]string{true: "main", false: "secondary"}[main], func(t *testing.T) {
			c := newTestCounter(t, main)
			frame := c.paintFrame(t)
			buttons := []ui.ID{"increment", "close", "send", "reload", "quit"}
			if main {
				buttons = append(buttons, "reopen-secondary")
			}
			for _, id := range buttons {
				bounds, ok := frame.AccessibilityBounds(id)
				if !ok {
					t.Fatalf("%s has no hit area at default size", id)
				}
				const tolerance = 0.0001
				if math.Abs(float64(bounds.Width-testButtonWidth)) > tolerance || math.Abs(float64(bounds.Height-testButtonHeight)) > tolerance {
					t.Errorf("%s hit area = %+v; want full %dx%d button", id, bounds, testButtonWidth, testButtonHeight)
				}
				if bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.Width > testWindowWidth || bounds.Y+bounds.Height > testWindowHeight {
					t.Errorf("%s hit area is outside the window: %+v", id, bounds)
				}
				for _, other := range buttons {
					if other <= id {
						continue
					}
					otherBounds, _ := frame.AccessibilityBounds(other)
					if rectanglesOverlap(bounds, otherBounds) {
						t.Errorf("%s and %s overlap: %+v and %+v", id, other, bounds, otherBounds)
					}
				}
			}

			wantFill := ui.Color{R: 0xdc, G: 0xe8, B: 0xf7, A: 255}
			wantInk := ui.Color{R: 0x17, G: 0x20, B: 0x33, A: 255}
			if !main {
				wantFill = ui.Color{R: 0x29, G: 0x36, B: 0x4b, A: 255}
				wantInk = ui.Color{R: 0xf5, G: 0xf9, B: 0xff, A: 255}
			}
			assertButtonColors(t, frame, wantFill, wantInk)
			assertLabelNames(t, c)
		})
	}
}

func TestCounterUpdatesAccessibilityNames(t *testing.T) {
	c := newTestCounter(t, true)
	c.increment()
	if got, want := accessibilityName(t, c.label), "Main counter: 1"; got != want {
		t.Fatalf("counter name = %q; want %q", got, want)
	}
	c.setStatus("Updated status")
	if got, want := accessibilityName(t, c.status), "Main counter status: Updated status"; got != want {
		t.Fatalf("status name = %q; want %q", got, want)
	}
}

func newTestCounter(t *testing.T, main bool) *counter {
	t.Helper()
	d := &demo{themeDir: "theme", primary: true}
	c := &counter{demo: d, main: main}
	root, err := c.build(nil)
	if err != nil {
		t.Fatal(err)
	}
	c.root = root
	return c
}

func (c *counter) paintFrame(t *testing.T) *ui.PaintContext {
	t.Helper()
	size := ui.Size{Width: testWindowWidth, Height: testWindowHeight}
	if _, err := c.root.Layout(nil, ui.Constraints{Min: size, Max: size}); err != nil {
		t.Fatal(err)
	}
	frame := ui.NewPaintContext(ui.Point{})
	frame.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
	frame.EnableAccessibilityBounds()
	c.root.Paint(frame)
	return frame
}

func assertButtonColors(t *testing.T, frame *ui.PaintContext, fill, ink ui.Color) {
	t.Helper()
	var foundFill, foundInk bool
	for _, command := range frame.Commands() {
		if (command.Type == ui.PaintRect || command.Type == ui.PaintRoundedRect) && command.Color == fill {
			foundFill = true
		}
		if command.Type == ui.PaintText && command.Color == ink && command.FontSize == 14 {
			foundInk = true
		}
	}
	if !foundFill || !foundInk {
		t.Errorf("button paint does not contain fill %+v (fill found: %v) and text ink %+v (text found: %v)", fill, foundFill, ink, foundInk)
	}
}

func assertLabelNames(t *testing.T, c *counter) {
	t.Helper()
	if got, want := accessibilityName(t, c.label), c.heading()+": 0"; got != want {
		t.Errorf("counter name = %q; want %q", got, want)
	}
	want := c.heading() + " status: Edit the CSS files while this app runs."
	if got := accessibilityName(t, c.status); got != want {
		t.Errorf("status name = %q; want %q", got, want)
	}
}

func accessibilityName(t *testing.T, label *widget.Label) string {
	t.Helper()
	return label.Accessibility().Name
}

func rectanglesOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}
