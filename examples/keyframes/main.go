// Command keyframes demonstrates on-demand CSS paint animation.
package main

import (
	"embed"
	"flag"
	"fmt"
	"log"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

//go:embed theme/*.css
var styles embed.FS

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	reduced := flag.Bool("reduced-motion", false, "start with reduced motion enabled")
	flag.Parse()

	d := &studio{reduced: *reduced}
	err := weld.Run(weld.Options{
		Title: "Motion Observatory", Width: 760, Height: 460,
		MinWidth: 320, MinHeight: 220,
		Backend: weld.Backend(*backend), ReducedMotion: *reduced,
		Background:        ui.Color{R: 13, G: 20, B: 32, A: 255},
		AccessibilityName: "Motion Observatory",
	}, func(w *weld.Window) (ui.Element, error) {
		return d.build(w.SetReducedMotion)
	})
	if err != nil {
		log.Fatal(err)
	}
}

type studio struct {
	motion           *widget.Button
	status           *widget.Label
	setReducedMotion func(bool) error
	reduced          bool
}

func (d *studio) build(setReducedMotion func(bool) error) (ui.Element, error) {
	d.setReducedMotion = setReducedMotion
	style := widget.DefaultStyle()
	label := func(id ui.ID, text string) *widget.Label {
		l := widget.NewLabel(id, text, style)
		l.SetAccessibleName(text)
		return l
	}
	kicker := label("kicker", "WELD  /  MOTION OBSERVATORY")
	title := label("title", "Light in motion")
	intro := label("intro", "Hover or focus a specimen to activate.")
	finite := widget.NewButton("finite", "01   SIGNAL  /  two passes", style, nil)
	loop := widget.NewButton("loop", "02   BEACON  /  continuous", style, nil)
	hint := label("hint", "Hold to cancel, or move away and change focus.")
	d.motion = widget.NewButton("motion", d.motionCaption(), style, d.toggleMotion)
	d.status = label("status", "Full motion enabled.")
	if d.reduced {
		d.status.SetText("Reduced motion enabled.")
		d.status.SetAccessibleName("Reduced motion enabled.")
	}
	content := ui.NewColumn("content", kicker, title, intro, finite, loop, hint, d.motion, d.status)
	inset := ui.NewSpaced(content, ui.Edges{Top: 24, Right: 20, Bottom: 18, Left: 20}, ui.Edges{})
	view := widget.NewScrollView("observatory", inset, style)
	_, err := widget.LoadThemeFS(styles, "theme/base.css", "theme/light.css", "theme/dark.css",
		view, kicker, title, intro, finite, loop, hint, d.motion, d.status)
	if err != nil {
		return nil, fmt.Errorf("keyframes: load theme: %w", err)
	}
	return view, nil
}

func (d *studio) toggleMotion() {
	next := !d.reduced
	if err := d.setReducedMotion(next); err != nil {
		d.status.SetText("Could not change motion.")
		d.status.SetAccessibleName("Could not change motion.")
		log.Printf("keyframes: set reduced motion: %v", err)
		return
	}
	d.reduced = next
	d.motion.SetText(d.motionCaption())
	message := "Full motion enabled. Move away and change focus to reactivate."
	if next {
		message = "Reduced motion enabled. Playback cancelled."
	}
	d.status.SetText(message)
	d.status.SetAccessibleName(message)
}

func (d *studio) motionCaption() string {
	if d.reduced {
		return "Motion: Reduced"
	}
	return "Motion: Full"
}
