package widget_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	fileThemeScaleBase = `
		button.scale { background-color: var(--surface); }
		button.scale:hover { font-size: 18px; }
		button.scale:focus { font-size: 20px; }
		button#scale-0 { border-radius: 3px; }
	`
	fileThemeScaleEditedBase = `
		button.scale { background-color: var(--surface); }
		button.scale:focus { font-size: 20px; }
		button.scale:hover:focus { font-size: 22px; }
		button#scale-1 { border-radius: 7px; }
	`
)

type fileThemeScaleFiles struct{ base, light, dark string }

func newFileThemeScaleFiles(tb testing.TB) fileThemeScaleFiles {
	tb.Helper()
	dir := tb.TempDir()
	files := fileThemeScaleFiles{
		base:  filepath.Join(dir, "base.css"),
		light: filepath.Join(dir, "light.css"),
		dark:  filepath.Join(dir, "dark.css"),
	}
	files.write(tb, fileThemeScaleBase, `:root { --surface: #eee; }`, `:root { --surface: #222; }`)
	return files
}

func (f fileThemeScaleFiles) write(tb testing.TB, base, light, dark string) {
	tb.Helper()
	for _, file := range []struct{ path, css string }{{f.base, base}, {f.light, light}, {f.dark, dark}} {
		if err := os.WriteFile(file.path, []byte(file.css), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
}

func (f fileThemeScaleFiles) load(tb testing.TB, elements []ui.Element) *widget.FileTheme {
	tb.Helper()
	theme, err := widget.LoadFileTheme(f.base, f.light, f.dark, elements...)
	if err != nil {
		tb.Fatal(err)
	}
	return theme
}

func newFileThemeScaleButtons(count int) []ui.Element {
	buttons := make([]ui.Element, count)
	for i := range buttons {
		style := widget.DefaultStyle()
		style.Padding = float32(i + 1)
		button := widget.NewButton(ui.ID(fmt.Sprintf("scale-%d", i)), "Action", style, nil)
		button.SetStyleClasses("scale")
		button.SetStateMetadata(ui.StateMetadata{Hover: i%2 == 1, Focus: i%4 >= 2})
		buttons[i] = button
	}
	return buttons
}

func newFileThemeScaleLayout() (*ui.LayoutContext, ui.Constraints) {
	// Use deterministic text metrics to measure widget layout without a renderer.
	return &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
		return ui.Size{Width: float32(len(text)) * size / 2, Height: size}, nil
	}}, ui.Constraints{Max: ui.Size{Width: 4096, Height: 4096}}
}

func TestFileThemeScale50(t *testing.T) { testFileThemeScaleButtons(t, 50) }

func TestFileThemeScale1000(t *testing.T) { testFileThemeScaleButtons(t, 1000) }

func testFileThemeScaleButtons(t *testing.T, count int) {
	t.Helper()
	files := newFileThemeScaleFiles(t)
	buttons := newFileThemeScaleButtons(count)
	theme := files.load(t, buttons)
	context, constraints := newFileThemeScaleLayout()
	setDark := func(dark bool) {
		t.Helper()
		if err := theme.SetDark(dark); err != nil {
			t.Fatal(err)
		}
	}
	check := func(stage string, surface uint8, fonts [4]float32, idIndex int, radius float32) {
		t.Helper()
		for i, button := range buttons {
			want := widget.DefaultStyle()
			want.Padding = float32(i + 1)
			want.BackgroundColor = ui.Color{R: surface, G: surface, B: surface, A: 255}
			want.FontSize = fonts[i%4]
			if i == idIndex {
				want.BorderRadius = radius
			}
			if got, err := theme.HostStyle(button); err != nil || got != want {
				t.Fatalf("%s: HostStyle(%s) = %+v, %v; want %+v", stage, button.ID(), got, err, want)
			}
			wantHeight := want.FontSize + 2*want.Padding
			if got, err := button.Layout(context, constraints); err != nil || got.Height != wantHeight {
				t.Fatalf("%s: Layout(%s) = %+v, %v; want height %v", stage, button.ID(), got, err, wantHeight)
			}
		}
	}

	initialFonts := [4]float32{16, 18, 20, 20}
	editedFonts := [4]float32{16, 16, 20, 22}
	check("initial light", 0xee, initialFonts, 0, 3)
	setDark(true)
	check("initial dark", 0x22, initialFonts, 0, 3)

	files.write(t, fileThemeScaleEditedBase, `:root { --surface: #eee; }`, `:root { --surface: #333; }`)
	if err := theme.Reload(); err != nil {
		t.Fatal(err)
	}
	check("edited dark", 0x33, editedFonts, 1, 7)
	setDark(false)
	check("edited light", 0xee, editedFonts, 1, 7)
	setDark(true)

	// The invalid rule is in the inactive palette and matches a state not in use.
	// The otherwise valid dark edit must not be published either.
	files.write(t, fileThemeScaleEditedBase, `
		:root { --surface: #eee; }
		button#scale-49:focus { font-size: 0px; }
	`, `:root { --surface: #444; }`)
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "font size must be positive") {
		t.Fatalf("Reload() = %v; want rejection of zero font size", err)
	}
	check("dark after rejection", 0x33, editedFonts, 1, 7)
	setDark(false)
	check("light after rejection", 0xee, editedFonts, 1, 7)
}

