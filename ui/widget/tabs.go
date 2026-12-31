package widget

import (
	"errors"
	"fmt"
	"slices"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/tabcell"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// TabItem describes one tab and its optional content.
type TabItem struct {
	ID      ui.ID
	Label   string
	Content ui.Element
}

// TabState stores the selected tab identifier.
type TabState struct {
	selected ui.ID
}

// NewTabState creates an empty tab state.
func NewTabState() *TabState {
	return &TabState{}
}

// Selected returns the selected tab identifier.
func (s *TabState) Selected() ui.ID {
	if s == nil {
		return ""
	}
	return s.selected
}

// Select changes the selected tab identifier.
func (s *TabState) Select(id ui.ID) {
	if s != nil {
		s.selected = id
	}
}

// Tabs is an element that routes input between a tab bar and the selected
// content panel.
type Tabs struct {
	localViewport
	styleMetadata
	id           ui.ID
	items        []TabItem
	state        *TabState
	style        Style
	tabColors    partColors
	onSelect     func(ui.ID)
	width        float32
	height       float32
	tabRects     []ui.Rect
	tabTextSizes []ui.Size
	fittedTabs   []tabcell.Cell
	tabBarHeight float32
	contentRect  ui.Rect
	contentSize  ui.Size
}

// NewTabs creates a tabbed element with persistent selection state.
func NewTabs(id ui.ID, items []TabItem, state *TabState, style Style, onSelect func(ui.ID)) *Tabs {
	t := &Tabs{id: id, items: slices.Clone(items), state: state, style: style, onSelect: onSelect, typeName: "tabs", defaultStyle: style}
	viewport.Bind(&t.localViewport, t.revealChild, nil)
	viewport.BindHit(&t.localViewport, t.panelAt)
	return t
}

// ID provides the stable routing key used for event targets and focus.
func (t *Tabs) ID() ui.ID {
	return t.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Tabs) TabStop() bool { return true }

// InputChildren visits all nonnil panels, with only the effective selection visible.
func (t *Tabs) InputChildren(yield func(ui.Element, bool) bool) {
	selected := t.selectedIndex()
	for i, item := range t.items {
		if item.Content != nil && !yield(item.Content, i == selected) {
			return
		}
	}
}

func (t *Tabs) selectedIndex() int {
	if t.state == nil || len(t.items) == 0 {
		return -1
	}
	selected := t.state.Selected()
	for i, item := range t.items {
		if item.ID == selected {
			return i
		}
	}
	return 0
}

func (t *Tabs) childContext(parent *ui.LayoutContext) *ui.LayoutContext {
	if parent == nil {
		parent = &ui.LayoutContext{}
	}
	child := *parent
	child.Children = nil
	return &child
}

// Layout requires tab state and lays out only the selected panel, returning
// measurement or child layout failures to the caller.
func (t *Tabs) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return t.layout(context, constraints, nil)
}

// LayoutResolved lays out the tabs chrome with a complete style for this call.
// It bypasses the file theme on the tabs without changing their defaults.
// The selected panel still uses its own Layout method.
func (t *Tabs) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return t.layout(context, constraints, &style)
}

