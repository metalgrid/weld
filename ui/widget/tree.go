package widget

import (
	"errors"
	"fmt"
	"strings"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// TreeNode describes one node in a tree.
type TreeNode struct {
	ID       ui.ID
	Label    string
	Children []*TreeNode
}

// TreeState stores expansion, selection, and scroll state.
type TreeState struct {
	expanded map[ui.ID]bool
	selected ui.ID
	ui.ScrollState
}

// NewTreeState creates an empty tree state.
func NewTreeState() *TreeState {
	return &TreeState{expanded: make(map[ui.ID]bool)}
}

// Expanded reports whether a node is expanded.
func (s *TreeState) Expanded(id ui.ID) bool {
	return s != nil && s.expanded[id]
}

// SetExpanded changes whether a node is expanded.
func (s *TreeState) SetExpanded(id ui.ID, expanded bool) {
	if s == nil {
		return
	}
	if s.expanded == nil {
		s.expanded = make(map[ui.ID]bool)
	}
	s.expanded[id] = expanded
}

// Selected returns the selected node identifier.
func (s *TreeState) Selected() ui.ID {
	if s == nil {
		return ""
	}
	return s.selected
}

// Select changes the selected node identifier.
func (s *TreeState) Select(id ui.ID) {
	if s != nil {
		s.selected = id
	}
}

type treeRow struct {
	node  *TreeNode
	depth int
}

type treeTextMeasurement struct {
	label string
	size  ui.Size
	used  bool
}

// Tree is a virtualized element that keeps expansion, selection, and scrolling
// in external state.
type Tree struct {
	styleMetadata
	id             ui.ID
	root           *TreeNode
	state          *TreeState
	style          Style
	rowColors      partColors
	selectedColors partColors
	onSelect       func(ui.ID)
	width          float32
	height         float32
	viewportHeight float32
	rows           []treeRow
	rowRects       []ui.Rect
	rowOffsets     []float32
	textCache      map[ui.ID]*treeTextMeasurement
	visible        []int
}

// NewTree creates a tree with persistent state.
func NewTree(id ui.ID, root *TreeNode, state *TreeState, style Style, onSelect func(ui.ID)) *Tree {
	return &Tree{
		id:           id,
		root:         root,
		state:        state,
		style:        style,
		typeName:     "tree",
		defaultStyle: style,
		onSelect:     onSelect,
	}
}

// ID provides the stable routing key used for event targets and focus.
func (t *Tree) ID() ui.ID {
	return t.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Tree) TabStop() bool { return true }

func (t *Tree) flatten() {
	previousLen := len(t.rows)
	t.rows = t.rows[:0]
	var visit func(*TreeNode, int)
	visit = func(node *TreeNode, depth int) {
		if node == nil {
			return
		}
		t.rows = append(t.rows, treeRow{node: node, depth: depth})
		if t.state.Expanded(node.ID) {
			for _, child := range node.Children {
				visit(child, depth+1)
			}
		}
	}
	visit(t.root, 0)
	if len(t.rows) < previousLen {
		clear(t.rows[len(t.rows):previousLen])
	}
}

func (t *Tree) measureNode(context *ui.LayoutContext, node *TreeNode) (ui.Size, error) {
	id, label := node.ID, node.Label
	cached := t.textCache[id]
	if cached != nil && cached.label == label {
		cached.used = true
		return cached.size, nil
	}
	size, err := context.MeasureText(label, t.style.FontPath, t.style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure tree %q: %w", t.id, err)
	}
	if cached == nil {
		if t.textCache == nil {
			t.textCache = make(map[ui.ID]*treeTextMeasurement)
		}
		cached = new(treeTextMeasurement)
		// Own a compact key and never overwrite it with an equal caller string.
		t.textCache[ui.ID(strings.Clone(string(id)))] = cached
	}
	*cached = treeTextMeasurement{label: strings.Clone(label), size: size, used: true}
	return size, nil
}

func (t *Tree) pruneTextCache() {
	for id, cached := range t.textCache {
		if !cached.used {
			delete(t.textCache, id)
			continue
		}
		cached.used = false
	}
}

// Layout requires tree state and caches measurements and rectangles for rows
// reachable through expanded nodes. Measurement failures are returned to the
// caller.
func (t *Tree) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return t.layout(context, constraints, nil)
}

