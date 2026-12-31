package widget

import (
	"errors"
	"fmt"
	"slices"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// ListState stores selection and scroll state. Use [NewListState] to start
// without a selection; the zero value holds index zero.
type ListState struct {
	selected int
	ui.ScrollState
}

// NewListState creates a list state with no selection.
func NewListState() *ListState {
	return &ListState{selected: -1}
}

// Selected returns the selected list index.
func (s *ListState) Selected() int {
	if s == nil {
		return -1
	}
	return s.selected
}

// Select stores a zero-based list index, or -1 to clear selection. It does not
// validate the index against a list or invoke a selection callback.
func (s *ListState) Select(index int) {
	if s != nil {
		s.selected = index
	}
}

// List is a virtualized element that keeps selection and scrolling in external
// state.
type List struct {
	styleMetadata
	id             ui.ID
	items          []string
	state          *ListState
	style          Style
	rowColors      partColors
	selectedColors partColors
	onSelect       func(int)
	width          float32
	height         float32
	contentWidth   float32
	contentHeight  float32
	viewportHeight float32
	rowRects       []ui.Rect
	rowOffsets     []float32
	textSizes      []ui.Size
	visible        []int
	measured       bool
}

// NewList creates a list with persistent selection and scroll state.
func NewList(id ui.ID, items []string, state *ListState, style Style, onSelect func(int)) *List {
	return &List{
		id:           id,
		items:        slices.Clone(items),
		state:        state,
		style:        style,
		typeName:     "list",
		defaultStyle: style,
		onSelect:     onSelect,
		rowRects:     make([]ui.Rect, len(items)),
		textSizes:    make([]ui.Size, len(items)),
	}
}

// ID provides the stable routing key used for event targets and focus.
func (l *List) ID() ui.ID {
	return l.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*List) TabStop() bool { return true }

// SetItems replaces the list items and invalidates cached measurements.
func (l *List) SetItems(items []string) {
	l.items = slices.Clone(items)
	l.rowRects = make([]ui.Rect, len(items))
	l.textSizes = make([]ui.Size, len(items))
	l.rowOffsets = nil
	l.visible = nil
	l.measured = false
}

func (l *List) measure(context *ui.LayoutContext) error {
	if l.measured && len(l.rowOffsets) == len(l.items)+1 {
		return nil
	}
	l.textSizes = make([]ui.Size, len(l.items))
	l.rowOffsets = make([]float32, len(l.items)+1)
	l.rowOffsets[0] = l.style.Padding
	var width float32
	for i, item := range l.items {
		textSize, err := context.MeasureText(item, l.style.FontPath, l.style.FontSize)
		if err != nil {
			return fmt.Errorf("widget: measure list %q: %w", l.id, err)
		}
		l.textSizes[i] = textSize
		rowHeight := textSize.Height + 2*l.style.Padding
		l.rowOffsets[i+1] = l.rowOffsets[i] + rowHeight
		width = max(width, textSize.Width)
	}
	l.contentWidth = width + 2*l.style.Padding
	l.contentHeight = l.rowOffsets[len(l.items)] + l.style.Padding
	l.measured = true
	return nil
}

// Layout measures items and caches only rows intersecting the current viewport.
// Missing state or measurement failures are returned to the caller.
func (l *List) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return l.layout(context, constraints, nil)
}

// LayoutResolved lays out the list with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (l *List) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return l.layout(context, constraints, &style)
}

func (l *List) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if l.state == nil {
		return ui.Size{}, errors.New("widget: list state is required")
	}
	previousStyle := l.style
	var binding presentation.Binding
	if resolved == nil {
		var err error
		binding, err = l.resolveStyleWithParts(context, l, &l.style)
		if err != nil {
			return ui.Size{}, err
		}
		if err := l.style.validate(); err != nil {
			return ui.Size{}, err
		}
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		l.style = style
	}
	if !previousStyle.equal(l.style) {
		l.measured = false
	}
	if err := l.measure(context); err != nil {
		return ui.Size{}, err
	}
	if len(l.rowRects) != len(l.items) {
		l.rowRects = make([]ui.Rect, len(l.items))
	}
	contentConstraints := l.style.contentConstraints(constraints)
	viewport := ui.Size{Width: l.contentWidth, Height: l.contentHeight}.Constrain(contentConstraints)
	l.width = viewport.Width
	l.height = viewport.Height
	l.viewportHeight = viewport.Height
	l.state.SetContentSize(l.contentHeight)
	l.state.SetViewportSize(viewport.Height)
	l.visible = l.visible[:0]
	clear(l.rowRects)
	first, last := l.state.VisibleRange(l.rowOffsets)
	for i := first; i < last; i++ {
		l.visible = append(l.visible, i)
		l.rowRects[i] = ui.Rect{
			X:      l.style.Padding,
			Y:      l.rowOffsets[i] - l.state.Offset(),
			Width:  max(0, viewport.Width-2*l.style.Padding),
			Height: l.rowOffsets[i+1] - l.rowOffsets[i],
		}
	}
	l.rowColors = newPartColors(binding, "row")
	l.selectedColors = newPartColors(binding, "selection")
	return l.style.outerSize(viewport).Constrain(constraints), nil
}

