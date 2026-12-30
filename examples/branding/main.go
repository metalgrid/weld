// Command branding demonstrates a window icon and custom cursor artwork.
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
)

//go:embed theme/*.css
var styles embed.FS

func init() { runtime.LockOSThread() }

func main() {
	appID := flag.String("app-id", defaultAppID, "application ID (empty to omit)")
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	light := flag.Bool("light", false, "use the light CSS palette")
	flag.Parse()

	demo := branding{appID: *appID, backend: weld.Backend(*backend), light: *light}
	if err := demo.run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type branding struct {
	appID   string
	backend weld.Backend
	light   bool
}

func (b branding) run() error {
	options, err := b.options()
	if err != nil {
		return err
	}
	return weld.Run(options, func(*weld.Window) (ui.Element, error) {
		return b.build(options.Icon)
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
	return weld.Options{
		Title: "Beacon — Window branding", AppID: b.appID, Icon: icon, Cursors: cursors,
		Width: windowWidth, Height: windowHeight, Backend: b.backend, Background: background,
	}, nil
}

func (b branding) build(icon ui.Image) (ui.Element, error) {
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

	theme, err := widget.LoadThemeFS(styles, "theme/base.css", "theme/light.css", "theme/dark.css",
		kicker, title, help, status, send, locked)
	if err != nil {
		return nil, fmt.Errorf("branding: load theme: %w", err)
	}
	if err := theme.SetDark(!b.light); err != nil {
		return nil, fmt.Errorf("branding: apply palette: %w", err)
	}

	heading := ui.NewRow("heading", mark, ui.NewColumn("wordmark", kicker, title))
	actions := ui.NewRow("actions", send, locked)
	content := ui.NewColumn("beacon", heading, help, actions, status)
	return ui.NewSpaced(content, ui.Edges{Top: 32, Right: 32, Bottom: 32, Left: 32}, ui.Edges{}), nil
}
