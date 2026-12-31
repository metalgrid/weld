// Command tray demonstrates a Weld application that can outlive its windows.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log"
	"path/filepath"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const title = "Weld Tray"

func init() { runtime.LockOSThread() }

func main() {
	icon, err := trayIcon()
	if err != nil {
		log.Fatalf("tray: create icon: %v", err)
	}
	d := demo{themeDir: "examples/tray/theme"}
	if err := weld.RunAppWithOptions(weld.AppOptions{ID: "com.metalgrid.weld.tray"}, func(app *weld.Application) error {
		d.app = app
		d.tray = &trayMenu{set: app.SetTray, activate: d.activate, icon: icon}
		if err := d.tray.replace(false); err != nil {
			log.Print(err)
			d.tray = nil
		}
		return d.openWindow()
	}); err != nil {
		log.Fatal(err)
	}
}

type demo struct {
	app      *weld.Application
	tray     *trayMenu
	themeDir string
}

func (d *demo) activate() {
	// Weld has no public window-raise API. Open a new window instead of
	// retaining a handle that might already be closed.
	if err := d.openWindow(); err != nil {
		log.Print(err)
	}
}

func (d *demo) openWindow() error {
	_, err := d.app.NewWindow(weld.Options{
		Title: title, Width: 460, Height: 260,
		Background: ui.Color{R: 18, G: 28, B: 38, A: 255},
	}, d.buildWindow)
	if err != nil {
		return fmt.Errorf("tray: open window: %w", err)
	}
	return nil
}

func (d *demo) buildWindow(_ *weld.Window) (ui.Element, error) {
	style := widget.DefaultStyle()
	heading := widget.NewLabel("title", title, style)
	hint := widget.NewLabel("hint", "Close this window, then choose Open in the tray.", style)
	controls := []ui.Element{heading, hint}
	if d.tray == nil {
		hint.SetText("Tray setup failed. Closing this window quits.")
	} else {
		controls = append(controls, widget.NewButton("switch-menu", "Switch tray menu", style, d.tray.toggle))
	}
	controls = append(controls, widget.NewButton("quit", "Quit application", style, func() {
		if err := d.app.Quit(); err != nil {
			log.Printf("tray: quit: %v", err)
		}
	}))
	if _, err := widget.LoadFileTheme(
		filepath.Join(d.themeDir, "base.css"),
		filepath.Join(d.themeDir, "light.css"),
		filepath.Join(d.themeDir, "dark.css"),
		controls...,
	); err != nil {
		return nil, fmt.Errorf("tray: load theme: %w", err)
	}
	return ui.NewSpaced(ui.NewColumn("root", controls...), ui.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24}, ui.Edges{}), nil
}

type trayMenu struct {
	set      func(*weld.TrayOptions) error
	activate func()
	icon     ui.Image
	compact  bool
}

func (m *trayMenu) toggle() {
	if err := m.replace(!m.compact); err != nil {
		log.Print(err)
	}
}

func (m *trayMenu) replace(compact bool) error {
	// Weld adds Open (using Activate) and Quit. Supply only custom entries.
	menu := []weld.TrayItem{{Label: "Restore full menu", Execute: m.toggle}}
	if !compact {
		menu = []weld.TrayItem{
			{Label: "Open another window", Execute: m.activate},
			{Separator: true},
			{Label: "Use compact menu", Execute: m.toggle},
		}
	}
	if err := m.set(new(weld.TrayOptions{
		Title: title, Icon: m.icon, Activate: m.activate, Menu: menu, KeepAlive: true,
	})); err != nil {
		return fmt.Errorf("tray: set menu: %w", err)
	}
	m.compact = compact
	return nil
}

// trayIcon draws an inbox with a note on a transparent 24px tile.
func trayIcon() (ui.Image, error) {
	pixels := image.NewRGBA(image.Rect(0, 0, 24, 24))
	aqua := image.NewUniform(color.RGBA{R: 82, G: 233, B: 207, A: 255})
	ink := image.NewUniform(color.RGBA{R: 17, G: 47, B: 57, A: 255})
	white := image.NewUniform(color.RGBA{R: 239, G: 255, B: 250, A: 255})
	draw.Draw(pixels, image.Rect(2, 11, 22, 21), aqua, image.Point{}, draw.Src)
	draw.Draw(pixels, image.Rect(4, 13, 20, 18), ink, image.Point{}, draw.Src)
	draw.Draw(pixels, image.Rect(7, 3, 17, 15), white, image.Point{}, draw.Src)
	draw.Draw(pixels, image.Rect(9, 6, 15, 8), ink, image.Point{}, draw.Src)
	draw.Draw(pixels, image.Rect(9, 10, 13, 12), ink, image.Point{}, draw.Src)
	return ui.NewImage(pixels)
}