func (t *Tabs) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if t.state == nil {
		return ui.Size{}, errors.New("widget: tab state is required")
	}
	var binding presentation.Binding
	var style Style
	var err error
	if resolved == nil {
		binding, err = t.resolveStyleWithParts(context, t, &style)
		if err == nil {
			err = style.validate()
		}
	} else {
		style, err = resolved.resolvedCopy()
	}
	if err != nil {
		return ui.Size{}, err
	}
	contentConstraints := style.contentConstraints(constraints)
	tabRects := make([]ui.Rect, len(t.items))
	tabTextSizes := make([]ui.Size, len(t.items))
	for i, item := range t.items {
		textSize, err := context.MeasureText(item.Label, style.FontPath, style.FontSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: measure tab %q: %w", item.ID, err)
		}
		tabTextSizes[i] = textSize
		tabRects[i] = ui.Rect{
			Y:      style.Padding,
			Width:  textSize.Width + 2*style.Padding,
			Height: textSize.Height + 2*style.Padding,
		}
	}
	tabBarWidth, tabBarHeight := layoutTabBar(tabRects, contentConstraints.Max.Width, style.Padding)
	tabColors := newPartColors(binding, "tab")
	var fitted []tabcell.Cell
	slots, _ := binding.PartSlots("tab")
	if _, explicit := slots.Alignment("justify-content"); explicit {
		decoration := tabcell.NewStyle(slots, binding.Slots(presentation.Fill), uniformPadding(style.Padding), textcell.Left)
		fitted = make([]tabcell.Cell, len(t.items))
		for i, item := range t.items {
			r := tabRects[i]
			// Fit the paint of an oversized tab to the visible width. The tab
			// itself still wraps and receives input at its natural size.
			width := max(0, min(r.Width, contentConstraints.Max.Width-r.X))
			cell := decoration.Place(ui.Rect{Width: width, Height: r.Height}, textcell.Run{
				Text: item.Label, Font: style.FontPath, FontSize: style.FontSize, Color: tabColors.textColor(style.TextColor),
			})
			if err := cell.Fit(textfit.Measurer(context.MeasureText), &tabTextSizes[i]); err != nil {
				return ui.Size{}, fmt.Errorf("widget: fit tab %q: %w", item.ID, err)
			}
			fitted[i] = cell
		}
	}

	var contentSize ui.Size
	if index := t.selectedIndex(); index >= 0 && t.items[index].Content != nil {
		remaining := contentConstraints
		remaining.Max.Height = max(0, remaining.Max.Height-tabBarHeight)
		remaining.Min.Height = max(0, remaining.Min.Height-tabBarHeight)
		contentSize, err = t.items[index].Content.Layout(t.childContext(context), remaining)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout tab content %q: %w", t.items[index].ID, err)
		}
		contentSize = contentSize.Constrain(remaining)
	}
	viewport := ui.Size{
		Width:  max(tabBarWidth, contentSize.Width),
		Height: tabBarHeight + contentSize.Height,
	}.Constrain(contentConstraints)
	size := style.outerSize(viewport).Constrain(constraints)
	insets := style.layoutInsets()
	t.width = max(0, size.Width-insets.Horizontal())
	t.height = max(0, size.Height-insets.Vertical())
	t.contentRect = ui.Rect{
		X:      0,
		Y:      tabBarHeight,
		Width:  max(0, t.width),
		Height: max(0, t.height-tabBarHeight),
	}
	t.contentSize = contentSize
	t.style, t.tabColors = style, tabColors
	t.tabRects, t.tabTextSizes, t.tabBarHeight, t.fittedTabs = tabRects, tabTextSizes, tabBarHeight, fitted
	return size, nil
}

// layoutTabBar wraps whole tab rectangles into the available content width.
func layoutTabBar(rects []ui.Rect, maxWidth, padding float32) (width, height float32) {
	var rowX float32
	var rowY float32
	var rowHeight float32
	for i, rect := range rects {
		if rowX > 0 && rowX+rect.Width > maxWidth {
			rowX = 0
			rowY += rowHeight
			rowHeight = 0
		}
		rect.X = rowX
		rect.Y += rowY
		rects[i] = rect
		rowX += rect.Width
		width = max(width, rowX)
		rowHeight = max(rowHeight, rect.Height)
	}
	if len(rects) > 0 {
		height = rowY + rowHeight + padding
	}
	return width, height
}

