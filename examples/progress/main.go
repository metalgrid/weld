// Command progress simulates an export. It does not read or write project files.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	themeDir := flag.String("theme-dir", "examples/progress/theme", "directory with base.css, light.css and dark.css")
	fail := flag.Bool("fail", false, "simulate a failure at 50 percent")
	flag.Parse()
	demo := &exportDemo{fail: *fail}
	err := weld.Run(weld.Options{
		Title: "Export frames", Width: 480, Height: 260,
		Backend: weld.Backend(*backend), Background: ui.Color{R: 23, G: 31, B: 53, A: 255},
	}, func(w *weld.Window) (ui.Element, error) {
		demo.post = w.Post
		if err := w.BindShortcut("Ctrl+R", demo.start); err != nil {
			return nil, err
		}
		if err := w.BindShortcut("Escape", demo.cancelExport); err != nil {
			return nil, err
		}
		return demo.build(*themeDir)
	})
	demo.stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type exportDemo struct {
	post    func(func() error) error
	workers sync.WaitGroup
	cancel  context.CancelFunc
	fail    bool
	state   *widget.ProgressState
	status  *widget.Label
	theme   *widget.FileTheme
	dark    bool
}

func (d *exportDemo) build(dir string) (ui.Element, error) {
	style := widget.DefaultStyle()
	title := widget.NewLabel("title", "Export frames", style)
	help := widget.NewLabel("help", "Simulated export   /   Ctrl+R to restart   /   Esc to cancel", style)
	d.status = widget.NewLabel("status", "Ready", style)
	d.state = widget.NewProgressState()
	bar := widget.NewProgressBarWithState("progress", d.state, style)
	start := widget.NewButton("start", "Start / restart", style, d.start)
	cancel := widget.NewButton("cancel", "Cancel", style, d.cancelExport)
	palette := widget.NewButton("palette", "Switch palette", style, d.switchTheme)
	theme, err := widget.LoadFileTheme(
		filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css"),
		title, help, bar, d.status, start, cancel, palette,
	)
	if err != nil {
		return nil, err
	}
	d.theme = theme
	root := ui.NewColumn("export", title, help, bar, d.status, ui.NewRow("actions", start, cancel, palette))
	return ui.NewSpaced(root, ui.Edges{Left: 28, Right: 28, Top: 24, Bottom: 24}, ui.Edges{}), nil
}

func (d *exportDemo) switchTheme() {
	if err := d.theme.SetDark(!d.dark); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	d.dark = !d.dark
}

func (d *exportDemo) start() {
	d.cancelExport()
	// Each run owns a context. A queued callback from an older run sees its
	// cancellation before it can change the new run's widgets.
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.state.SetValue(0)
	d.status.SetText("Exporting…")
	op := newOperation(d.post, func(u update) {
		d.state.SetValue(u.fraction)
		d.status.SetText(u.status)
		if u.terminal {
			cancel()
			d.cancel = nil
		}
	})
	fail := d.fail
	d.workers.Go(func() {
		err := simulate(ctx, op, fail)
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, weld.ErrWindowClosed) {
			fmt.Fprintln(os.Stderr, err)
		}
	})
}

func (d *exportDemo) cancelExport() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
		d.status.SetText("Canceled")
	}
}

// Wait only after Run returns. The UI thread never waits for a worker.
func (d *exportDemo) stop() {
	if d.cancel != nil {
		d.cancel()
	}
	d.workers.Wait()
}

func simulate(ctx context.Context, op *operation, fail bool) error {
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	const frames, batch = 1000, 10
	for first := 1; first <= frames; first += batch {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		// Simulate a burst of frame completions, not a redraw timer.
		for frame := first; frame < first+batch; frame++ {
			u := update{fraction: float32(frame) / frames, status: fmt.Sprintf("%d of %d frames", frame, frames)}
			switch {
			case fail && frame == frames/2:
				u.status, u.terminal = "Export failed", true
			case frame == frames:
				u.status, u.terminal = "Export complete", true
			}
			if err := op.report(ctx, u); err != nil || u.terminal {
				return err
			}
		}
	}
	return nil
}
