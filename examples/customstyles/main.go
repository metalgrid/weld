// Command customstyles draws a fictional alpine station's welcome screen.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	light := flag.Bool("light", false, "start with the light CSS palette")
	flag.Parse()

	if err := (demo{backend: weld.Backend(*backend), light: *light}).run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type demo struct {
	backend weld.Backend
	light   bool
}

func (d demo) run() error {
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	defer func() {
		cancel()
		workers.Wait()
	}()

	return weld.Run(weld.Options{
		Title: "Stillwater Station", AccessibilityName: "Stillwater Station styling demo",
		Width: 1120, Height: 680, MinWidth: 540, MinHeight: 540, Backend: d.backend,
	}, func(w *weld.Window) (ui.Element, error) {
		view, err := newLounge(!d.light, time.Now())
		if err != nil {
			return nil, err
		}
		workers.Go(func() { d.runClock(ctx, w, view) })
		return view, nil
	})
}

// runClock wakes the window only on minute boundaries. Post keeps all widget
// and theme mutations on the UI thread.
func (demo) runClock(ctx context.Context, w *weld.Window, view *lounge) {
	untilNextMinute := func() time.Duration {
		return time.Until(time.Now().Truncate(time.Minute).Add(time.Minute))
	}
	timer := time.NewTimer(untilNextMinute())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			err := w.Post(func() error {
				view.setClock(time.Now())
				return nil
			})
			switch {
			case errors.Is(err, weld.ErrWindowClosed):
				return
			case errors.Is(err, weld.ErrQueueFull):
				// The UI is busy. Retry on the next minute, not in a tight loop.
			case err != nil:
				fmt.Fprintf(os.Stderr, "customstyles: stop clock: %v\n", err)
				return
			}
			timer.Reset(untilNextMinute())
		}
	}
}
