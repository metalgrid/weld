// Command onewindow demonstrates a retained widget tree and local file themes.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	themeDir := flag.String("theme-dir", "examples/onewindow/theme", "directory with base.css, light.css, and dark.css")
	flag.Parse()

	err := weld.Run(weld.Options{
		Title: "Weld — File themes", Width: 620, Height: 340,
		Backend: weld.Backend(*backend), Background: ui.Color{R: 36, G: 43, B: 54, A: 255},
	}, func(w *weld.Window) (ui.Element, error) {
		style := widget.DefaultStyle()
		status := widget.NewLabel("status", fmt.Sprintf("Using %s. Try a button.", w.Backend()), style)
		count := 0
		tally := widget.NewButton("tally", "Count a click", style, func() {
			count++
			status.SetText(fmt.Sprintf("Button activated %d time(s).", count))
		})

		var theme *widget.FileTheme
		dark := false
		toggle := widget.NewButton("toggle", "Switch palette", style, func() {
			if err := theme.SetDark(!dark); err != nil {
				status.SetText(err.Error())
				return
			}
			dark = !dark
			if dark {
				status.SetText("Dark palette active.")
			} else {
				status.SetText("Light palette active.")
			}
		})
		reload := widget.NewButton("reload", "Reload CSS", style, func() {
			// Run the file reload after this input callback. Background
			// producers can use the same Post method to request UI work.
			err := w.Post(func() error {
				if err := theme.Reload(); err != nil {
					status.SetText("Reload failed; previous palettes kept.")
					fmt.Fprintln(os.Stderr, err)
				} else {
					status.SetText("CSS reloaded from disk.")
				}
				return nil // Keep the window open if an edit is invalid.
			})
			if err != nil {
				status.SetText(err.Error())
			}
		})
		closeButton := widget.NewButton("close", "Close", style, func() {
			if err := w.Close(); err != nil {
				status.SetText(err.Error())
			}
		})

		var err error
		theme, err = widget.LoadFileTheme(
			filepath.Join(*themeDir, "base.css"), filepath.Join(*themeDir, "light.css"), filepath.Join(*themeDir, "dark.css"),
			status, tally, toggle, reload, closeButton,
		)
		if err != nil {
			return nil, err
		}
		return ui.NewColumn("root", status, tally, toggle, reload, closeButton), nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