func TestFileThemeScale1000Labels(t *testing.T) {
	const count = 1000
	labels := make([]ui.Element, count)
	for i := range labels {
		labels[i] = widget.NewLabel(ui.ID(fmt.Sprintf("label-%d", i)), "Label", widget.DefaultStyle())
	}
	files := newFileThemeScaleFiles(t)
	files.write(t, fmt.Sprintf(`
		label { color: var(--ink); }
		label#%s { font-size: 24px; }
	`, labels[count-1].ID()), `:root { --ink: #123; }`, `:root { --ink: #abc; }`)
	theme := files.load(t, labels)
	context, constraints := newFileThemeScaleLayout()
	for _, palette := range []struct {
		dark bool
		ink  ui.Color
	}{
		{false, ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}},
		{true, ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}},
	} {
		if err := theme.SetDark(palette.dark); err != nil {
			t.Fatal(err)
		}
		for i, label := range labels {
			want := widget.DefaultStyle()
			want.TextColor = palette.ink
			if i == count-1 {
				want.FontSize = 24
			}
			if got, err := theme.HostStyle(label); err != nil || got != want {
				t.Fatalf("dark=%t: HostStyle(%s) = %+v, %v; want %+v", palette.dark, label.ID(), got, err, want)
			}
			wantHeight := want.FontSize + 2*want.Padding
			if got, err := label.Layout(context, constraints); err != nil || got.Height != wantHeight {
				t.Fatalf("dark=%t: Layout(%s) = %+v, %v; want height %v", palette.dark, label.ID(), got, err, wantHeight)
			}
		}
	}
}

func TestFileThemeScale100Switches(t *testing.T) {
	const count = 100
	defaults := widget.DefaultStyle()
	defaults.Padding = 4
	lateDefaults := defaults
	lateDefaults.Padding = 9
	controls := make([]ui.Element, count)
	for i := range controls {
		style := defaults
		if i == count-1 {
			style = lateDefaults
		}
		state := widget.NewSwitchState()
		state.SetChecked(i%2 == 1 || i == count-1)
		controls[i] = widget.NewSwitch(ui.ID(fmt.Sprintf("switch-%d", i)), "Switch", state, style, nil)
	}

	base := fmt.Sprintf(`
		switch#%[1]s:checked::part(track) { background-color: var(--track); }
		switch#%[1]s:checked::part(thumb) { background-color: #abc; }
	`, controls[count-1].ID())
	files := newFileThemeScaleFiles(t)
	files.write(t, base, `:root { --track: #123; }`, `:root { --track: #456; }`)
	theme := files.load(t, controls)
	context, constraints := newFileThemeScaleLayout()
	check := func(stage string, lateTrack ui.Color) {
		t.Helper()
		for i, control := range controls {
			want := defaults
			track, thumb := want.BackgroundColor, want.TextColor
			if i%2 == 1 {
				track = want.SelectionColor
			}
			if i == count-1 {
				want = lateDefaults
				track, thumb = lateTrack, ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}
			}
			if got, err := theme.HostStyle(control); err != nil || got != want {
				t.Fatalf("%s: HostStyle(%s) = %+v, %v; want %+v", stage, control.ID(), got, err, want)
			}
			wantHeight := want.IndicatorSize + 2*want.Padding
			if got, err := control.Layout(context, constraints); err != nil || got.Height != wantHeight {
				t.Fatalf("%s: Layout(%s) = %+v, %v; want height %v", stage, control.ID(), got, err, wantHeight)
			}
			paint := ui.NewPaintContext(ui.Point{})
			control.Paint(paint)
			commands := paint.Commands()
			if len(commands) != 3 || commands[0].Type != ui.PaintRoundedRect || commands[1].Type != ui.PaintRoundedRect ||
				commands[0].Color != track || commands[1].Color != thumb {
				t.Fatalf("%s: Paint(%s) = %+v; want track %v and thumb %v", stage, control.ID(), commands, track, thumb)
			}
		}
	}
	lightTrack := ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
	darkTrack := ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
	check("initial light", lightTrack)
	if err := theme.SetDark(true); err != nil {
		t.Fatal(err)
	}
	check("initial dark", darkTrack)

	// Removing the ID rules makes every switch share a CSS representative for
	// each projected state. Only the last default disagrees with the shared rule.
	// The invalid light palette and focus state are both inactive.
	files.write(t, `switch::part(track) { background-color: var(--track); }`, `
		:root { --track: #aaa; }
		switch:focus { padding-left: 4px; }
	`, `:root { --track: #789; }`)
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "validate light palette") ||
		!strings.Contains(err.Error(), "nonuniform effective padding") {
		t.Fatalf("Reload() = %v; want rejection of nonuniform padding in the inactive light palette", err)
	}
	check("dark after rejection", darkTrack)
	if err := theme.SetDark(false); err != nil {
		t.Fatal(err)
	}
	check("light after rejection", lightTrack)
}

