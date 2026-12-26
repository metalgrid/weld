package main

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const actionFontSize = 14

type actionButton struct {
	*widget.Button
	class string
}

func newActionButton(id ui.ID, class, label string, onClick func()) actionButton {
	return actionButton{Button: widget.NewButton(id, label, widget.Style{FontSize: actionFontSize}, onClick), class: class}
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

func (v *galleryView) actionButton(r ui.Rect, b actionButton) {
	if !valid(r) {
		return
	}
	id := b.ID()
	base := disabled
	if !b.StateMetadata().Disabled {
		base = on(id == "latched" && v.g.latched)
		v.addElement(r, b.Button, "Enter")
	}
	binding := v.binding(b.class, v.state(id, base))
	style := presentation.LayoutStyle{
		Binding:           binding,
		TextColorFallback: v.style("window", 0).RGBA("color"),
		FontSize:          v.textSize(binding.Slots(presentation.Host), actionFontSize),
	}
	layout := ui.LayoutContext{Measure: v.measureButtonText}
	box := ui.Size{Width: r.Width, Height: r.Height}
	if _, err := presentation.LayoutBound(b.Button, &layout, ui.Constraints{Min: box, Max: box}, style); err != nil {
		if v.err == nil {
			v.err = err
		}
		return
	}
	ctx := v.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	b.Paint(ctx)
	v.ctx.Append(ctx.Commands())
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
