package main

import (
	"fmt"
	"math"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

type drawing struct{ *ui.PaintContext }

func point(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

// surface translates resolved paint properties into public drawing operations.
// A gradient replaces the flat fill so its alpha is not composited twice.
func (d drawing) surface(box ui.Rect, style widget.ResolvedStyle) error {
	radius, _ := style.Radius()
	if shadow, _ := style.Shadow(); shadow != nil {
		if color, ok := style.ShadowColor(); ok {
			geometry := *shadow
			geometry.Radius = radius
			d.Add(ui.PaintCommand{Type: ui.PaintShadow, Rect: box, Color: color, Shadow: geometry})
		}
	}
	if gradient, _ := style.Gradient(); gradient != nil {
		d.Add(ui.PaintCommand{Type: ui.PaintGradient, Rect: box, Gradient: *gradient, RoundedRect: ui.RoundedRect{Radius: radius}})
	} else if fill, ok := style.Fill(); ok {
		d.Add(ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: box, Color: fill, RoundedRect: ui.RoundedRect{Radius: radius}})
	}
	width, _ := style.BorderWidth()
	color, _ := style.BorderColor()
	return d.rim(box, radius, width, color)
}

// rim strokes inside the box. A second filled plate behind the glass would
// change its tint everywhere, rather than only painting its border.
func (d drawing) rim(box ui.Rect, radius, width float32, color ui.Color) error {
	if width <= 0 || color.A == 0 || box.Width <= width || box.Height <= width {
		return nil
	}
	half := width / 2
	x, y := box.X+half, box.Y+half
	right, bottom := box.X+box.Width-half, box.Y+box.Height-half
	r := min(max(0, radius-half), (right-x)/2, (bottom-y)/2)
	var path ui.Path
	path.MoveTo(point(x+r, y))
	path.LineTo(point(right-r, y))
	if r > 0 {
		path.Arc(point(right-r, y+r), r, -math.Pi/2, math.Pi/2)
	}
	path.LineTo(point(right, bottom-r))
	if r > 0 {
		path.Arc(point(right-r, bottom-r), r, 0, math.Pi/2)
	}
	path.LineTo(point(x+r, bottom))
	if r > 0 {
		path.Arc(point(x+r, bottom-r), r, math.Pi/2, math.Pi/2)
	}
	path.LineTo(point(x, y+r))
	if r > 0 {
		path.Arc(point(x+r, y+r), r, math.Pi, math.Pi/2)
	}
	path.Close()
	return d.DrawPath(&path, ui.Stroke{Color: color, Width: width, Join: ui.JoinRound})
}

func (d drawing) polygon(fill ui.Color, points ...ui.Point) error {
	var p ui.Path
	p.MoveTo(points[0])
	for _, next := range points[1:] {
		p.LineTo(next)
	}
	p.Close()
	return d.FillPath(&p, ui.Fill{Color: fill, Rule: ui.FillNonZero})
}

func (d drawing) disc(at ui.Point, radius float32, color ui.Color) error {
	return d.FillCircle(at, radius, ui.Fill{Color: color, Rule: ui.FillNonZero})
}

func (d drawing) text(ctx *ui.LayoutContext, frame widget.StyleFrame, key, part, caption string, at ui.Point) error {
	style, ok := frame.Part(key, part, 0)
	if !ok {
		return fmt.Errorf("missing style %s::part(%s)", key, part)
	}
	face := "go-mono"
	if part == "masthead" {
		face = "go-regular"
	}
	return d.caption(ctx, style, caption, face, at, false)
}

func (d drawing) caption(ctx *ui.LayoutContext, style widget.ResolvedStyle, text, face string, at ui.Point, centered bool) error {
	fontSize, sized := style.FontSize()
	color, colored := style.Foreground()
	if !sized || !colored || fontSize <= 0 {
		return fmt.Errorf("%q requires CSS font size and foreground", text)
	}
	m, err := ctx.MeasureText(text, face, fontSize)
	if err != nil {
		return fmt.Errorf("measure %q: %w", text, err)
	}
	if centered {
		at.X -= m.Width / 2
	}
	d.Add(ui.PaintCommand{
		Type: ui.PaintText, Text: text, FontPath: face, FontSize: fontSize,
		Color: color, Rect: ui.Rect{X: at.X, Y: at.Y, Width: m.Width, Height: m.Height},
	})
	return nil
}

func (d drawing) wallpaper(frame widget.StyleFrame, box ui.Rect) error {
	sky, _ := frame.Lookup(wallpaperKey, 0)
	if err := d.surface(box, sky); err != nil {
		return err
	}
	part := func(name string) widget.ResolvedStyle {
		style, _ := frame.Part(wallpaperKey, name, 0)
		return style
	}
	fill := func(name string) ui.Color {
		color, _ := part(name).Fill()
		return color
	}
	// Geometry uses normalized design coordinates; CSS supplies every brush.
	at := func(x, y float32) ui.Point { return point(box.Width*x, box.Height*y) }
	orb := at(.405, .296)
	r := min(box.Width, box.Height) * .104
	if err := d.disc(orb, r*1.22, fill("halo")); err != nil {
		return err
	}
	if err := d.disc(orb, r, fill("orb")); err != nil {
		return err
	}
	for i := range 34 {
		x := float32((i*37+7)%113) / 113
		y := .026 + float32((i*43+11)%101)/270
		if err := d.disc(at(x, y), .7+float32(i%3)*.35, fill("specks")); err != nil {
			return err
		}
	}
	if err := d.polygon(fill("far-ridge"), at(0, .54), at(.064, .476), at(.151, .36), at(.184, .388),
		at(.266, .26), at(.345, .418), at(.361, .388), at(.415, .48), at(.507, .314), at(.648, .518),
		at(.705, .451), at(.789, .535), at(.864, .397), at(1, .53), at(1, .70), at(0, .70)); err != nil {
		return err
	}
	if err := d.polygon(fill("snow"), at(.185, .388), at(.266, .26), at(.333, .395), at(.295, .359),
		at(.281, .366), at(.267, .333), at(.247, .36), at(.224, .354)); err != nil {
		return err
	}
	if err := d.polygon(fill("snow"), at(.463, .393), at(.507, .314), at(.562, .393), at(.527, .373), at(.507, .38), at(.494, .36)); err != nil {
		return err
	}
	if err := d.polygon(fill("near-ridge"), at(0, .622), at(.08, .535), at(.10, .548), at(.165, .446),
		at(.237, .556), at(.29, .6), at(.351, .585), at(.418, .537), at(.515, .604), at(.642, .532),
		at(.732, .607), at(.83, .535), at(1, .624), at(1, .77), at(0, .77)); err != nil {
		return err
	}
	lake := part("lake")
	if err := d.surface(ui.Rect{Y: box.Height * .648, Width: box.Width, Height: box.Height * .352}, lake); err != nil {
		return err
	}
	for i := range 21 {
		x := .10 + float32((i*79)%109)/280
		y := .66 + float32(i)*.011
		length := .024 + float32((i*13)%31)/250
		stroke := ui.Stroke{Color: fill("ripples"), Width: .85 + float32(i%3)*.45, Cap: ui.CapRound}
		if err := d.DrawLine(at(x, y), at(x+length, y), stroke); err != nil {
			return err
		}
	}
	if err := d.polygon(fill("shore"), at(0, .754), at(.06, .779), at(.104, .832), at(.174, .865),
		at(.197, .891), at(.308, .919), at(.351, .956), at(.54, 1), at(0, 1)); err != nil {
		return err
	}
	for i := range 14 {
		x := .009 + float32(i)*.013
		y := .759 + float32(i)*.0097
		h := .037 + float32((i*23)%33)/440
		w := h * .17
		if err := d.polygon(fill("trees"), at(x-w, y), at(x-w*.53, y-h*.36), at(x-w*.72, y-h*.32),
			at(x, y-h), at(x+w*.72, y-h*.32), at(x+w*.53, y-h*.36), at(x+w, y)); err != nil {
			return err
		}
	}
	return d.surface(box, part("veil"))
}

func (d drawing) masthead(ctx *ui.LayoutContext, frame widget.StyleFrame, size ui.Size) error {
	x, y := size.Width*.067, size.Height*.18
	if err := d.text(ctx, frame, wallpaperKey, "index", "THE HIGH COUNTRY  /  FIELD STATION 04", point(x+2, y)); err != nil {
		return err
	}
	if err := d.text(ctx, frame, wallpaperKey, "masthead", "Stillwater", point(x, y+17)); err != nil {
		return err
	}
	if err := d.text(ctx, frame, wallpaperKey, "masthead", "Station", point(x, y+80)); err != nil {
		return err
	}
	return d.text(ctx, frame, wallpaperKey, "legend", "46° 51′ N    /    ELEV. 2,415 M", point(x+2, size.Height-64))
}
