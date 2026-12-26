package surface

import (
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
)

func TestTransparentLayersRetainGeometry(t *testing.T) {
	registry, err := css.NewRegistry([]css.Subject{
		{Root: true},
		{Classes: []string{"track"}},
		{Classes: []string{"track"}, Part: "highlight"},
		{Classes: []string{"track"}, Part: "shadow"},
		{Classes: []string{"track"}, Part: "glow"},
	})
	if err != nil {
		t.Fatal(err)
	}
	styles, err := css.Compile(registry, []css.Source{{Name: "geometry.css", Text: `
		.track { background-color: #fff; border-color: transparent; border-width: 3px; }
		.track::part(highlight) { background-color: transparent; height: 2px; }
		.track::part(shadow) { background-color: transparent; height: 7px; width: 3px; margin-top: 2px; }
		.track::part(glow) { background-color: transparent; height: 5px; width: 2px; margin-top: 1px; }
	`}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	base, _ := styles.Style(1)
	highlight, _ := styles.Style(2)
	shadow, _ := styles.Style(3)
	glow, _ := styles.Style(4)
	style := NewStyle(base, Parts{Highlight: highlight, Shadow: shadow, Glow: glow})
	if style.HasLayers() {
		t.Fatal("transparent layers should not count as visible")
	}

	// Replace only paint colors, as a control can do without laying out again.
	ink := ui.Color{A: 255}
	style.border, style.highlight, style.effects[0].color, style.effects[1].color = ink, ink, ink, ink
	context := ui.NewPaintContext(ui.Point{})
	Painter{Context: context}.Surface(ui.Rect{Width: 40, Height: 20}, style)
	commands := context.Commands()
	if len(commands) != 5 {
		t.Fatalf("painted %d commands; want shadow, glow, border, inner fill, and highlight", len(commands))
	}
	if got, want := commands[0].Shadow, (ui.Shadow{Blur: 7, Spread: 3, Offset: ui.Point{Y: 2}}); got != want {
		t.Errorf("shadow = %+v; want %+v", got, want)
	}
	if got, want := commands[1].Shadow, (ui.Shadow{Blur: 5, Spread: 2, Offset: ui.Point{Y: 1}}); got != want {
		t.Errorf("glow = %+v; want %+v", got, want)
	}
	if got, want := commands[3].Rect, (ui.Rect{X: 3, Y: 3, Width: 34, Height: 14}); got != want {
		t.Errorf("inner fill = %+v; want %+v", got, want)
	}
	if got := commands[4].Rect.Height; got != 2 {
		t.Errorf("highlight height = %v; want 2", got)
	}
}