// LayoutResolved lays out the tree with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (t *Tree) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return t.layout(context, constraints, &style)
}

func (t *Tree) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if t.state == nil {
		return ui.Size{}, errors.New("widget: tree state is required")
	}
	previousStyle := t.style
	var binding presentation.Binding
	if resolved == nil {
		var err error
		binding, err = t.resolveStyleWithParts(t, &t.style)
		if err != nil {
			return ui.Size{}, err
		}
		if err := t.style.validate(); err != nil {
			return ui.Size{}, err
		}
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		t.style = style
	}
	if !previousStyle.equal(t.style) {
		clear(t.textCache)
	}
	t.flatten()
	// Keep only measurements used by this pass, even if a row fails to measure.
	defer t.pruneTextCache()
	t.rowRects = make([]ui.Rect, len(t.rows))
	t.rowOffsets = make([]float32, len(t.rows)+1)
	t.rowOffsets[0] = t.style.Padding
	t.visible = t.visible[:0]
	var width float32
	for i, row := range t.rows {
		textSize, err := t.measureNode(context, row.node)
		if err != nil {
			return ui.Size{}, err
		}
		indent := float32(row.depth) * 16
		if len(row.node.Children) > 0 {
			indent += 16
		}
		rowHeight := textSize.Height + 2*t.style.Padding
		t.rowOffsets[i+1] = t.rowOffsets[i] + rowHeight
		width = max(width, textSize.Width+indent)
	}
	contentWidth := width + 2*t.style.Padding
	contentHeight := t.rowOffsets[len(t.rows)] + t.style.Padding
	contentConstraints := t.style.contentConstraints(constraints)
	viewport := ui.Size{Width: contentWidth, Height: contentHeight}.Constrain(contentConstraints)
	t.width = viewport.Width
	t.height = viewport.Height
	t.viewportHeight = viewport.Height
	t.state.SetContentSize(contentHeight)
	t.state.SetViewportSize(viewport.Height)
	first, last := t.state.VisibleRange(t.rowOffsets)
	for i := first; i < last; i++ {
		t.visible = append(t.visible, i)
		t.rowRects[i] = ui.Rect{
			X:      t.style.Padding,
			Y:      t.rowOffsets[i] - t.state.Offset(),
			Width:  max(0, viewport.Width-2*t.style.Padding),
			Height: t.rowOffsets[i+1] - t.rowOffsets[i],
		}
	}
	t.rowColors = newPartColors(binding, "row")
	t.selectedColors = newPartColors(binding, "selection")
	return t.style.outerSize(viewport).Constrain(constraints), nil
}

// Paint emits the background and visible rows, preserving virtualization by
// excluding rows outside the viewport.
func (t *Tree) Paint(context *ui.PaintContext) {
	contentContext := context.Child(t.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: t.width, Height: t.height})
	t.style.paintBackground(contentContext, ui.Rect{Width: t.width, Height: t.height})
	for _, i := range t.visible {
		row := t.rows[i]
		rect := t.rowRects[i]
		rowContext := contentContext.Child(ui.Point{X: rect.X, Y: rect.Y})
		selected := t.state.Selected() == row.node.ID
		colors := t.rowColors
		if selected {
			colors = colors.withOverrides(t.selectedColors)
		}
		ink := colors.textColor(t.style.TextColor)
		colors.paintSelectableFill(rowContext, ui.Rect{Width: rect.Width, Height: rect.Height}, t.style, selected)
		indent := float32(row.depth) * 16
		if len(row.node.Children) > 0 {
			disclosureContext := rowContext.Child(ui.Point{Y: t.style.Padding})
			mark := ui.Rect{Width: 8, Height: 8}
			if t.selectedColors.hasText {
				// Use solid row ink so the mark stays distinct from either row fill.
				partColors{fill: ink, hasFill: true}.paintFill(disclosureContext, mark, t.style, ui.Color{})
			} else {
				t.style.paintRect(disclosureContext, mark, t.style.SelectionColor)
			}
			rowContext.Append(disclosureContext.Commands())
			indent += 16
		}
		var textSize ui.Size
		if cached := t.textCache[row.node.ID]; cached != nil {
			textSize = cached.size
		}
		textContext := rowContext.Child(ui.Point{X: indent, Y: t.style.Padding})
		textContext.Add(ui.PaintCommand{
			Type:     ui.PaintText,
			Rect:     ui.Rect{Width: textSize.Width, Height: textSize.Height},
			Color:    ink,
			Text:     row.node.Label,
			FontPath: t.style.FontPath,
			FontSize: t.style.FontSize,
		})
		rowContext.Append(textContext.Commands())
		contentContext.Append(rowContext.Commands())
	}
	context.Append(contentContext.Commands())
}

