package weld

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/internal/tray"
	"github.com/metalgrid/weld/internal/window"
	"github.com/metalgrid/weld/ui"
)

// TrayOptions configures one application tray item. Title, Icon and Activate
// are required. Activate must provide a way to open a window.
type TrayOptions struct {
	// Title is nonblank UTF-8 text of at most 256 bytes without NUL or newlines.
	Title string
	// Icon is required and must be 1 to 512 pixels on each axis.
	Icon ui.Image
	// Activate opens a window and runs on the application thread.
	Activate func()
	// Menu adds actions between the built-in Open and Quit commands.
	Menu []TrayItem
	// KeepAlive allows a confirmed tray host to keep the application running
	// after the last ordinary window closes. Primary closure still exits.
	KeepAlive bool
}

// TrayItem is a labeled command or a separator. Leave Label and Execute
// empty on separators. Callbacks run on the application thread.
type TrayItem struct {
	// Label names a command and must be unique, including against Open and Quit.
	Label string
	// Execute runs the command and is required for non-separators.
	Execute func()
	// Separator inserts a divider between commands, not at either end.
	Separator bool
}

// SetTray installs or replaces the application's Linux tray item. Pass nil
// to remove it. Call during setup or a UI callback. Set AppOptions.ID first.
// Weld snapshots options and registers asynchronously. A nil error does not
// guarantee that the desktop has a tray host or displays the item.
func (app *Application) SetTray(options *TrayOptions) error {
	if app.handle == nil {
		return errors.New("weld: application is not running")
	}
	if options == nil {
		return app.handle.SetTray(nil)
	}
	snapshot, err := options.snapshot(app.id)
	if err != nil {
		return err
	}
	return app.handle.SetTray(snapshot)
}

func (o *TrayOptions) snapshot(id string) (*window.TrayOptions, error) {
	if id == "" {
		return nil, errors.New("weld: a tray requires AppOptions.ID")
	}
	if o.Activate == nil {
		return nil, errors.New("weld: a tray requires Activate")
	}
	if !validDesktopText(o.Title) {
		return nil, errors.New("weld: invalid tray title")
	}
	if len(o.Menu) > 64 {
		return nil, errors.New("weld: tray menu exceeds 64 items")
	}
	root, rect := imageasset.Resolve(o.Icon)
	if root == nil || rect.Dx() > 512 || rect.Dy() > 512 {
		return nil, errors.New("weld: tray icon must be 1 to 512 pixels per axis")
	}
	config := tray.Config{ID: id, Title: o.Title, Width: int32(rect.Dx()), Height: int32(rect.Dy())}
	config.Items = append(config.Items, tray.Item{ID: tray.OpenID, Label: "Open"})
	actions := make([]func(), len(o.Menu)+2)
	labels := map[string]bool{"Open": true, "Quit": true}
	for i, item := range o.Menu {
		if item.Separator {
			if item.Label != "" || item.Execute != nil || i == 0 || i == len(o.Menu)-1 || o.Menu[i-1].Separator {
				return nil, fmt.Errorf("weld: invalid tray separator at index %d", i)
			}
		} else {
			if !validDesktopText(item.Label) || labels[item.Label] || item.Execute == nil {
				return nil, fmt.Errorf("weld: invalid tray command at index %d", i)
			}
			labels[item.Label] = true
			actions[i+1] = item.Execute
		}
		config.Items = append(config.Items, tray.Item{Label: item.Label, Separator: item.Separator})
	}
	config.Items = append(config.Items, tray.Item{ID: tray.QuitID, Label: "Quit"})
	// Tray hosts expect straight alpha and ARGB in network byte order.
	config.ARGB = make([]byte, 0, 4*rect.Dx()*rect.Dy())
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			i := 4 * (y*root.Width + x)
			alpha := int(root.RGBA[i+3])
			config.ARGB = append(config.ARGB, byte(alpha))
			for _, v := range root.RGBA[i : i+3] {
				if alpha > 0 && alpha < 255 {
					v = byte((255*int(v) + alpha/2) / alpha)
				}
				config.ARGB = append(config.ARGB, v)
			}
		}
	}
	return &window.TrayOptions{Config: config, KeepAlive: o.KeepAlive, Activate: o.Activate, Actions: actions}, nil
}

func validDesktopText(s string) bool {
	return len(s) <= 256 && utf8.ValidString(s) && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\x00\r\n")
}
