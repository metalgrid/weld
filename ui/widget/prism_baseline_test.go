package widget

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/metalgrid/weld/ui"
)

const (
	prismBaselineColumns = 20
	prismBaselineRows    = 50
	prismBaselineLabels  = prismBaselineColumns * prismBaselineRows
	prismBaselineWidth   = 1920
	prismBaselineHeight  = 1080
	prismBaselineRowSize = 52
	prismBaselineScroll  = 312
)

type prismBaseline struct {
	labels []ui.Element
	root   *ui.Container
	theme  *FileTheme
}

func newPrismBaseline(style Style) *prismBaseline {
	fixture := &prismBaseline{labels: make([]ui.Element, prismBaselineLabels)}
	cells := make([]ui.GridCell, prismBaselineLabels)
	for i := range cells {
		label := NewLabel(ui.ID(fmt.Sprintf("label-%03d", i)), fmt.Sprintf("L%03d", i), style)
		fixture.labels[i] = label
		cells[i] = ui.GridCell{Element: label, Row: i / prismBaselineColumns, Column: i % prismBaselineColumns}
	}
	fixture.root = ui.NewColumn("content", ui.NewGrid("labels", prismBaselineRows, prismBaselineColumns, cells...))
	return fixture
}

func prismBaselineStyle() Style {
	// This is the old Prism Light label style, independent of file theme resolution.
	style := DefaultStyle()
	style.TextColor = ui.Color{R: 24, G: 32, B: 48, A: 255}
	style.BackgroundColor = ui.Color{R: 224, G: 235, B: 250, A: 255}
	style.SelectionColor = ui.Color{R: 45, G: 95, B: 210, A: 255}
	style.BorderRadius = 12
	style.Gradient = &ui.Gradient{
		From: ui.Color{R: 255, G: 255, B: 255, A: 255},
		To:   ui.Color{R: 190, G: 215, B: 250, A: 255},
	}
	style.Shadow = &ui.Shadow{Offset: ui.Point{Y: 4}, Blur: 6, Spread: 1}
	style.ShadowColor = ui.Color{R: 28, G: 43, B: 74, A: 32}
	return style
}

func (f *prismBaseline) attach(tb testing.TB) {
	tb.Helper()
	dir := tb.TempDir()
	base := filepath.Join(dir, "base.css")
	light := filepath.Join(dir, "light.css")
	dark := filepath.Join(dir, "dark.css")
	for path, source := range map[string]string{base: "", light: testPrismLightCSS, dark: testPrismDarkCSS} {
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	theme, err := LoadFileTheme(base, light, dark, f.labels...)
	if err != nil {
		tb.Fatal(err)
	}
	f.theme = theme
}

func (f *prismBaseline) layout() (ui.Size, error) {
	// Use the existing deterministic text measurement fallback, without a font service.
	return f.root.Layout(nil, ui.Constraints{Max: ui.Size{
		Width: prismBaselineWidth, Height: prismBaselineRows * prismBaselineRowSize,
	}})
}

func (f *prismBaseline) paint() []ui.PaintCommand {
	viewport := ui.NewPaintContext(ui.Point{})
	viewport.SetClip(ui.Rect{Width: prismBaselineWidth, Height: prismBaselineHeight})
	// The content container adds a nested clip at this fixed scroll offset.
	// Recording still emits every label; there is no renderer-side culling here.
	content := viewport.Child(ui.Point{Y: -prismBaselineScroll})
	f.root.Paint(content)
	return content.Commands()
}

func (f *prismBaseline) check(tb testing.TB) {
	tb.Helper()
	size, err := f.layout()
	if err != nil {
		tb.Fatal(err)
	}
	if want := (ui.Size{Width: 1920, Height: 2600}); size != want {
		tb.Fatalf("layout size = %+v, want %+v", size, want)
	}
	commands := f.paint()
	if len(commands) != prismBaselineLabels {
		tb.Fatalf("paint commands = %d, want %d", len(commands), prismBaselineLabels)
	}
	color := ui.Color{R: 24, G: 32, B: 48, A: 255} // Prism Light label color.
	clip := ui.Rect{Width: 1920, Height: 1080}
	// Each cell is 96 by 52. Prism's shadow insets and label padding put the
	// text at (15, 11) within the cell, before the 312-pixel scroll offset.
	for i, command := range commands {
		want := ui.PaintCommand{
			Type: ui.PaintText, Text: fmt.Sprintf("L%03d", i), Color: color, FontSize: 16,
			Rect: ui.Rect{
				X: float32(i%20*96 + 15), Y: float32(i/20*52 - 301), Width: 38.4, Height: 19.2,
			},
			Clip: &clip,
		}
		if !reflect.DeepEqual(command, want) {
			tb.Fatalf("paint command %d = %+v (clip %v), want %+v (clip %v)", i, command, command.Clip, want, want.Clip)
		}
	}
}

func TestPrismBaseline1000Labels(t *testing.T) {
	compiled := newPrismBaseline(DefaultStyle())
	compiled.attach(t)
	compiled.check(t)
	want := prismBaselineStyle()
	for _, label := range compiled.labels {
		style, err := compiled.theme.HostStyle(label)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(style, want) {
			t.Fatalf("compiled style for %s = %+v, want %+v", label.ID(), style, want)
		}
	}
	newPrismBaseline(want).check(t)
}

func BenchmarkPrismBaseline1000Labels(b *testing.B) {
	b.Run("ResolveStyles", func(b *testing.B) {
		fixture := newPrismBaseline(DefaultStyle())
		fixture.attach(b)
		fixture.check(b)
		b.ReportAllocs()
		// Measure compiled host lookups and owned style copies, not CSS compilation.
		for b.Loop() {
			for _, label := range fixture.labels {
				if _, err := fixture.theme.HostStyle(label); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
	b.Run("LayoutPreResolved", func(b *testing.B) {
		fixture := newPrismBaseline(prismBaselineStyle())
		fixture.check(b)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := fixture.layout(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("PaintCommands", func(b *testing.B) {
		fixture := newPrismBaseline(prismBaselineStyle())
		fixture.check(b)
		b.ReportAllocs()
		for b.Loop() {
			fixture.paint()
		}
	})
}
