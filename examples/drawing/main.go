// Command drawing displays a fictional harbor's tide chart and reporting flow.
package main

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"runtime"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

var (
	background = ui.Color{R: 242, G: 240, B: 231, A: 255}
	paper      = ui.Color{R: 255, G: 253, B: 248, A: 255}
	ink        = ui.Color{R: 27, G: 46, B: 47, A: 255}
	muted      = ui.Color{R: 80, G: 101, B: 103, A: 255}
	line       = ui.Color{R: 217, G: 226, B: 220, A: 255}
	teal       = ui.Color{R: 12, G: 111, B: 98, A: 255}
	seaGlass   = ui.Color{R: 224, G: 241, B: 231, A: 255}
	amber      = ui.Color{R: 141, G: 77, B: 20, A: 255}
	sand       = ui.Color{R: 250, G: 237, B: 217, A: 255}
)

func init() { runtime.LockOSThread() }

func main() {
	backend := flag.String("backend", string(weld.BackendAuto), "rendering backend: auto, gpu, or renderer")
	flag.Parse()

	err := weld.Run(weld.Options{
		Title: "Harbor Signal", Width: 1120, Height: 550,
		Backend: weld.Backend(*backend), Background: background,
	}, func(*weld.Window) (ui.Element, error) {
		return &dashboard{}, nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type dashboard struct {
	commands []ui.PaintCommand
}

func (*dashboard) ID() ui.ID                                   { return "harbor-signal" }
func (*dashboard) HandleEvent(*ui.EventContext, ui.Event) bool { return false }

func (d *dashboard) Layout(text *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
	size := bounds.Max
	root := canvas{PaintContext: ui.NewPaintContext(ui.Point{}), text: text}
	if err := d.compose(root, size); err != nil {
		return ui.Size{}, fmt.Errorf("drawing: %w", err)
	}
	d.commands = root.Commands()
	return size, nil
}

// Paint replays window-coordinate commands because dashboard is the window root.
func (d *dashboard) Paint(ctx *ui.PaintContext) { ctx.Append(d.commands) }

func (*dashboard) compose(root canvas, size ui.Size) error {
	if size.Width <= 0 || size.Height <= 0 {
		return nil
	}
	root.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
	const gap = 16
	margin := float32(24)
	if size.Width < 500 {
		margin = 14
	}
	width := min(size.Width-2*margin, 1280)
	left := (size.Width - width) / 2
	wide := width >= 712
	if size.Width < 328 || size.Height < 350 || (!wide && size.Height < 450) {
		if size.Width >= 218 && size.Height >= 80 {
			return errors.Join(
				root.label("Harbor Signal", point(left, 15), 24, ink, title, leftAlign),
				root.label("Enlarge to see both views.", point(left, 49), 13, muted, title, leftAlign),
			)
		}
		return nil
	}

	roomy := size.Height >= 510
	header := float32(86)
	if roomy {
		header = 110
	}
	if err := errors.Join(
		root.label("COASTAL OBSERVATORY  /  01", point(left+29, 13), 11, teal, mono, leftAlign),
		root.DrawArc(point(left+9, 20), 8, -3*math.Pi/4, 3*math.Pi/2, ui.Stroke{Color: teal, Width: 1.6, Cap: ui.CapRound, Join: ui.JoinRound}),
		root.FillCircle(point(left+9, 20), 2.4, ui.Fill{Color: teal, Rule: ui.FillNonZero}),
		root.label("Harbor Signal", point(left, 33), 34, ink, title, leftAlign),
	); err != nil {
		return fmt.Errorf("masthead: %w", err)
	}
	if roomy {
		if err := root.label("From tide gauge to harbor bulletin", point(left, 77), 14, muted, title, leftAlign); err != nil {
			return err
		}
	}
	if width >= 510 {
		root.rounded(ui.Rect{X: left + width - 104, Y: 42, Width: 104, Height: 26}, 13, seaGlass)
		if err := root.label("DEMO DATA", point(left+width-52, 48), 11, teal, mono, centerAlign); err != nil {
			return err
		}
	}

	height := size.Height - header - margin
	chart := ui.Rect{X: left, Y: header, Width: width, Height: (height - gap) / 2}
	flow := ui.Rect{X: left, Y: chart.Y + chart.Height + gap, Width: width, Height: chart.Height}
	if wide {
		chart.Width, chart.Height = (width-gap)*0.57, height
		flow = ui.Rect{X: left + chart.Width + gap, Y: header, Width: width - chart.Width - gap, Height: height}
	}
	if err := root.panel(chart, canvas.chart); err != nil {
		return fmt.Errorf("tide chart: %w", err)
	}
	if err := root.panel(flow, canvas.flow); err != nil {
		return fmt.Errorf("reporting flow: %w", err)
	}
	return nil
}

type canvas struct {
	*ui.PaintContext
	text *ui.LayoutContext
}

func (c canvas) panel(rect ui.Rect, draw func(canvas, ui.Size) error) error {
	panel := canvas{PaintContext: c.Child(point(rect.X, rect.Y)), text: c.text}
	local := ui.Rect{Width: rect.Width, Height: rect.Height}
	panel.SetClip(local)
	panel.rounded(local, 16, paper)
	if err := draw(panel, ui.Size{Width: rect.Width, Height: rect.Height}); err != nil {
		return err
	}
	c.Append(panel.Commands())
	return nil
}

func (c canvas) rounded(rect ui.Rect, radius float32, color ui.Color) {
	c.Add(ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: rect, Color: color, RoundedRect: ui.RoundedRect{Radius: radius}})
}

const (
	title = "go-regular"
	mono  = "go-mono"
)

type alignment uint8

const (
	leftAlign alignment = iota
	centerAlign
	rightAlign
)

func (c canvas) label(text string, at ui.Point, size float32, color ui.Color, face string, align alignment) error {
	measured, err := c.text.MeasureText(text, face, size)
	if err != nil {
		return fmt.Errorf("measure %q: %w", text, err)
	}
	switch align {
	case centerAlign:
		at.X -= measured.Width / 2
	case rightAlign:
		at.X -= measured.Width
	}
	c.Add(ui.PaintCommand{
		Type: ui.PaintText, Text: text, FontPath: face, FontSize: size, Color: color,
		Rect: ui.Rect{X: at.X, Y: at.Y, Width: measured.Width, Height: measured.Height},
	})
	return nil
}

func point(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }
