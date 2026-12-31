package widget

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/metalgrid/weld/ui"
)

// SelectionState stores a selected option index.
type SelectionState struct {
	selected int
}

// NewSelectionState creates a selection state with no selection.
func NewSelectionState() *SelectionState {
	return &SelectionState{selected: -1}
}

// Selected returns the selected option index.
func (s *SelectionState) Selected() int {
	if s == nil {
		return -1
	}
	return s.selected
}

// Select changes the selected option index.
func (s *SelectionState) Select(index int) {
	if s != nil {
		s.selected = index
	}
}

type picker struct {
	styleMetadata
	id        ui.ID
	options   []string
	state     *SelectionState
	style     Style
	onSelect  func(int)
	width     float32
	height    float32
	textSizes []ui.Size
}

// FontOption pairs a display label with a font path.
type FontOption struct {
	Label string
	Path  string
}

// FontSizeOption pairs a display label with a numeric size.
type FontSizeOption struct {
	Label string
	Value float32
}

// FontPicker is an element that selects a font path through external state.
type FontPicker struct {
	picker
}

// FontSizePicker is an element that selects a numeric size through external state.
type FontSizePicker struct {
	picker
}

// NewFontPicker creates a font selection control.
func NewFontPicker(id ui.ID, options []string, state *SelectionState, style Style, onChange func(string)) *FontPicker {
	labeled := make([]FontOption, len(options))
	for i, path := range options {
		label := filepath.Base(path)
		if path == "" {
			label = "Default"
		}
		labeled[i] = FontOption{Label: label, Path: path}
	}
	return NewFontPickerWithOptions(id, labeled, state, style, onChange)
}

// NewFontPickerWithOptions creates a font picker with explicit labels.
func NewFontPickerWithOptions(id ui.ID, options []FontOption, state *SelectionState, style Style, onChange func(string)) *FontPicker {
	options = slices.Clone(options)
	labels := make([]string, len(options))
	for i, option := range options {
		labels[i] = option.Label
	}
	p := &FontPicker{}
	p.typeName = "font-picker"
	p.defaultStyle = style
	p.id = id
	p.options = labels
	p.state = state
	p.style = style
	p.onSelect = func(index int) {
		if onChange != nil && index >= 0 && index < len(options) {
			onChange(options[index].Path)
		}
	}
	return p
}

// NewFontSizePicker creates a font size selection control.
func NewFontSizePicker(id ui.ID, options []float32, state *SelectionState, style Style, onChange func(float32)) *FontSizePicker {
	labeled := make([]FontSizeOption, len(options))
	for i, value := range options {
		labeled[i] = FontSizeOption{
			Label: strconv.FormatFloat(float64(value), 'f', -1, 32) + " pt",
			Value: value,
		}
	}
	return NewFontSizePickerWithOptions(id, labeled, state, style, onChange)
}

// NewFontSizePickerWithOptions creates a size picker with explicit labels.
func NewFontSizePickerWithOptions(id ui.ID, options []FontSizeOption, state *SelectionState, style Style, onChange func(float32)) *FontSizePicker {
	options = slices.Clone(options)
	labels := make([]string, len(options))
	for i, option := range options {
		labels[i] = option.Label
	}
	p := &FontSizePicker{}
	p.typeName = "font-size-picker"
	p.defaultStyle = style
	p.id = id
	p.options = labels
	p.state = state
	p.style = style
	p.onSelect = func(index int) {
		if onChange != nil && index >= 0 && index < len(options) {
			onChange(options[index].Value)
		}
	}
	return p
}

// ID returns the stable element ID supplied to the constructor.
func (p *picker) ID() ui.ID {
	return p.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*picker) TabStop() bool { return true }

func (p *picker) selectedIndex() int {
	if p.state == nil || len(p.options) == 0 {
		return -1
	}
	selected := p.state.Selected()
	if selected < 0 || selected >= len(p.options) {
		return 0
	}
	return selected
}

// Layout requires selection state and measures every option before caching the
// picker dimensions.
func (p *picker) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return p.layout(context, constraints, nil)
}

