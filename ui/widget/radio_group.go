package widget

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/ui"
)

// RadioOption describes one radio group option.
type RadioOption struct {
	ID    ui.ID
	Label string
}

// RadioGroup coordinates shared selection state across vertically stacked
// radio options.
type RadioGroup struct {
	styleMetadata
	id           ui.ID
	radios       []*Radio
	state        *RadioGroupState
	style        Style
	optionColors partColors
	onSelect     func(ui.ID)
	width        float32
	height       float32
	rowRects     []ui.Rect
}

// NewRadioGroup creates a radio group with shared state.
func NewRadioGroup(id ui.ID, options []RadioOption, state *RadioGroupState, style Style, onSelect func(ui.ID)) *RadioGroup {
	childStyle := style
	childStyle.Margin = ui.Edges{}
	radios := make([]*Radio, len(options))
	for i, option := range options {
		radios[i] = NewRadio(option.ID, state, option.Label, childStyle, onSelect)
		radios[i].focus = false
	}
	return &RadioGroup{
		id:           id,
		radios:       radios,
		state:        state,
		style:        style,
		typeName:     "radio-group",
		defaultStyle: style,
		onSelect:     onSelect,
		rowRects:     make([]ui.Rect, len(radios)),
	}
}

// ID provides the stable routing key used for event targets and focus.
func (g *RadioGroup) ID() ui.ID {
	return g.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*RadioGroup) TabStop() bool { return true }

func (g *RadioGroup) childContext(parent *ui.LayoutContext) *ui.LayoutContext {
	if parent == nil {
		parent = &ui.LayoutContext{}
	}
	return &ui.LayoutContext{Measure: parent.Measure, Shape: parent.Shape, StyleSheet: parent.StyleSheet}
}

// Layout requires group state and lays out each radio within the remaining
// constraints, returning child failures with the group ID.
func (g *RadioGroup) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return g.layout(context, constraints, nil)
}

// LayoutResolved lays out the radio group with a complete style, bypassing legacy
// CSS without changing the constructor defaults or selector metadata.
// Child radios use the same style, with margin applied only to the group.
func (g *RadioGroup) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return g.layout(context, constraints, &style)
}

func (g *RadioGroup) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if g.state == nil {
		return ui.Size{}, errors.New("widget: radio group state is required")
	}
	var optionColors partColors
	if resolved == nil {
		binding, err := g.resolveStyleWithParts(context, g, &g.style)
		if err != nil {
			return ui.Size{}, err
		}
		if err := g.style.validate(); err != nil {
			return ui.Size{}, err
		}
		optionColors = newPartColors(binding, "option")
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		g.style = style
	}
	contentConstraints := g.style.contentConstraints(constraints)
	g.rowRects = make([]ui.Rect, len(g.radios))
	var childStyle *Style
	if resolved != nil || g.hostBinding != nil {
		// Use the group's style for its owned options without applying its margin twice.
		style := g.style
		style.Margin = ui.Edges{}
		childStyle = &style
	}
	var width float32
	var offset float32
	for i, radio := range g.radios {
		radioConstraints := contentConstraints
		radioConstraints.Max.Height = max(0, contentConstraints.Max.Height-offset)
		size, err := radio.layout(g.childContext(context), radioConstraints, childStyle)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout radio group %q: %w", g.id, err)
		}
		g.rowRects[i] = ui.Rect{
			X:      g.style.Padding,
			Y:      g.style.Padding + offset,
			Width:  size.Width,
			Height: size.Height,
		}
		width = max(width, size.Width)
		offset += size.Height
	}
	contentSize := ui.Size{
		Width:  width + 2*g.style.Padding,
		Height: offset + 2*g.style.Padding,
	}.Constrain(contentConstraints)
	g.width = contentSize.Width
	g.height = contentSize.Height
	g.optionColors = optionColors
	return g.style.outerSize(contentSize).Constrain(constraints), nil
}

// Paint emits the group background and child radio commands within the cached
// content clip.
func (g *RadioGroup) Paint(context *ui.PaintContext) {
	contentContext := context.Child(g.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: g.width, Height: g.height})
	g.style.paintBackground(contentContext, ui.Rect{Width: g.width, Height: g.height})
	for i, radio := range g.radios {
		rect := g.rowRects[i]
		rowContext := contentContext.Child(ui.Point{X: rect.X, Y: rect.Y})
		g.optionColors.paintSelectableFill(rowContext, ui.Rect{Width: rect.Width, Height: rect.Height}, g.style, false)
		radio.paint(rowContext, g.optionColors.textColor(radio.style.TextColor))
		contentContext.Append(rowContext.Commands())
	}
	context.Append(contentContext.Commands())
}

func (g *RadioGroup) selectRadio(index int) {
	if index < 0 || index >= len(g.radios) {
		return
	}
	g.state.Select(g.radios[index].id)
	if g.onSelect != nil {
		g.onSelect(g.radios[index].id)
	}
}

// HandleEvent routes pointer events to the radio under the pointer and keyboard
// events through the shared selection state.
func (g *RadioGroup) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != g.id || g.state == nil {
		return false
	}
	if event.Type == ui.EventPointerMove || event.Type == ui.EventPointerDown || event.Type == ui.EventPointerUp {
		if radio, local := g.radioAt(event.Pointer); radio != nil {
			event.Pointer = local
			event.Target = radio.id
			if event.Type == ui.EventPointerDown && !context.IsDisabled(radio) {
				_ = context.Focus(g.id)
			}
			return context.HandleEvent(radio, event)
		}
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(g.id) == nil
	case ui.EventKeyDown:
		if event.Key != "ArrowDown" && event.Key != "ArrowUp" || len(g.radios) == 0 {
			return false
		}
		current := -1
		for i, radio := range g.radios {
			if radio.id == g.state.Selected() {
				current = i
			}
		}
		if event.Key == "ArrowDown" {
			current = (current + 1) % len(g.radios)
		} else {
			current = (current - 1 + len(g.radios)) % len(g.radios)
		}
		g.selectRadio(current)
		return true
	}
	return false
}

func (g *RadioGroup) radioAt(pointer ui.Point) (*Radio, ui.Point) {
	origin := g.style.contentOrigin()
	pointer.X -= origin.X
	pointer.Y -= origin.Y
	for i, radio := range g.radios {
		rect := g.rowRects[i]
		local := pointer
		local.X -= rect.X
		local.Y -= rect.Y
		if (ui.Rect{Width: rect.Width, Height: rect.Height}).Contains(local) {
			return radio, local
		}
	}
	return nil, ui.Point{}
}
