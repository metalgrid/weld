package main

import (
	"errors"
	"fmt"
	"math"

	"github.com/metalgrid/weld/ui"
)

func (c canvas) chart(size ui.Size) error {
	// Hourly readings from 06:00 through 12:00, in meters.
	readings := [...]float32{1, 1.3, 1.9, 2.7, 3.2, 3, 2.7}
	if err := errors.Join(
		c.label("01  /  OBSERVATION", point(18, 14), 11, teal, mono, leftAlign),
		c.label("Tide height", point(18, 32), 23, ink, title, leftAlign),
		c.label(fmt.Sprintf("%.1f m", readings[len(readings)-1]), point(size.Width-20, 32), 21, teal, mono, rightAlign),
	); err != nil {
		return err
	}

	top := float32(72)
	step := 2
	if size.Height >= 238 {
		top, step = 109, 1
		if err := errors.Join(
			c.label("Harbor gauge · local time", point(18, 65), 13, muted, title, leftAlign),
			c.label("LATEST", point(size.Width-20, 64), 11, muted, mono, rightAlign),
		); err != nil {
			return err
		}
	}

	const left, scale = 48, 4
	right, bottom := size.Width-26, size.Height-37
	plotHeight := bottom - top
	x := func(i int) float32 { return left + (right-left)*float32(i)/float32(len(readings)-1) }
	y := func(meters float32) float32 { return bottom - plotHeight*meters/scale }
	for meters := 0; meters <= scale; meters += step {
		level := y(float32(meters))
		if err := errors.Join(
			c.DrawLine(point(left, level), point(right, level), ui.Stroke{Color: line, Width: 1, Cap: ui.CapButt, Join: ui.JoinMiter}),
			c.label(fmt.Sprintf("%d m", meters), point(left-9, level-7), 11, muted, mono, rightAlign),
		); err != nil {
			return err
		}
	}
	for i := 0; i < len(readings); i += 2 {
		if err := c.label(fmt.Sprintf("%02d:00", i+6), point(x(i), bottom+12), 11, muted, mono, centerAlign); err != nil {
			return err
		}
	}

	// Build the same trace into two paths: only the area closes at the baseline.
	// Horizontal control handles keep each segment between its two readings.
	var trace, area ui.Path
	first := point(x(0), y(readings[0]))
	trace.MoveTo(first)
	area.MoveTo(first)
	for i := 1; i < len(readings); i++ {
		bend := (x(i) - x(i-1)) * 0.4
		start := point(x(i-1)+bend, y(readings[i-1]))
		end := point(x(i)-bend, y(readings[i]))
		next := point(x(i), y(readings[i]))
		trace.CubicTo(start, end, next)
		area.CubicTo(start, end, next)
	}
	area.LineTo(point(right, bottom))
	area.LineTo(point(left, bottom))
	area.Close()
	if err := errors.Join(
		c.FillPath(&area, ui.Fill{Color: seaGlass, Rule: ui.FillNonZero}),
		c.DrawPath(&trace, ui.Stroke{Color: teal, Width: 3, Cap: ui.CapRound, Join: ui.JoinRound}),
	); err != nil {
		return err
	}
	for i, meters := range readings[:len(readings)-1] {
		if err := c.FillCircle(point(x(i), y(meters)), 2.5, ui.Fill{Color: teal, Rule: ui.FillNonZero}); err != nil {
			return err
		}
	}

	latest := point(right, y(readings[len(readings)-1]))
	var halo ui.Path
	// Concentric contours with the same winding leave a hole with even-odd fill.
	for _, radius := range [...]float32{10, 5} {
		halo.MoveTo(point(latest.X+radius, latest.Y))
		halo.Arc(latest, radius, 0, math.Pi)
		halo.Arc(latest, radius, math.Pi, math.Pi)
		halo.Close()
	}
	return errors.Join(
		c.FillPath(&halo, ui.Fill{Color: paper, Rule: ui.FillEvenOdd}),
		c.DrawCircle(latest, 5, ui.Stroke{Color: teal, Width: 1.7, Cap: ui.CapRound, Join: ui.JoinRound}),
		c.FillCircle(latest, 2.8, ui.Fill{Color: teal, Rule: ui.FillNonZero}),
	)
}
