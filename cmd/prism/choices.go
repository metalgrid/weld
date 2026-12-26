package main

import (
	"fmt"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

type choiceTarget interface {
	ui.Element
	presentation.LayoutTarget
}

func (v *galleryView) choices(r ui.Rect, gap float32) float32 {
	g := v.g
	type choice struct {
		target  choiceTarget
		label   string
		checked bool
	}
	groups := [...]struct {
		class         string
		activationKey ui.Key
		items         [3]choice
	}{
		{class: "check", activationKey: "Space"},
		{class: "radio"},
		{class: "switch"},
	}
	for i, label := range [...]string{"Option A", "Option B", "Option C"} {
		checkOn, switchOn := g.checks[i].Checked(), g.switches[i].Checked()
		checkLabel, switchLabel := "Unchecked", "Off"
		if checkOn {
			checkLabel = "Checked"
		}
		if switchOn {
			switchLabel = "On"
		}
		if i == 2 {
			checkLabel, switchLabel = "Disabled", "Disabled"
		}
		radio := g.radios[i]
		groups[0].items[i] = choice{g.checkboxes[i], checkLabel, checkOn}
		groups[1].items[i] = choice{radio, label, g.radio.Selected() == radio.ID()}
		groups[2].items[i] = choice{g.switchControls[i], switchLabel, switchOn}
	}
	cols := 3
	if r.Width < 280 {
		cols = 2
	}
	row := min(64, max(24, v.style("check", 0).Pixels("min-height", 28)))
	block := row * 3
	w := max(0, (r.Width-gap*float32(cols-1))/float32(cols))
	for i, group := range groups {
		x, y := r.X+float32(i%cols)*(w+gap), r.Y+float32(i/cols)*(block+gap)
		if i%cols != 0 {
			v.separator(rect(x-gap/2, y+5, 1, block-10))
		}
		for j, item := range group.items {
			v.choice(rect(x+2, y+float32(j)*row, w-4, row), item.target, group.class, item.label, group.activationKey, item.checked)
		}
	}
	rows := (len(groups) + cols - 1) / cols
	return r.Y + float32(rows)*block + float32(rows-1)*gap
}

func (v *galleryView) choice(r ui.Rect, target choiceTarget, class, label string, activationKey ui.Key, selected bool) {
	if !valid(r) {
		return
	}
	base := visualState(0)
	if (*ui.EventContext)(nil).IsDisabled(target) {
		base = disabled
	}
	interaction := v.state(target.ID(), base)
	if v.sizeChoiceMark == nil {
		p := v.painter
		p.choiceLayout.Measure = p.measureWidgetText
		p.sizeChoiceMark = func(size float32) float32 {
			return p.fontSize(icons.FontIdentifier, size)
		}
	}
	choice := presentation.ChoiceLayoutStyle{Caption: label, SizeMarkFont: v.sizeChoiceMark}
	for i := range choice.Bindings {
		state := selectorState(interaction | on(i == 1))
		binding, ok := v.Lookup(class, state)
		if !ok {
			if v.err == nil {
				v.err = fmt.Errorf("prism: .%s choice has no compiled state %#x", class, state)
			}
			return
		}
		choice.Bindings[i] = binding
	}
	active := 0
	if selected {
		active = 1
	}
	style := presentation.LayoutStyle{
		Choice: &choice, FixedBorderBox: true,
		TextColorFallback: v.style("window", 0).RGBA("color"),
		FontSize:          v.textSize(choice.Bindings[active].Slots(presentation.Host), 14),
	}
	box := ui.Size{Width: r.Width, Height: r.Height}
	if _, err := presentation.LayoutBound(target, &v.choiceLayout, ui.Constraints{Min: box, Max: box}, style); err != nil {
		if v.err == nil {
			v.err = err
		}
		return
	}
	if base&disabled == 0 {
		v.addElement(r, target, activationKey)
	}
	ctx := v.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	target.Paint(ctx)
	v.ctx.Append(ctx.Commands())
}