func TestFileThemeScaleHostLimit(t *testing.T) {
	labels := make([]ui.Element, 4096)
	for i := range labels {
		labels[i] = widget.NewLabel(ui.ID(fmt.Sprintf("label-%d", i)), "Label", widget.DefaultStyle())
	}
	files := newFileThemeScaleFiles(t)
	files.write(t, `label { font-size: 24px; }`, "", "")
	theme := files.load(t, labels)
	for _, label := range labels {
		if got, err := theme.HostStyle(label); err != nil || got.FontSize != 24 {
			t.Fatalf("HostStyle(%s) = %+v, %v; want font size 24", label.ID(), got, err)
		}
	}
}

func TestFileThemeScale4096ButtonsWithOptionalParts(t *testing.T) {
	buttons := newFileThemeScaleButtons(4096)
	files := newFileThemeScaleFiles(t)
	files.write(t, `
		button.scale { padding: 1px 2px; height: 24px; }
		button.scale::part(label) { padding: 0; }
		button.scale::part(icon) { width: 10px; }
		button.scale:focus::part(glow) { background-color: #abc; }
	`, "", "")
	theme := files.load(t, buttons)
	context, constraints := newFileThemeScaleLayout()
	for i, button := range buttons {
		if got, err := button.Layout(context, constraints); err != nil || got != (ui.Size{Width: 52, Height: 24}) {
			t.Fatalf("Layout(%s) = %+v, %v; want 52x24", button.ID(), got, err)
		}
		if got, err := theme.HostStyle(button); err != nil || got.Padding != float32(i+1) {
			t.Fatalf("HostStyle(%s) = %+v, %v; want constructor padding %v", button.ID(), got, err, i+1)
		}
	}
	paint := ui.NewPaintContext(ui.Point{})
	buttons[len(buttons)-1].Paint(paint)
	if commands := paint.Commands(); len(commands) != 3 || commands[0].Type != ui.PaintShadow || commands[2].Text != "Action" {
		t.Fatalf("Paint focused Button = %+v; want glow, background and full label", commands)
	}
}

func TestPlainFileThemedButtonAllocations(t *testing.T) {
	files := newFileThemeScaleFiles(t)
	files.write(t, `button { color: #abc; padding: 2px; }`, "", "")
	button := widget.NewButton("plain", "Action", widget.DefaultStyle(), nil)
	context, constraints := newFileThemeScaleLayout()
	layout := func() {
		if _, err := button.Layout(context, constraints); err != nil {
			t.Fatal(err)
		}
	}
	paint := func() { button.Paint(ui.NewPaintContext(ui.Point{})) }
	layout()
	plainPaintAllocs := testing.AllocsPerRun(100, paint)
	files.load(t, []ui.Element{button})
	if got := testing.AllocsPerRun(100, layout); got != 0 {
		t.Fatalf("plain file-themed Button layout: %v allocations per run, want zero", got)
	}
	if got := testing.AllocsPerRun(100, paint); got != plainPaintAllocs {
		t.Fatalf("plain file-themed Button paint: %v allocations per run, want %v", got, plainPaintAllocs)
	}
}

