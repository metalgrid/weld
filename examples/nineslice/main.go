// Command nineslice is an interactive material study of image-backed buttons.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"testing/fstest"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

const minWidth, minHeight = 490, 570

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	themeDir := flag.String("theme-dir", "", "trusted directory containing studio.css and fixed.css (F5 to reload)")
	flag.Parse()

	if err := runStudio(weld.Backend(*backend), *themeDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runStudio(backend weld.Backend, themeDir string) error {
	fonts, err := loadFonts()
	if err != nil {
		return err
	}
	return weld.Run(weld.Options{
		Title: "Enamel / A Nine-Slice Study", AccessibilityName: "Nine-slice material study",
		Width: 832, Height: 580, MinWidth: minWidth, MinHeight: minHeight,
		Backend: backend, Fonts: fonts,
	}, func(window *weld.Window) (ui.Element, error) {
		view, err := newStudio(fonts, themeDir)
		if err != nil {
			return nil, err
		}
		if themeDir != "" {
			if err := window.BindShortcut("F5", func() {
				if err := view.reload(); err != nil {
					fmt.Fprintln(os.Stderr, "nineslice:", err)
				}
			}); err != nil {
				return nil, fmt.Errorf("nineslice: bind theme reload: %w", err)
			}
		}
		return view, nil
	})
}

func loadFonts() (map[string]ui.Font, error) {
	// Adapt existing Go font byte slices to the public font loader without extra assets.
	assets := fstest.MapFS{
		"caption": {Data: goregular.TTF},
		"icon":    {Data: gomono.TTF},
		"bold":    {Data: gobold.TTF},
		"italic":  {Data: goitalic.TTF},
	}
	fonts := make(map[string]ui.Font, len(assets))
	for name := range assets {
		font, err := ui.LoadFontFS(assets, name)
		if err != nil {
			return nil, fmt.Errorf("nineslice: load %s face: %w", name, err)
		}
		fonts[name] = font
	}
	return fonts, nil
}
