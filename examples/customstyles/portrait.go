package main

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

// portrait is a real routed control with custom visuals, not a styling proxy.
// The station composes its drawing beside the wallpaper from the same frame.
type portrait struct {
	key, name string
	index     int
	lounge    *lounge

	bounds   ui.Rect
	metadata ui.StateMetadata
	selected bool
	pressed  bool
}

func (p *portrait) ID() ui.ID                           { return ui.ID(p.key) }
func (p *portrait) TabStop() bool                       { return !p.metadata.Disabled }
func (p *portrait) StateMetadata() ui.StateMetadata     { return p.metadata }
func (p *portrait) SetStateMetadata(m ui.StateMetadata) { p.metadata = m }

func (p *portrait) Accessibility() ui.Accessibility {
	name := "Select " + p.name
	if p.selected {
		name += ", currently selected"
	}
	return ui.Accessibility{Role: ui.RoleButton, Name: name, Focusable: p.TabStop(), Activatable: p.TabStop()}
}

func (p *portrait) Layout(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	p.bounds = ui.Rect{Width: c.Max.Width, Height: c.Max.Height}
	return c.Max, nil
}

func (p *portrait) Paint(ctx *ui.PaintContext) {
	ctx.ReportAccessibilityBounds(p.ID(), p.bounds)
}

func (p *portrait) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	if event.Target != p.ID() {
		return false
	}
	switch event.Type {
	case ui.EventPointerCancel:
		p.pressed = false
		return true
	case ui.EventPointerDown:
		p.pressed = p.bounds.Contains(event.Pointer) && ctx.Focus(p.ID()) == nil
		return p.pressed
	case ui.EventPointerUp:
		pressed := p.pressed
		p.pressed = false
		if !pressed || !p.bounds.Contains(event.Pointer) || !ctx.CanActivatePointerRelease(p.ID()) {
			return false
		}
	case ui.EventKeyDown:
		if event.Key != "Enter" && event.Key != "Space" {
			return false
		}
	default:
		return false
	}
	p.lounge.selectPortrait(p)
	return true
}

func (p *portrait) state() (state widget.StyleState) {
	if p.metadata.Hover {
		state |= widget.StyleHover
	}
	if p.metadata.Focus {
		state |= widget.StyleFocus
	}
	if p.metadata.Active {
		state |= widget.StyleActive
	}
	if p.selected {
		state |= widget.StyleSelected
	}
	return state
}

func (p *portrait) draw(ctx *ui.LayoutContext, d drawing, frame widget.StyleFrame) error {
	state := p.state()
	host, ok := frame.Lookup(p.key, state)
	if !ok {
		return fmt.Errorf("missing custom style %q for state %d", p.key, state)
	}
	part := func(name string) widget.ResolvedStyle {
		style, _ := frame.Part(p.key, name, state)
		return style
	}
	fill := func(name string) ui.Color {
		color, _ := part(name).Fill()
		return color
	}
	card := ui.Rect{X: 4, Y: 4, Width: p.bounds.Width - 8, Height: p.bounds.Height - 8}
	if err := d.surface(card, host); err != nil {
		return err
	}
	if err := d.surface(p.bounds, part("ring")); err != nil {
		return err
	}
	cx := p.bounds.Width / 2
	if err := d.surface(ui.Rect{X: cx - 28, Y: 14, Width: 56, Height: 56}, part("well")); err != nil {
		return err
	}
	// The three portraits share a coat silhouette; hair and field accessories
	// distinguish them independently of their colors.
	at := func(x, y float32) ui.Point { return point(cx+x, y) }
	var coat ui.Path
	coat.MoveTo(at(-24, 65))
	coat.QuadTo(at(-20, 54), at(-9, 52))
	coat.LineTo(at(9, 52))
	coat.QuadTo(at(20, 54), at(24, 65))
	coat.QuadTo(at(0, 71), at(-24, 65))
	coat.Close()
	if err := d.FillPath(&coat, ui.Fill{Color: fill("jacket"), Rule: ui.FillNonZero}); err != nil {
		return err
	}
	if err := d.disc(at(0, 39), 13, fill("skin")); err != nil {
		return err
	}
	hair, detail := fill("hair"), fill("detail")
	var err error
	switch p.index {
	case 0:
		// Side-swept hair and a split jacket collar.
		err = d.polygon(hair, at(-14, 43), at(-16, 33), at(-12, 26), at(-3, 23),
			at(8, 24), at(14, 31), at(12, 39), at(5, 33), at(-3, 35), at(-11, 34))
		if err == nil {
			err = d.polygon(detail, at(-9, 52), at(0, 57), at(9, 52), at(5, 62), at(0, 59), at(-5, 62))
		}
	case 1:
		// A ribbed watch cap and a broad contrasting band.
		err = d.polygon(hair, at(-15, 36), at(-13, 27), at(-7, 22), at(5, 21), at(12, 25), at(15, 36))
		if err == nil {
			err = d.polygon(detail, at(-16, 34), at(16, 33), at(16, 37), at(-16, 38))
		}
	case 2:
		// A high bun and a pointed scarf.
		err = d.disc(at(6, 24), 7, hair)
		if err == nil {
			err = d.polygon(hair, at(-14, 43), at(-16, 33), at(-10, 26), at(1, 25),
				at(13, 31), at(14, 42), at(7, 35), at(-4, 33), at(-12, 38))
		}
		if err == nil {
			err = d.polygon(detail, at(-11, 51), at(10, 51), at(6, 56), at(10, 63), at(2, 60), at(-7, 56))
		}
	}
	if err != nil {
		return err
	}

	tick := part("tick")
	if ink, ok := tick.Foreground(); ok && ink.A > 0 {
		x := card.X + card.Width - 24
		if err := d.surface(ui.Rect{X: x, Y: 10, Width: 18, Height: 18}, tick); err != nil {
			return err
		}
		if err := d.DrawPolyline([]ui.Point{point(x+5, 19), point(x+8, 22), point(x+13, 16)},
			ui.Stroke{Color: ink, Width: 1.6, Cap: ui.CapRound, Join: ui.JoinRound}); err != nil {
			return err
		}
	}
	return d.caption(ctx, host, p.name, "go-regular", point(cx, 79), true)
}
