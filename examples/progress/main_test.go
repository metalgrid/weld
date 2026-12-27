package main

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld/ui"
)

func TestExport(t *testing.T) {
	for _, fail := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			posts := make(chan func() error, 8)
			post := func(fn func() error) error { posts <- fn; return nil }
			demo := &exportDemo{post: post, fail: fail}
			root, err := demo.build("theme")
			if err != nil {
				t.Fatal(err)
			}
			defer demo.stop()
			frame := func(status string, want float32) ui.Color {
				t.Helper()
				size := ui.Size{Width: 480, Height: 260}
				if _, err := root.Layout(nil, ui.Constraints{Min: size, Max: size}); err != nil {
					t.Fatal(err)
				}
				p := ui.NewPaintContext(ui.Point{})
				root.Paint(p)
				found := false
				var track, fill ui.Color
				for _, cmd := range p.Commands() {
					if cmd.Type == ui.PaintText && cmd.Text == status {
						found = true
					}
					if cmd.Type == ui.PaintRoundedRect && cmd.Rect.Height == 14 {
						if track.A == 0 && cmd.Rect.Width == 424 {
							track = cmd.Color
						} else if cmd.Rect.Width == 424*want {
							fill = cmd.Color
						} else {
							t.Fatalf("unexpected progress geometry: %+v", cmd.Rect)
						}
					}
				}
				if !found || demo.state.Value() != want {
					t.Fatalf("want %q at %g, got status match %t at %g", status, want, found, demo.state.Value())
				}
				if track.A == 0 || want > 0 && (fill.A == 0 || fill == track) {
					t.Fatalf("missing track or fill at %g: %+v", want, p.Commands())
				}
				return fill
			}
			drain := func() {
				t.Helper()
				synctest.Wait()
				if len(posts) != 1 {
					t.Fatalf("want one callback, got %d", len(posts))
				}
				if err := (<-posts)(); err != nil {
					t.Fatal(err)
				}
			}
			frame("Ready", 0)
			demo.start()
			time.Sleep(500 * time.Millisecond)
			demo.cancelExport()
			drain()
			frame("Canceled", 0)
			demo.start()
			time.Sleep(6 * time.Second)
			demo.workers.Wait()
			drain()
			status, fraction := "Export complete", float32(1)
			if fail {
				status, fraction = "Export failed", 0.5
			}
			light := frame(status, fraction)
			demo.switchTheme()
			if dark := frame(status, fraction); dark == light {
				t.Fatal("palette switch did not change fill")
			}
			demo.start()
			frame("Exporting…", 0)
			demo.stop()
			synctest.Wait()
		})
	}
}
