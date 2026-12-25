package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func (d *demo) loadFileTheme(dir string, controls []ui.Element) error {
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
	theme, err := widget.LoadFileTheme(filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css"), controls...)
	if err != nil {
		return fmt.Errorf("demo: load file theme from %q: %w", dir, err)
	}
	d.fileTheme = theme
	return nil
}

// setTheme switches the file theme and the legacy labels together without replacing widgets.
func (d *demo) setTheme(dark bool) error {
	legacy := widget.PrismLight
	if dark {
		legacy = widget.PrismDark
	}
	state := widget.NewThemeState()
	if err := state.SetTheme(legacy); err != nil {
		return fmt.Errorf("demo: set legacy theme: %w", err)
	}
	if err := d.fileTheme.SetDark(dark); err != nil {
		return fmt.Errorf("demo: set file theme: %w", err)
	}
	d.themeState = state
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

func (d *demo) reportThemeError(err error) {
	d.themeErr = err
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