// Paint emits the background and visible rows only, keeping virtualized items
// outside the viewport out of the command stream.
func (l *List) Paint(context *ui.PaintContext) {
	contentContext := context.Child(l.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: l.width, Height: l.height})
	l.style.paintBackground(contentContext, ui.Rect{Width: l.width, Height: l.height})
	for _, i := range l.visible {
		item := l.items[i]
		rect := l.rowRects[i]
		rowContext := contentContext.Child(ui.Point{X: rect.X, Y: rect.Y})
		selected := l.state.Selected() == i
		colors := l.rowColors
		if selected {
			colors = colors.withOverrides(l.selectedColors)
		}
		colors.paintSelectableFill(rowContext, ui.Rect{Width: rect.Width, Height: rect.Height}, l.style, selected)
		textContext := rowContext.Child(ui.Point{Y: l.style.Padding})
		textContext.Add(ui.PaintCommand{
			Type:     ui.PaintText,
			Rect:     ui.Rect{Width: l.textSizes[i].Width, Height: l.textSizes[i].Height},
			Color:    colors.textColor(l.style.TextColor),
			Text:     item,
			FontPath: l.style.FontPath,
			FontSize: l.style.FontSize,
		})
		rowContext.Append(textContext.Commands())
		contentContext.Append(rowContext.Commands())
	}
	context.Append(contentContext.Commands())
}

func (l *List) rowAt(point ui.Point) int {
	for _, i := range l.visible {
		if l.rowRects[i].Contains(point) {
			return i
		}
	}
	return -1
}

func (l *List) ensureVisible(index int) {
	if index < 0 || index >= len(l.rowOffsets)-1 || l.viewportHeight <= 0 {
		return
	}
	top := l.rowOffsets[index]
	bottom := l.rowOffsets[index+1]
	offset := l.state.Offset()
	if top < offset {
		l.state.SetOffset(top)
		return
	}
	if bottom > offset+l.viewportHeight {
		l.state.SetOffset(bottom - l.viewportHeight)
	}
}

func (l *List) selectItem(index int) {
	if index < 0 || index >= len(l.items) {
		return
	}
	l.state.Select(index)
	l.ensureVisible(index)
	if l.onSelect != nil {
		l.onSelect(index)
	}
}

// arrowIndex wraps a nonempty collection. Missing selections start at
// the last item for ArrowUp and the first item for ArrowDown.
func arrowIndex(current, count int, key ui.Key) int {
	if key == "ArrowUp" {
		if current <= 0 || current >= count {
			return count - 1
		}
		return current - 1
	}
	if current < 0 || current >= count-1 {
		return 0
	}
	return current + 1
}

// HandleEvent updates selection and scrolling for supported events; unsupported
// keys and events for other targets return false.
func (l *List) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != l.id || l.state == nil {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(l.id) == nil
	case ui.EventPointerUp:
		if i := l.rowAt(l.style.contentPoint(event.Pointer)); i >= 0 {
			l.selectItem(i)
			return true
		}
	case ui.EventMouseWheel:
		step := max(20, l.style.FontSize*2)
		before := l.state.Offset()
		l.state.ScrollBy(-event.Wheel.Y * step)
		return before != l.state.Offset()
	case ui.EventKeyDown:
		if event.Key == "PageUp" || event.Key == "PageDown" {
			before := l.state.Offset()
			if event.Key == "PageUp" {
				l.state.ScrollBy(-l.viewportHeight)
			} else {
				l.state.ScrollBy(l.viewportHeight)
			}
			return l.state.Offset() != before
		}
		if len(l.items) == 0 || (event.Key != "ArrowDown" && event.Key != "ArrowUp" && event.Key != "Enter") {
			return false
		}
		current := l.state.Selected()
		if event.Key != "Enter" {
			current = arrowIndex(current, len(l.items), event.Key)
		}
		if current >= 0 {
			l.selectItem(current)
		}
		return true
	}
	return false
}
