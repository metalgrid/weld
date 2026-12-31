// Command notifications demonstrates window-owned desktop notifications without a tray.
package main

import (
	"embed"
	"fmt"
	"log"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const (
	windowWidth  = 480
	windowHeight = 350
)

//go:embed theme/*.css
var styles embed.FS

func init() { runtime.LockOSThread() }

func main() {
	d := &dispatchDesk{}
	if err := d.run(); err != nil {
		log.Fatal(err)
	}
}

func (d *dispatchDesk) run() error {
	defer d.invalidateOwner()
	return weld.Run(d.options(), func(w *weld.Window) (ui.Element, error) {
		// The production adapter uses this window, not the application or a tray.
		return d.build(func(n weld.Notification) (notificationHandle, error) {
			return w.Notify(n)
		})
	})
}

func (d *dispatchDesk) options() weld.Options {
	return weld.Options{
		Title: "Dispatch Desk — Window notifications", Width: windowWidth, Height: windowHeight,
		MinWidth: windowWidth, MinHeight: windowHeight,
		Background: ui.Color{R: 18, G: 24, B: 38, A: 255},
		OnCloseRequest: func(*weld.CloseRequest) weld.CloseDecision {
			// This is the only window and always accepts close. Weld handles
			// withdrawal at shutdown; closing does not submit another request.
			d.invalidateOwner()
			return weld.CloseAccept
		},
	}
}

func (d *dispatchDesk) build(notify func(weld.Notification) (notificationHandle, error)) (ui.Element, error) {
	style := widget.DefaultStyle()
	kicker := widget.NewLabel("kicker", "WELD  /  WINDOW-OWNED NOTIFICATIONS", style)
	heading := widget.NewLabel("heading", "Dispatch Desk", style)
	intro := widget.NewLabel("intro", "Send a sample parcel update without a tray.", style)
	preview := widget.NewLabel("preview", "01  Ready to ship     /     02  In transit", style)
	action := widget.NewButton("action-option", "Include an action: no", style, d.toggleAction)
	d.actionOption = action
	d.status = widget.NewLabel("status", "", style)
	d.actionResult = widget.NewLabel("action-result", noAction, style)
	d.sendButton = widget.NewButton("send", "Send", style, d.send)
	d.replaceButton = widget.NewButton("replace", "Replace", style, d.replace)
	d.dismissButton = widget.NewButton("dismiss", "Dismiss", style, d.dismiss)
	foot := widget.NewLabel("foot", "Close the window to end the notification’s lifetime.", style)

	theme, err := widget.LoadThemeFS(styles, "theme/base.css", "theme/light.css", "theme/dark.css",
		kicker, heading, intro, preview, action, d.status, d.actionResult,
		d.sendButton, d.replaceButton, d.dismissButton, foot)
	if err != nil {
		return nil, fmt.Errorf("notifications: load theme: %w", err)
	}
	if err := theme.SetDark(true); err != nil {
		return nil, fmt.Errorf("notifications: apply palette: %w", err)
	}

	d.notify = notify
	d.show(idle, "Ready — nothing sent.")
	buttons := ui.NewRow("operations", d.sendButton, d.replaceButton, d.dismissButton)
	content := ui.NewColumn("dispatch-desk", kicker, heading, intro, preview, action, buttons, d.status, d.actionResult, foot)
	return ui.NewSpaced(content, ui.Edges{Top: 22, Right: 24, Bottom: 20, Left: 24}, ui.Edges{}), nil
}
