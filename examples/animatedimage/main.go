// Command animatedimage shows independent playback of a shared animation.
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

//go:embed assets/*.gif theme/*.css
var assets embed.FS

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	reduced := flag.Bool("reduced-motion", false, "start with reduced motion")
	flag.Parse()
	animation, err := ui.LoadAnimationFS(assets, "assets/orbit.gif")
	if err != nil {
		log.Fatal(err)
	}
	d := &demo{animation: animation, reduced: *reduced}
	if err := weld.Run(weld.Options{Title: "Motion study", Width: 620, Height: 570,
		MinWidth: 450, MinHeight: 350, Backend: weld.Backend(*backend), ReducedMotion: *reduced,
		Background: ui.Color{R: 18, G: 30, B: 48, A: 255}, AccessibilityName: "Motion study",
	}, func(w *weld.Window) (ui.Element, error) { return d.build(w.SetReducedMotion) }); err != nil {
		log.Fatal(err)
	}
}

type demo struct {
	animation              ui.Animation
	left                   *widget.AnimatedImage
	motion, speed, loop    *widget.Button
	status                 *widget.Label
	reduced, fast, looping bool
	setReduced             func(bool) error
}

func (d *demo) build(setReduced func(bool) error) (ui.Element, error) {
	d.setReduced = setReduced
	style := widget.DefaultStyle()
	label := func(id ui.ID, text string) *widget.Label {
		l := widget.NewLabel(id, text, style)
		l.SetAccessibleName(text)
		return l
	}
	title := label("title", "Motion study")
	help := label("help", "One asset, two independent players. Tab then Enter to control the left.")
	leftLabel := label("left-label", "LEFT  /  YOUR CONTROLS")
	rightLabel := label("right-label", "RIGHT  /  FILE TIMING")
	d.left = widget.NewAnimatedImage("left-image", d.animation)
	right := widget.NewAnimatedImage("right-image", d.animation)
	play := widget.NewButton("play", "Play", style, d.left.Play)
	pause := widget.NewButton("pause", "Pause", style, d.left.Pause)
	stop := widget.NewButton("stop", "Stop", style, d.left.Stop)
	d.speed = widget.NewButton("speed", "Speed: 1x", style, d.toggleSpeed)
	d.loop = widget.NewButton("loop", "Loop: file", style, d.toggleLoop)
	d.motion = widget.NewButton("motion", "Motion: full", style, d.toggleMotion)
	if d.reduced {
		d.motion.SetText("Motion: reduced")
	}
	d.status = label("status", "The right player follows the GIF independently.")
	players := ui.NewRow("players", ui.NewColumn("left", leftLabel, d.left), ui.NewColumn("right", rightLabel, right))
	controls := ui.NewRow("transport", play, pause, stop)
	options := ui.NewRow("options", d.speed, d.loop, d.motion)
	content := ui.NewColumn("content", title, help, players, controls, options, d.status)
	view := widget.NewScrollView("view", ui.NewSpaced(content, ui.Edges{Top: 24, Left: 24, Right: 24, Bottom: 24}, ui.Edges{}), style)
	_, err := widget.LoadThemeFS(assets, "theme/base.css", "theme/palette.css", "theme/palette.css",
		view, title, help, leftLabel, rightLabel, play, pause, stop, d.speed, d.loop, d.motion, d.status)
	if err != nil {
		return nil, fmt.Errorf("animatedimage: load theme: %w", err)
	}
	return view, nil
}

func (d *demo) toggleSpeed() {
	rate := 2.0
	if d.fast {
		rate = 1
	}
	if err := d.left.SetSpeed(rate); err != nil {
		d.show("Could not change speed.")
		log.Printf("animatedimage: speed: %v", err)
		return
	}
	d.fast = !d.fast
	d.speed.SetText(fmt.Sprintf("Speed: %gx", rate))
}

func (d *demo) toggleLoop() {
	// The source loops forever; after the first click the override alternates
	// between the current pass and infinite playback.
	d.looping = !d.looping
	d.left.SetLoop(!d.looping)
	if d.looping {
		d.loop.SetText("Loop: once")
	} else {
		d.loop.SetText("Loop: forever")
	}
}

func (d *demo) toggleMotion() {
	next := !d.reduced
	if err := d.setReduced(next); err != nil {
		d.show("Could not change motion preference.")
		log.Printf("animatedimage: motion: %v", err)
		return
	}
	d.reduced = next
	if next {
		d.motion.SetText("Motion: reduced")
		d.show("Both players show the first frame while motion is reduced.")
	} else {
		d.motion.SetText("Motion: full")
		d.show("Motion restored; playback resumes if playing.")
	}
}

func (d *demo) show(text string) { d.status.SetText(text); d.status.SetAccessibleName(text) }
