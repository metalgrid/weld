package main

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

type actionButton struct {
	*widget.Button
	class string
	label string
}

func newActionButton(id ui.ID, class, label string, onClick func()) actionButton {
	return actionButton{Button: widget.NewButton(id, label, widget.DefaultStyle(), onClick), class: class, label: label}
}

func (g *gallery) initButtons() {
	g.buttons = [4]actionButton{
		newActionButton("primary", "primary", "Primary", func() {
			g.activations++
			g.note(fmt.Sprintf("Primary activated · %d", g.activations))
		}),
		newActionButton("secondary", "button", "Secondary", func() {
			g.slider.SetValue(25)
			g.note("Secondary set level to 25%")
		}),
		newActionButton("disabled-button", "button", "Disabled", nil),
		newActionButton("latched", "button", "Toggle", func() {
			g.latched = !g.latched
			if g.latched {
				g.note("Toggle engaged")
			} else {
				g.note("Toggle released")
			}
		}),
	}
	g.buttons[2].SetStateMetadata(ui.StateMetadata{Disabled: true})
}

// The gallery owns hit testing, focus, and press capture. Only an eligible
// release or keyboard activation reaches the widget, through the event
// context so disabled widgets still refuse delivery.
func (h hit) handleActivation(e ui.Event) bool {
	if h.button != nil {
		e.Target = h.id
		// Preserve Prism's Space shortcut without changing widget.Button's keys.
		if e.Type == ui.EventKeyDown && e.Key == "Space" {
			e.Key = "Enter"
		}
		return (*ui.EventContext)(nil).HandleEvent(h.button, e)
	}
	if h.activate != nil {
		h.activate()
		return true
	}
	return false
}

func (v *galleryView) actionButton(r ui.Rect, b actionButton) {
	id := b.ID()
	var base visualState
	if b.StateMetadata().Disabled {
		base = disabled
	} else {
		if valid(r) {
			v.g.hits = append(v.g.hits, hit{id: id, rect: r, content: v.content, button: b.Button})
		}
		base = on(id == "latched" && v.g.latched)
	}
	state := v.state(id, base)
	v.surface(r, b.class, state)
	inner := inset(r, 5, 0)
	slots := v.style(b.class, state)
	color, ok := slots.Color("color")
	if !ok {
		color, _ = v.style("window", 0).Color("color")
	}
	font := v.textSize(slots, 14)
	if !valid(inner) || color.A == 0 {
		return
	}

	// Prism owns ellipsis fitting, pixel rounding and the CSS surface. Share
	// the widget's measured run with the label painter, including a redraw
	// after a scroll clamp, without asking the backend to measure it again.
	layout := ui.LayoutContext{Measure: v.measureButtonText}
	box := ui.Size{Width: inner.Width, Height: inner.Height}
	style := widget.Style{FontSize: font, TextColor: color}
	if _, err := b.LayoutResolved(&layout, ui.Constraints{Min: box, Max: box}, style); err != nil {
		if v.err == nil {
			v.err = err
		}
		return
	}
	v.label(inner, b.label, "", font, color, center)
}

func (v *galleryView) measureButtonText(text, font string, size float32) (ui.Size, error) {
	key := textKey{text, font, size}
	if measured, ok := v.measured[key]; ok {
		return measured, nil
	}
	measured, err := v.layout.MeasureText(text, font, size)
	if err != nil {
		return ui.Size{}, err
	}
	v.measured[key] = measured
	return measured, nil
}