// Paint emits the tab bar and selected panel within the cached content clip.
func (t *Tabs) Paint(context *ui.PaintContext) {
	contentContext := context.Child(t.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: t.width, Height: t.height})
	t.style.paintBackground(contentContext, ui.Rect{Width: t.width, Height: t.height})
	selected := t.selectedIndex()
	for i, item := range t.items {
		rect := t.tabRects[i]
		tabContext := contentContext.Child(ui.Point{X: rect.X, Y: rect.Y})
		t.tabColors.paintSelectableFill(tabContext, ui.Rect{Width: rect.Width, Height: rect.Height}, t.style, i == selected)
		if t.fittedTabs != nil {
			t.fittedTabs[i].Paint(tabContext, textcell.SnapWindow, i == selected)
			contentContext.Append(tabContext.Commands())
			continue
		}
		textContext := tabContext.Child(ui.Point{X: t.style.Padding, Y: t.style.Padding})
		textContext.Add(ui.PaintCommand{
			Type:     ui.PaintText,
			Rect:     ui.Rect{Width: t.tabTextSizes[i].Width, Height: t.tabTextSizes[i].Height},
			Color:    t.tabColors.textColor(t.style.TextColor),
			Text:     item.Label,
			FontPath: t.style.FontPath,
			FontSize: t.style.FontSize,
		})
		tabContext.Append(textContext.Commands())
		contentContext.Append(tabContext.Commands())
	}
	if selected >= 0 && t.items[selected].Content != nil {
		panelContext := contentContext.Child(ui.Point{X: t.contentRect.X, Y: t.contentRect.Y})
		panelContext.SetClip(ui.Rect{Width: t.contentRect.Width, Height: t.contentRect.Height})
		t.items[selected].Content.Paint(panelContext)
		contentContext.Append(panelContext.Commands())
	}
	context.Append(contentContext.Commands())
}

func (t *Tabs) selectTab(index int) {
	if index < 0 || index >= len(t.items) {
		return
	}
	t.state.Select(t.items[index].ID)
	if t.onSelect != nil {
		t.onSelect(t.items[index].ID)
	}
}

func (t *Tabs) panelAt(point ui.Point) (ui.Element, ui.Point) {
	if i := t.selectedIndex(); i >= 0 && t.contentRect.Contains(point) {
		return t.items[i].Content, ui.Point{X: point.X - t.contentRect.X, Y: point.Y - t.contentRect.Y}
	}
	return nil, ui.Point{}
}

func (t *Tabs) tabAt(point ui.Point) int {
	for i, rect := range t.tabRects {
		if rect.Contains(point) {
			return i
		}
	}
	return -1
}

// HandleEvent routes pointer input to the selected panel and supports tab
// selection through pointer and arrow-key events.
func (t *Tabs) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != t.id || t.state == nil {
		return false
	}
	if event.Type == ui.EventPointerMove || event.Type == ui.EventPointerDown || event.Type == ui.EventPointerUp || event.Type == ui.EventMouseWheel {
		if content, local := t.panelAt(t.style.contentPoint(event.Pointer)); content != nil {
			event.Pointer = local
			event.Target = content.ID()
			// Let an editor keep its composition. Focus the tab only if
			// the enabled panel declines the press.
			handled := context.HandleEvent(content, event)
			if !handled && event.Type == ui.EventPointerDown && !context.IsDisabled(content) {
				_ = context.Focus(t.id)
			}
			return handled
		}
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(t.id) == nil
	case ui.EventPointerUp:
		if !context.CanActivatePointerRelease(t.id) {
			return false
		}
		if i := t.tabAt(t.style.contentPoint(event.Pointer)); i >= 0 {
			t.selectTab(i)
			return true
		}
	case ui.EventKeyDown:
		if event.Key != "ArrowLeft" && event.Key != "ArrowRight" || len(t.items) == 0 {
			return false
		}
		current := t.selectedIndex()
		if event.Key == "ArrowLeft" {
			current = (current - 1 + len(t.items)) % len(t.items)
		} else {
			current = (current + 1) % len(t.items)
		}
		t.selectTab(current)
		return true
	}
	return false
}
