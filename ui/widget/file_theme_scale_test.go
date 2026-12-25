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

// Keep the 50-button control after sparse integration. Once FileTheme can
// attach 1000 Buttons, run the same fixture at 1000 as a separate benchmark size.
const fileThemeScaleCount = 50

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

func (f fileThemeScaleFiles) load(tb testing.TB, buttons []ui.Element) *widget.FileTheme {
	tb.Helper()
	theme, err := widget.LoadFileTheme(f.base, f.light, f.dark, buttons...)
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

func TestFileThemeScale50(t *testing.T) {
	files := newFileThemeScaleFiles(t)
	buttons := newFileThemeScaleButtons(fileThemeScaleCount)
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
		button#scale-49:focus { padding-left: 99px; }
	`, `:root { --surface: #444; }`)
	if err := theme.Reload(); err == nil || !strings.Contains(err.Error(), "nonuniform effective padding") {
		t.Fatalf("Reload() = %v; want rejection of nonuniform padding", err)
	}
	check("dark after rejection", 0x33, editedFonts, 1, 7)
	setDark(false)
	check("light after rejection", 0xee, editedFonts, 1, 7)
}

// Each operation loads or reloads one theme, or visits all 50 Buttons once.
// File creation, widget construction, palette switching, and warm-up are untimed.
func BenchmarkFileThemeScale50(b *testing.B) {
	files := newFileThemeScaleFiles(b)
	b.Run("LoadFileTheme", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			b.StopTimer()
			buttons := newFileThemeScaleButtons(fileThemeScaleCount)
			b.StartTimer()
			if _, err := widget.LoadFileTheme(files.base, files.light, files.dark, buttons...); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ReloadUnchanged", func(b *testing.B) {
		theme := files.load(b, newFileThemeScaleButtons(fileThemeScaleCount))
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
			buttons := newFileThemeScaleButtons(fileThemeScaleCount)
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
			buttons := newFileThemeScaleButtons(fileThemeScaleCount)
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
