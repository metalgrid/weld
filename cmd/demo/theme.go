package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func (d *demo) loadGalleryTheme(dir string, controls []ui.Element) error {
	if dir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("demo: locate default Gallery theme: %w", err)
		}
		dir = filepath.Join("themes", "demo")
		// Package tests and `go run .` can both start in cmd/demo.
		if filepath.Base(cwd) == "demo" && filepath.Base(filepath.Dir(cwd)) == "cmd" {
			dir = filepath.Join("..", "..", dir)
		}
	}
	theme, err := widget.LoadFileTheme(filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css"), controls...)
	if err != nil {
		return fmt.Errorf("demo: load Gallery theme from %q: %w", dir, err)
	}
	d.galleryTheme = theme
	return nil
}

// setTheme switches the Gallery and the legacy chrome together without replacing widgets.
func (d *demo) setTheme(dark bool) error {
	legacy := widget.PrismLight
	if dark {
		legacy = widget.PrismDark
	}
	state := widget.NewThemeState()
	if err := state.SetTheme(legacy); err != nil {
		return fmt.Errorf("demo: set chrome theme: %w", err)
	}
	if err := d.galleryTheme.SetDark(dark); err != nil {
		return fmt.Errorf("demo: set Gallery theme: %w", err)
	}
	d.themeState = state
	d.dirty, d.hitLayoutDirty = true, true
	return nil
}

func (d *demo) reloadGalleryTheme() error {
	if err := d.galleryTheme.Reload(); err != nil {
		return fmt.Errorf("demo: reload Gallery theme: %w", err)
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
