// Command transitions demonstrates interruptible CSS paint on retained buttons.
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

const (
	windowWidth  = 758
	windowHeight = 408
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
		Title: "Signal Studio", Width: windowWidth, Height: windowHeight,
		MinWidth: 320, MinHeight: 220,
		Backend: weld.Backend(*backend), ReducedMotion: *reduced,
		Background:        ui.Color{R: 18, G: 23, B: 34, A: 255},
		AccessibilityName: "Signal Studio",
	}, func(w *weld.Window) (ui.Element, error) {
		return d.build(w.SetReducedMotion)
	})
	if err != nil {
		log.Fatal(err)
	}
}

type studio struct {
	theme            *widget.FileTheme
	palette, motion  *widget.Button
	status           *widget.Label
	setReducedMotion func(bool) error
	dark, reduced    bool
}

func (d *studio) build(setReducedMotion func(bool) error) (ui.Element, error) {
	d.setReducedMotion = setReducedMotion
	style := widget.DefaultStyle()
	label := func(id ui.ID, text string) *widget.Label {
		l := widget.NewLabel(id, text, style)
		l.SetAccessibleName(text)
		return l
	}
	kicker := label("kicker", "WELD CSS  /  MOTION STUDIES")
	title := label("title", "Signal Studio")
	help := label("help", "Hover, hold, release. Tab to focus.")
	reverse := label("reverse", "Sweep in and out to reverse mid-flight.")

	spectrum := widget.NewButton("spectrum", "01   Spectrum", style, func() {
		d.show("Spectrum activated.")
	})
	spectrum.SetStyleClasses("specimen")
	afterglow := widget.NewButton("afterglow", "02   Afterglow", style, func() {
		d.show("Afterglow activated.")
	})
	afterglow.SetStyleClasses("specimen")

	d.palette = widget.NewButton("palette", "Palette: Tide", style, d.togglePalette)
	d.motion = widget.NewButton("motion", d.motionCaption(), style, d.toggleMotion)
	d.status = label("status", "Ready to probe.")

	controls := ui.NewRow("controls", d.palette, d.motion)
	content := ui.NewColumn("studies", kicker, title, help, reverse, spectrum, afterglow, controls, d.status)
	inset := ui.NewSpaced(content, ui.Edges{Top: 22, Right: 20, Bottom: 14, Left: 20}, ui.Edges{})
	view := widget.NewScrollView("studio", inset, style)

	theme, err := widget.LoadThemeFS(styles, "theme/base.css", "theme/light.css", "theme/dark.css",
		view, kicker, title, help, reverse, spectrum, afterglow, d.palette, d.motion, d.status)
	if err != nil {
		return nil, fmt.Errorf("transitions: load theme: %w", err)
	}
	d.theme = theme
	return view, nil
}

func (d *studio) togglePalette() {
	next := !d.dark
	if err := d.theme.SetDark(next); err != nil {
		d.show("Could not switch palette.")
		log.Printf("transitions: switch palette: %v", err)
		return
	}
	d.dark = next
	if next {
		d.palette.SetText("Palette: Ember")
	} else {
		d.palette.SetText("Palette: Tide")
	}
	d.show("Palette changed.")
}

func (d *studio) toggleMotion() {
	next := !d.reduced
	if err := d.setReducedMotion(next); err != nil {
		d.show("Could not change motion.")
		log.Printf("transitions: set reduced motion: %v", err)
		return
	}
	d.reduced = next
	d.motion.SetText(d.motionCaption())
	if next {
		d.show("Transitions now snap.")
	} else {
		d.show("Transitions now ease.")
	}
}

func (d *studio) motionCaption() string {
	if d.reduced {
		return "Motion: Reduced"
	}
	return "Motion: Full"
}

func (d *studio) show(text string) {
	d.status.SetText(text)
	d.status.SetAccessibleName(text)
}
