package main

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
)

// smoke exercises actual gallery dispatch, including captured pointer releases,
// keyboard focus, the native editor adapter, and state-preserving theme changes.
func (g *gallery) smoke() error {
	// Use a logical viewport for deterministic controls even when SDL was
	// started with a smaller test window. The caller also draws a real frame.
	if _, err := g.frame(ui.Size{Width: defaultWidth, Height: defaultHeight}, nil, nil); err != nil {
		return err
	}
	point := func(id ui.ID) ui.Point {
		h, _ := g.find(id)
		return ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}
	}
	click := func(id ui.ID) {
		p := point(id)
		g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
		g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p})
	}
	click("primary")
	if g.activations != 1 {
		return fmt.Errorf("prism: smoke: primary did not activate")
	}
	g.event(ui.Event{Type: ui.EventPointerDown, Pointer: point("primary")})
	g.event(ui.Event{Type: ui.EventPointerCancel})
	g.event(ui.Event{Type: ui.EventPointerUp, Pointer: point("primary")})
	if g.activations != 1 {
		return fmt.Errorf("prism: smoke: cancelled press activated")
	}
	g.event(ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
	g.event(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})
	if g.focus != "secondary" || g.slider.Value() != 25 {
		return fmt.Errorf("prism: smoke: keyboard did not activate secondary")
	}
	click("editor")
	g.event(ui.Event{Type: ui.EventTextEditing, Text: "候", EditStart: 1})
	g.event(ui.Event{Type: ui.EventTextInput, Text: " ✓"})
	click("check-b")
	click("radio-b")
	click("switch-b")
	click("level-up")
	click("file-2")
	before := g.theme.current().snapshot.ActiveTheme()
	g.event(ui.Event{Type: ui.EventKeyDown, Key: "F6"})
	if g.theme.current().snapshot.ActiveTheme() == before || g.editors["editor"].text.Text() != "Focused input ✓" ||
		!g.checks[1].Checked() || !g.switches[1].Checked() || g.radio.Selected() != "radio-b" ||
		g.slider.Value() != 30 || g.selected != 2 {
		return fmt.Errorf("prism: smoke: interaction or theme state did not survive")
	}
	return nil
}
