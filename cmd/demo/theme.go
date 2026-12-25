package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

var defaultWindowClear = ui.Color{R: 24, G: 28, B: 36, A: 255}

func (d *demo) loadFileTheme(dir string) error {
	if dir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("demo: locate default file theme: %w", err)
		}
		dir = filepath.Join("themes", "demo")
		// Package tests and `go run .` can both start in cmd/demo.
		if filepath.Base(cwd) == "demo" && filepath.Base(filepath.Dir(cwd)) == "cmd" {
			dir = filepath.Join("..", "..", dir)
		}
	}
	theme, err := widget.LoadFileTheme(filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css"), d.themedElements...)
	if err != nil {
		return fmt.Errorf("demo: load file theme from %q: %w", dir, err)
	}
	d.fileTheme = theme
	return nil
}

// setTheme switches between the compiled palettes without replacing widgets.
func (d *demo) setTheme(dark bool) error {
	if err := d.fileTheme.SetDark(dark); err != nil {
		return fmt.Errorf("demo: set file theme: %w", err)
	}
	d.darkTheme = dark
	d.dirty, d.hitLayoutDirty = true, true
	return nil
}

func (d *demo) reloadFileTheme() error {
	if err := d.fileTheme.Reload(); err != nil {
		return fmt.Errorf("demo: reload file theme: %w", err)
	}
	d.dirty, d.hitLayoutDirty = true, true
	return nil
}

func (d *demo) windowClear() (ui.Color, error) {
	if d.windowStyleHost == nil {
		return defaultWindowClear, nil
	}
	style, err := d.fileTheme.HostStyle(d.windowStyleHost)
	if err != nil {
		return ui.Color{}, fmt.Errorf("demo: resolve window background: %w", err)
	}
	color := style.BackgroundColor
	color.A = 255
	return color, nil
}

// previewLabel applies the picker values to a frame-local style, not the
// defaults captured by the file theme.
type previewLabel struct {
	*widget.Label
	demo     *demo
	fontPath string
	fontSize float32
}

func (l *previewLabel) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	style, err := l.demo.fileTheme.HostStyle(l.Label)
	if err != nil {
		return ui.Size{}, err
	}
	style.FontPath, style.FontSize = l.fontPath, l.fontSize
	return l.LayoutResolved(context, constraints, style)
}

func (d *demo) reportThemeError(err error) {
	d.themeErr = err
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