func TestFileThemeSparseFallback(t *testing.T) {
	// 257 rules of 64 selectors exceed the sparse planner's 16,384-selector
	// budget but stay within the dense compiler's per-rule and source limits.
	overflow := strings.Repeat(strings.Repeat("x,", 63)+"x{}\n", 257)
	labels := make([]ui.Element, 64)
	for i := range labels {
		labels[i] = widget.NewLabel(ui.ID(fmt.Sprintf("label-%d", i)), "Label", widget.DefaultStyle())
	}
	files := newFileThemeScaleFiles(t)
	files.write(t, `label { font-size: 24px; }`, "", "")
	theme := files.load(t, labels)

	files.write(t, overflow+`label { font-size: 28px; }`, "", "")
	// The sparse theme fits, but expanding all 64 hosts for a dense retry does not.
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "sparse selector count limit") ||
		!strings.Contains(err.Error(), "dense fallback: presentation: registry subject limit") {
		t.Fatalf("Reload() = %v; want sparse selector and dense subject limit errors", err)
	}
	late := labels[len(labels)-1]
	if got, err := theme.HostStyle(late); err != nil || got.FontSize != 24 {
		t.Fatalf("HostStyle(%s) after rejected reload = %+v, %v; want font size 24", late.ID(), got, err)
	}

	// The same files can load through the dense fallback for a single host.
	label := widget.NewLabel("fallback", "Label", widget.DefaultStyle())
	fallback := files.load(t, []ui.Element{label})
	if got, err := fallback.HostStyle(label); err != nil || got.FontSize != 28 {
		t.Fatalf("HostStyle(%s) = %+v, %v; want font size 28 from dense fallback", label.ID(), got, err)
	}
}

func BenchmarkFileThemeScale50(b *testing.B) { benchmarkFileThemeScaleButtons(b, 50) }

func BenchmarkFileThemeScale1000(b *testing.B) { benchmarkFileThemeScaleButtons(b, 1000) }

// Each operation loads or reloads one theme, or visits all its buttons once.
// File creation, widget construction, palette switching, and warm-up are untimed.
func benchmarkFileThemeScaleButtons(b *testing.B, count int) {
	files := newFileThemeScaleFiles(b)
	b.Run("LoadFileTheme", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			b.StopTimer()
			buttons := newFileThemeScaleButtons(count)
			b.StartTimer()
			if _, err := widget.LoadFileTheme(files.base, files.light, files.dark, buttons...); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ReloadUnchanged", func(b *testing.B) {
		theme := files.load(b, newFileThemeScaleButtons(count))
		b.ReportAllocs()
		for b.Loop() {
			if err := theme.Reload(); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, palette := range []struct {
		name string
		dark bool
	}{{"Light", false}, {"Dark", true}} {
		b.Run("HostStyle/"+palette.name, func(b *testing.B) {
			buttons := newFileThemeScaleButtons(count)
			theme := files.load(b, buttons)
			if err := theme.SetDark(palette.dark); err != nil {
				b.Fatal(err)
			}
			readStyles := func() {
				for _, button := range buttons {
					if _, err := theme.HostStyle(button); err != nil {
						b.Fatal(err)
					}
				}
			}
			readStyles()
			b.ReportAllocs()
			for b.Loop() {
				readStyles()
			}
		})
		b.Run("Layout/"+palette.name, func(b *testing.B) {
			buttons := newFileThemeScaleButtons(count)
			theme := files.load(b, buttons)
			if err := theme.SetDark(palette.dark); err != nil {
				b.Fatal(err)
			}
			context, constraints := newFileThemeScaleLayout()
			layout := func() {
				for _, button := range buttons {
					if _, err := button.Layout(context, constraints); err != nil {
						b.Fatal(err)
					}
				}
			}
			layout()
			b.ReportAllocs()
			for b.Loop() {
				layout()
			}
		})
	}
}
