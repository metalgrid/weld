package widget

import (
	"fmt"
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
	labels []*Label
	root   *ui.Container
	styled ui.LayoutContext
	// The nil stylesheet takes the existing default-style path in Label.Layout.
	resolved ui.LayoutContext
}

func newPrismBaseline() *prismBaseline {
	fixture := &prismBaseline{
		labels: make([]*Label, prismBaselineLabels),
		styled: ui.LayoutContext{StyleSheet: PrismLightTheme().Stylesheet},
	}
	cells := make([]ui.GridCell, prismBaselineLabels)
	for i := range cells {
		label := NewLabel(ui.ID(fmt.Sprintf("label-%03d", i)), fmt.Sprintf("L%03d", i), DefaultStyle())
		fixture.labels[i] = label
		cells[i] = ui.GridCell{Element: label, Row: i / prismBaselineColumns, Column: i % prismBaselineColumns}
	}
	fixture.root = ui.NewColumn("content", ui.NewGrid("labels", prismBaselineRows, prismBaselineColumns, cells...))
	return fixture
}

func (f *prismBaseline) resolve() error {
	for _, label := range f.labels {
		if err := label.resolveStyle(&f.styled, label, &label.style); err != nil {
			return err
		}
	}
	return nil
}

func (f *prismBaseline) layout(context *ui.LayoutContext) (ui.Size, error) {
	// Use the existing deterministic text measurement fallback, without a font service.
	return f.root.Layout(context, ui.Constraints{Max: ui.Size{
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

func (f *prismBaseline) check(tb testing.TB) (ui.Size, []ui.PaintCommand) {
	tb.Helper()
	// Warm the pipeline once on the retained tree and use that output as the reference.
	size, err := f.layout(&f.styled)
	if err != nil {
		tb.Fatal(err)
	}
	if want := (ui.Size{Width: 1920, Height: 2600}); size != want {
		tb.Fatalf("styled layout size = %+v, want %+v", size, want)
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

	styles := make([]Style, len(f.labels))
	for i, label := range f.labels {
		styles[i] = label.style
	}
	if err := f.resolve(); err != nil {
		tb.Fatal(err)
	}
	for i, label := range f.labels {
		if !reflect.DeepEqual(label.style, styles[i]) {
			tb.Fatalf("style changed on repeat resolution for %s", label.ID())
		}
	}
	return size, commands
}

func (f *prismBaseline) checkResolvedLayout(tb testing.TB, size ui.Size, commands []ui.PaintCommand) {
	tb.Helper()
	for _, label := range f.labels {
		label.defaultStyle = label.style
	}
	got, err := f.layout(&f.resolved)
	if err != nil {
		tb.Fatal(err)
	}
	if got != size {
		tb.Fatalf("resolved layout size = %+v, want %+v", got, size)
	}
	if !reflect.DeepEqual(f.paint(), commands) {
		tb.Fatal("paint output changed on repeat layout with pre-resolved styles")
	}
}

func TestPrismBaseline1000Labels(t *testing.T) {
	fixture := newPrismBaseline()
	size, commands := fixture.check(t)
	fixture.checkResolvedLayout(t, size, commands)
}

func BenchmarkPrismBaseline1000Labels(b *testing.B) {
	b.Run("ResolveStyles", func(b *testing.B) {
		fixture := newPrismBaseline()
		fixture.check(b)
		b.ReportAllocs()
		for b.Loop() {
			if err := fixture.resolve(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("LayoutPreResolved", func(b *testing.B) {
		fixture := newPrismBaseline()
		size, commands := fixture.check(b)
		fixture.checkResolvedLayout(b, size, commands)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := fixture.layout(&fixture.resolved); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("PaintCommands", func(b *testing.B) {
		fixture := newPrismBaseline()
		size, commands := fixture.check(b)
		fixture.checkResolvedLayout(b, size, commands)
		b.ReportAllocs()
		for b.Loop() {
			fixture.paint()
		}
	})
}
