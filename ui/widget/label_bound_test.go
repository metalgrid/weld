package widget_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func TestLabelScopedFixedBorderBox(t *testing.T) {
	bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: "caption", Type: "label"}}, css.ThemeLight)
	if err != nil {
		t.Fatal(err)
	}
	base := []css.Source{{Name: "base.css", Text: `label { width: 100px; height: 100px; padding: 2px 3px 4px 5px; font-size: 15px; }`}}
	if err := bindings.Reload(base, nil, nil); err != nil {
		t.Fatal(err)
	}
	lookup := func() presentation.Binding {
		t.Helper()
		frame, ok := bindings.Snapshot()
		if !ok {
			t.Fatal("missing published snapshot")
		}
		binding, ok := frame.Lookup("caption", 0)
		if !ok {
			t.Fatal("missing caption binding")
		}
		return binding
	}
	ink := ui.Color{R: 32, G: 48, B: 64, A: 255}
	scoped := presentation.LayoutStyle{Binding: lookup(), FontSize: 12, TextColorFallback: ink, FixedBorderBox: true}
	label := widget.NewLabel("caption", "old", widget.DefaultStyle())
	size := ui.Size{Width: 29, Height: 20}
	tight := ui.Constraints{Min: size, Max: size}
	layout := &ui.LayoutContext{Measure: labelMetrics}
	if got, err := presentation.LayoutBound(label, layout, tight, scoped); err != nil || got != size {
		t.Fatalf("LayoutBound() = %+v, %v; want fixed box", got, err)
	}
	commands := func() []ui.PaintCommand {
		paint := ui.NewPaintContext(ui.Point{X: .75, Y: .75})
		label.Paint(paint)
		return paint.Commands()
	}
	want := []ui.PaintCommand{{
		Type: ui.PaintText, Text: "old", FontSize: 12, Color: ink,
		Rect: ui.Rect{X: 6, Y: 5, Width: 15, Height: 9},
		Clip: new(ui.Rect{X: 5.75, Y: 2.75, Width: 21, Height: 14}),
	}}
	if got := commands(); !reflect.DeepEqual(got, want) {
		t.Fatalf("scoped paint = %+v; want left alignment and frame defaults %+v", got, want)
	}
	label.SetText("new")
	label.SetFont("new.ttf", 23)
	cause := errors.New("font measurement failed")
	failed := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
		if text != "new" || font != "new.ttf" || size != 12 {
			t.Fatalf("did not measure updated inputs and scoped font size: %q, %q, %g", text, font, size)
		}
		return ui.Size{}, cause
	}}
	if _, err := presentation.LayoutBound(label, failed, tight, scoped); !errors.Is(err, cause) {
		t.Fatalf("failed scoped layout = %v; want wrapped measurement error", err)
	}
	if got := commands(); !reflect.DeepEqual(got, want) {
		t.Fatalf("failed scoped measurement changed paint: %+v", got)
	}
	for _, invalid := range []string{`margin-left: 1px;`, `shadow: 2px 0 0 0 #123;`} {
		if err := bindings.Reload(base, []css.Source{{Name: "light.css", Text: `label { ` + invalid + ` }`}}, nil); err != nil {
			t.Fatal(err)
		}
		scoped.Binding = lookup()
		if _, err := presentation.LayoutBound(label, layout, tight, scoped); err == nil || !strings.Contains(err.Error(), "fixed border box does not support nonzero margin or outward host shadow") {
			t.Fatalf("LayoutBound() with %q = %v; want rejection", invalid, err)
		}
		if got := commands(); !reflect.DeepEqual(got, want) {
			t.Fatalf("rejected fixed box changed paint: %+v", got)
		}
	}
	if _, err := label.Layout(layout, tight); err != nil {
		t.Fatal(err)
	}
	if got := commands(); len(got) != 1 || got[0].Text != "new" || got[0].FontPath != "new.ttf" || got[0].FontSize != 23 || got[0].Clip != nil {
		t.Fatalf("scoped layout leaked into later ordinary layout: %+v", got)
	}
}