func (t *Tree) ensureVisible(index int) {
	if index < 0 || index >= len(t.rowOffsets)-1 || t.viewportHeight <= 0 {
		return
	}
	top := t.rowOffsets[index]
	bottom := t.rowOffsets[index+1]
	offset := t.state.Offset()
	if top < offset {
		t.state.SetOffset(top)
		return
	}
	if bottom > offset+t.viewportHeight {
		t.state.SetOffset(bottom - t.viewportHeight)
	}
}

func (t *Tree) selectNode(index int) {
	if index < 0 || index >= len(t.rows) {
		return
	}
	t.state.Select(t.rows[index].node.ID)
	t.ensureVisible(index)
	if t.onSelect != nil {
		t.onSelect(t.rows[index].node.ID)
	}
}

func (t *Tree) toggleNode(index int) {
	if index < 0 || index >= len(t.rows) || len(t.rows[index].node.Children) == 0 {
		return
	}
	id := t.rows[index].node.ID
	t.state.SetExpanded(id, !t.state.Expanded(id))
}

// HandleEvent routes pointer, wheel, and keyboard input through the tree's
// external state and ignores events for other targets.
func (t *Tree) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != t.id || t.state == nil {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(t.id) == nil
	case ui.EventPointerUp:
		pointer := event.Pointer
		origin := t.style.contentOrigin()
		pointer.X -= origin.X
		pointer.Y -= origin.Y
		for _, i := range t.visible {
			rect := t.rowRects[i]
			local := pointer
			local.X -= rect.X
			local.Y -= rect.Y
			if (ui.Rect{Width: rect.Width, Height: rect.Height}).Contains(local) {
				if len(t.rows[i].node.Children) > 0 && local.X < 16 {
					t.toggleNode(i)
				} else {
					t.selectNode(i)
				}
				return true
			}
		}
	case ui.EventMouseWheel:
		step := max(20, t.style.FontSize*2)
		t.state.ScrollBy(-event.Wheel.Y * step)
		return true
	case ui.EventKeyDown:
		if event.Key == "PageUp" || event.Key == "PageDown" {
			if event.Key == "PageUp" {
				t.state.ScrollBy(-t.viewportHeight)
			} else {
				t.state.ScrollBy(t.viewportHeight)
			}
			return true
		}
		if len(t.rows) == 0 || (event.Key != "ArrowDown" && event.Key != "ArrowUp" && event.Key != "Enter") {
			return false
		}
		current := -1
		for i, row := range t.rows {
			if row.node.ID == t.state.Selected() {
				current = i
			}
		}
		switch event.Key {
		case "ArrowDown":
			current = (current + 1) % len(t.rows)
		case "ArrowUp":
			current = (current - 1 + len(t.rows)) % len(t.rows)
		case "Enter":
			if current >= 0 && len(t.rows[current].node.Children) > 0 {
				t.toggleNode(current)
			} else if current >= 0 {
				t.selectNode(current)
			}
			return true
		}
		if current >= 0 {
			t.selectNode(current)
		}
		return true
	}
	return false
}
