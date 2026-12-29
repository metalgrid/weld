package main

import (
	"fmt"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const actionFontSize = 14

type actionButton struct {
	*widget.Button
	class                   string
	iconOnlyUsesHostPadding bool
}

func newActionButton(id ui.ID, class, label string, onClick func()) actionButton {
	return actionButton{Button: widget.NewButton(id, label, widget.Style{FontSize: actionFontSize}, onClick), class: class}
}

func newIconButton(id ui.ID, class, name string, glyph rune, onClick func()) actionButton {
	button := newActionButton(id, class, "", onClick)
	button.SetIcon(icons.FontIdentifier, glyph)
	button.SetAccessibleName(name)
	return button
}

func (g *gallery) initButtons() {
	g.reloadButton = newIconButton("reload", "button", "Reload styles", reloadGlyph, g.reloadTheme)
	g.resetButton = newIconButton("reset", "button", "Reset samples", resetGlyph, g.reset)
	g.themeButton = newIconButton("theme", "button", "Switch color theme", icons.IconCircleHalf, g.switchTheme)
	g.initStepperButtons()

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

func (g *gallery) initStepperButtons() {
	g.levelDown = newIconButton("level-down", "button", "Decrease level by 5", icons.IconMinus, func() { g.adjustLevel(-5) })
	g.levelUp = newIconButton("level-up", "button", "Increase level by 5", icons.IconPlus, func() { g.adjustLevel(5) })
}

func (g *gallery) adjustLevel(delta float32) {
	g.slider.SetValue(min(100, max(0, g.slider.Value()+delta)))
}

// layoutInCell keeps the Button border box equal to Prism's fixed hit cell.
// Palette validation and rendering both use this layout contract.
func (b actionButton) layoutInCell(ctx *ui.LayoutContext, box ui.Size, style presentation.LayoutStyle) error {
	style.FixedBorderBox = true
	style.IconOnlyUsesHostPadding = b.iconOnlyUsesHostPadding
	_, err := presentation.LayoutBound(b.Button, ctx, ui.Constraints{Min: box, Max: box}, style)
	return err
}

func (v *galleryView) actionButton(r ui.Rect, b actionButton, isChecked bool) {
	if !valid(r) {
		return
	}
	id := b.ID()
	base := disabled
	if !b.StateMetadata().Disabled {
		base = on(isChecked)
	}
	binding := v.binding(b.class, v.state(id, base))
	if v.sizeButtonIcon == nil {
		v.sizeButtonIcon = v.fontSize
	}
	style := presentation.LayoutStyle{
		Binding:           binding,
		TextColorFallback: v.style("window", 0).RGBA("color"),
		FontSize:          v.textSize(binding.Slots(presentation.Host), actionFontSize),
		SizeIconFont:      v.sizeButtonIcon,
	}
	box := ui.Size{Width: r.Width, Height: r.Height}
	if err := b.layoutInCell(v.cachedLayout(), box, style); err != nil {
		if v.err == nil {
			v.err = err
		}
		return
	}
	if base&disabled == 0 {
		v.addElement(r, b.Button, "Enter", b.class, base)
	}
	ctx := v.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	b.Paint(ctx)
	v.ctx.Append(ctx.Commands())
}
