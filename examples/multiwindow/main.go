// Command multiwindow demonstrates independent windows using Weld's public API.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	primary := flag.Bool("primary", true, "close the application when the primary window closes")
	themeDir := flag.String("theme-dir", "examples/multiwindow/theme", "directory with base.css, light.css, and dark.css")
	flag.Parse()

	err := weld.RunApp(func(app *weld.Application) error {
		d := &demo{app: app, backend: weld.Backend(*backend), themeDir: *themeDir, primary: *primary}
		main, err := d.open(true)
		if err != nil {
			return err
		}
		d.main = main
		time.AfterFunc(150*time.Millisecond, func() { d.postStatus(main) })
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type demo struct {
	app      *weld.Application
	backend  weld.Backend
	themeDir string
	primary  bool

	main      *counter
	secondary *counter
}

type counter struct {
	demo   *demo
	handle *weld.Window
	count  int
	label  *widget.Label
	status *widget.Label
	theme  *widget.FileTheme
}

func (d *demo) open(primary bool) (*counter, error) {
	c := &counter{demo: d}
	handle, err := d.app.NewWindow(d.options(primary), c.build)
	if err != nil {
		return nil, err
	}
	c.handle = handle
	return c, nil
}

func (d *demo) options(primary bool) weld.Options {
	title := "Weld — Secondary counter"
	if primary {
		title = "Weld — Main counter"
	}
	return weld.Options{
		Title: title, Width: 500, Height: 420,
		Backend: d.backend, Background: ui.Color{R: 24, G: 32, B: 45, A: 255},
		Primary: primary && d.primary, AccessibilityName: "Weld multiwindow example",
	}
}

func (c *counter) build(w *weld.Window) (ui.Element, error) {
	style := widget.DefaultStyle()
	title := widget.NewLabel("title", "Independent counters", style)
	c.label = widget.NewLabel("count", "Count: 0", style)
	c.status = widget.NewLabel("status", "Edit the CSS files while this app runs.", style)
	button := func(id ui.ID, caption string, action func()) *widget.Button {
		return widget.NewButton(id, caption, style, action)
	}
	increment := button("increment", "Increment", func() {
		c.count++
		c.label.SetText(fmt.Sprintf("Count: %d", c.count))
	})
	send := button("send", "Post +1 to other", func() {
		if err := c.demo.send(c); err != nil {
			c.status.SetText(err.Error())
		}
	})
	openSecondary := button("open-secondary", "Open / replace secondary", func() {
		if err := c.demo.openSecondary(); err != nil {
			c.status.SetText(err.Error())
		}
	})
	reload := button("reload", "Reload CSS", func() {
		if err := c.theme.Reload(); err != nil {
			c.status.SetText("Reload failed; previous CSS kept.")
			return
		}
		c.status.SetText("CSS reloaded.")
	})
	closeWindow := button("close", "Close window", func() {
		if err := w.Close(); err != nil {
			c.status.SetText(err.Error())
		}
	})
	quit := button("quit", "Quit application", func() {
		if err := c.demo.app.Quit(); err != nil {
			c.status.SetText(err.Error())
		}
	})

	themed := []ui.Element{title, c.label, c.status, increment, send, openSecondary, reload, closeWindow, quit}
	var err error
	c.theme, err = widget.LoadFileTheme(
		filepath.Join(c.demo.themeDir, "base.css"), filepath.Join(c.demo.themeDir, "light.css"), filepath.Join(c.demo.themeDir, "dark.css"), themed...,
	)
	if err != nil {
		return nil, err
	}
	root := ui.NewColumn("root",
		title,
		c.label,
		ui.NewRow("counter-actions", increment, closeWindow),
		ui.NewRow("window-actions", send, openSecondary),
		ui.NewRow("application-actions", reload, quit),
		c.status,
	)
	return ui.NewSpaced(root, ui.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24}, ui.Edges{}), nil
}

func (d *demo) postStatus(c *counter) {
	if err := c.handle.Post(func() error {
		c.status.SetText("Background post received.")
		return nil
	}); err != nil && !errors.Is(err, weld.ErrWindowClosed) {
		fmt.Fprintln(os.Stderr, err)
	}
}

func (d *demo) openSecondary() error {
	if d.secondary != nil {
		// Post rejects a closed handle; only then replace the stale reference.
		err := d.secondary.handle.Post(func() error { return nil })
		if err == nil {
			return nil
		}
		if !errors.Is(err, weld.ErrWindowClosed) {
			return fmt.Errorf("multiwindow: check secondary: %w", err)
		}
	}
	secondary, err := d.open(false)
	if err != nil {
		return fmt.Errorf("multiwindow: open secondary: %w", err)
	}
	d.secondary = secondary
	return nil
}

func (d *demo) send(source *counter) error {
	destination := d.secondary
	if source == d.secondary {
		destination = d.main
	}
	if destination == nil {
		return errors.New("multiwindow: no destination window")
	}
	if err := destination.handle.Post(func() error {
		destination.count++
		destination.label.SetText(fmt.Sprintf("Count: %d", destination.count))
		destination.status.SetText("Received a post from the other window.")
		return nil
	}); err != nil {
		return fmt.Errorf("multiwindow: post to destination: %w", err)
	}
	return nil
}