// LayoutResolved lays out the typography picker with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (p *picker) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return p.layout(context, constraints, &style)
}

func (p *picker) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if p.state == nil {
		return ui.Size{}, errors.New("widget: selection state is required")
	}
	if resolved == nil {
		if _, err := p.resolveStyleWithParts(context, p, &p.style); err != nil {
			return ui.Size{}, err
		}
		if err := p.style.validate(); err != nil {
			return ui.Size{}, err
		}
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		p.style = style
	}
	p.textSizes = make([]ui.Size, len(p.options))
	var width float32
	var height float32
	for i, option := range p.options {
		textSize, err := context.MeasureText(option, p.style.FontPath, p.style.FontSize)
		if err != nil {
			return ui.Size{}, err
		}
		p.textSizes[i] = textSize
		width = max(width, textSize.Width)
		height = max(height, textSize.Height)
	}
	width += 16
	contentConstraints := p.style.contentConstraints(constraints)
	contentSize := ui.Size{
		Width:  width + 2*p.style.Padding,
		Height: height + 2*p.style.Padding,
	}.Constrain(contentConstraints)
	size := p.style.outerSize(contentSize).Constrain(constraints)
	insets := p.style.layoutInsets()
	p.width = max(0, size.Width-insets.Horizontal())
	p.height = max(0, size.Height-insets.Vertical())
	return size, nil
}

// Paint emits the background and selected option when a valid selection exists;
// invalid selections produce no commands.
func (p *picker) Paint(context *ui.PaintContext) {
	contentContext := context.Child(p.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: p.width, Height: p.height})
	p.style.paintBackground(contentContext, ui.Rect{Width: p.width, Height: p.height})
	index := p.selectedIndex()
	if index < 0 {
		return
	}
	const markerWidth = 8
	textSize := p.textSizes[index]
	textY := (p.height - textSize.Height) / 2
	markerX := max(0, p.width-p.style.Padding-markerWidth)
	textContext := contentContext.Child(ui.Point{})
	if p.style.Padding+textSize.Width > markerX {
		// Clip the full caption before the marker without moving or refitting it.
		textContext.SetClip(ui.Rect{Width: markerX, Height: p.height})
	}
	textContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{X: p.style.Padding, Y: textY, Width: textSize.Width, Height: textSize.Height},
		Color:    p.style.TextColor,
		Text:     p.options[index],
		FontPath: p.style.FontPath,
		FontSize: p.style.FontSize,
	})
	chevronContext := contentContext.Child(ui.Point{X: markerX, Y: textY})
	chevronContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: markerWidth, Height: textSize.Height},
		Color:    p.style.TextColor,
		Text:     "v",
		FontPath: p.style.FontPath,
		FontSize: p.style.FontSize,
	})
	contentContext.Append(chevronContext.Commands())
	contentContext.Append(textContext.Commands())
	context.Append(contentContext.Commands())
}

func (p *picker) selectOption(index int) {
	if index < 0 || index >= len(p.options) {
		return
	}
	p.state.Select(index)
	if p.onSelect != nil {
		p.onSelect(index)
	}
}

// HandleEvent ignores empty pickers and unsupported keys, and reports selection
// through the configured callback.
func (p *picker) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != p.id || p.state == nil || len(p.options) == 0 {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(p.id) == nil
	case ui.EventPointerUp:
		current := p.state.Selected()
		if current < 0 || current >= len(p.options) {
			current = -1
		}
		p.selectOption((current + 1) % len(p.options))
		return true
	case ui.EventKeyDown:
		if event.Key != "ArrowDown" && event.Key != "ArrowUp" && event.Key != "Enter" {
			return false
		}
		current := p.state.Selected()
		if current < 0 || current >= len(p.options) {
			if event.Key == "ArrowUp" {
				current = len(p.options) - 1
			} else {
				current = 0
			}
		} else {
			switch event.Key {
			case "ArrowDown":
				current = (current + 1) % len(p.options)
			case "ArrowUp":
				current = (current - 1 + len(p.options)) % len(p.options)
			}
		}
		p.selectOption(current)
		return true
	}
	return false
}
