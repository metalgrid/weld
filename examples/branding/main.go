// Command branding demonstrates window branding, custom cursors, and window modes.
package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	defaultAppID = "io.github.metalgrid.weld.branding"
	windowWidth  = 480
	windowHeight = 340
	minWidth     = 280
	minHeight    = 280
)

//go:embed theme/*.css
var styles embed.FS

func init() { runtime.LockOSThread() }

func main() {
	appID := flag.String("app-id", defaultAppID, "application ID (empty to omit)")
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	light := flag.Bool("light", false, "use the light CSS palette")
	frameless := flag.Bool("frameless", false, "hide the native window frame")
	fixed := flag.Bool("fixed", false, "disable user resizing in windowed mode")
	fullscreen := flag.Bool("fullscreen", false, "start in fullscreen mode")
	flag.Parse()

	demo := branding{
		appID: *appID, backend: weld.Backend(*backend), light: *light,
		frameless: *frameless, fixed: *fixed, fullscreen: *fullscreen,
	}
	if err := demo.run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type branding struct {
	appID      string
	backend    weld.Backend
	light      bool
	frameless  bool
	fixed      bool
	fullscreen bool
}

type brandingWindow interface {
	BindShortcut(string, func(), ...weld.BindOption) error
	Fullscreen() bool
	SetFullscreen(bool) error
	Close() error
}

func (b branding) run() error {
	options, err := b.options()
	if err != nil {
		return err
	}
	return weld.Run(options, func(w *weld.Window) (ui.Element, error) {
		return b.build(w, options.Icon)
	})
}

func (b branding) options() (weld.Options, error) {
	icon, err := ui.NewImage(beaconIcon())
	if err != nil {
		return weld.Options{}, fmt.Errorf("branding: create icon: %w", err)
	}
	cursors := make(map[ui.Cursor]weld.CursorImage, 2)
	for _, art := range cursorArtwork() {
		cursor, err := art.cursorImage()
		if err != nil {
			return weld.Options{}, err
		}
		cursors[art.kind] = cursor
	}
	background := ui.Color{R: 18, G: 28, B: 38, A: 255}
	if b.light {
		background = ui.Color{R: 238, G: 246, B: 242, A: 255}
	}
	options := weld.Options{
		Title: "Beacon — Window branding", AppID: b.appID, Icon: icon, Cursors: cursors,
		Width: windowWidth, Height: windowHeight, Backend: b.backend, Background: background,
		Frameless: b.frameless, FixedSize: b.fixed, Fullscreen: b.fullscreen,
	}
	if !b.fixed {
		options.MinWidth, options.MinHeight = minWidth, minHeight
	}
	return options, nil
}

func (b branding) build(w brandingWindow, icon ui.Image) (ui.Element, error) {
	style := widget.DefaultStyle()
	kicker := widget.NewLabel("kicker", "WELD  /  BRANDING LAB", style)
	title := widget.NewLabel("title", "Beacon", style)
	help := widget.NewLabel("help", "Move between the background and the buttons.", style)
	status := widget.NewLabel("status", "No signals sent yet.", style)
	mark := widget.NewImage("beacon-mark", icon)
	mark.SetFilter(ui.FilterNearest)

	var sent int
	activate := func() {
		sent++
		status.SetText(fmt.Sprintf("Signals sent: %d", sent))
	}
	send := widget.NewButton("send", "Send a signal", style, activate)
	locked := widget.NewButton("locked", "Offline · disabled", style, activate)
	locked.SetStateMetadata(ui.StateMetadata{Disabled: true})

	themed := []ui.Element{kicker, title, help, status, send, locked}
	actions := []ui.Element{send, locked}
	if b.frameless {
		closeButton := widget.NewButton("close", "Close window", style, func() {
			if err := w.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "branding: close window: %v\n", err)
			}
		})
		themed = append(themed, closeButton)
		// Keep the replacement for native window controls ahead of the demo actions.
		actions = []ui.Element{closeButton, send, locked}
	}

	theme, err := widget.LoadThemeFS(styles, "theme/base.css", "theme/light.css", "theme/dark.css", themed...)
	if err != nil {
		return nil, fmt.Errorf("branding: load theme: %w", err)
	}
	if err := theme.SetDark(!b.light); err != nil {
		return nil, fmt.Errorf("branding: apply palette: %w", err)
	}

	setFullscreen := func(fullscreen bool) {
		if err := w.SetFullscreen(fullscreen); err != nil {
			fmt.Fprintf(os.Stderr, "branding: request fullscreen %t: %v\n", fullscreen, err)
		}
	}
	if err := w.BindShortcut("F11", func() { setFullscreen(!w.Fullscreen()) }); err != nil {
		return nil, fmt.Errorf("branding: bind F11: %w", err)
	}
	if err := w.BindShortcut("Escape", func() {
		if w.Fullscreen() {
			setFullscreen(false)
		}
	}); err != nil {
		return nil, fmt.Errorf("branding: bind Escape: %w", err)
	}

	heading := ui.NewRow("heading", mark, ui.NewColumn("wordmark", kicker, title))
	// Stack actions so narrow actual window sizes do not squeeze the last button.
	content := ui.NewColumn("beacon", heading, ui.NewColumn("actions", actions...), status, help)
	return ui.NewSpaced(content, ui.Edges{Top: 8, Right: 16, Bottom: 8, Left: 16}, ui.Edges{}), nil
}
