package ui

import (
	"errors"
	"fmt"
	"slices"

	"github.com/metalgrid/weld/internal/viewport"
)

// GridCell places an element in a grid. Row and Column are zero-based track
// indices; RowSpan and ColumnSpan count tracks and default to one when zero.
// Layout reports invalid positions, spans, or a nil Element as errors.
type GridCell struct {
	Element    Element
	Row        int
	Column     int
	RowSpan    int
	ColumnSpan int
}

// Grid lays out cells in equal or content-sized tracks.
type Grid struct {
	localViewport
	id         ID
	rows       int
	columns    int
	cells      []GridCell
	children   []Element
	childRects []Rect
	fill       bool
}

// NewGrid creates a grid with explicit cell placement. Rows and columns must
// be positive; Layout validates the grid. By default equal-sized tracks fill
// the available maximum size. Call FitContent to size tracks to their contents.
// Zero row and column spans default to one.
func NewGrid(id ID, rows, columns int, cells ...GridCell) *Grid {
	cells = slices.Clone(cells)
	children := make([]Element, len(cells))
	for i := range cells {
		if cells[i].RowSpan == 0 {
			cells[i].RowSpan = 1
		}
		if cells[i].ColumnSpan == 0 {
			cells[i].ColumnSpan = 1
		}
		children[i] = cells[i].Element
	}
	g := &Grid{
		id:         id,
		rows:       rows,
		columns:    columns,
		cells:      cells,
		children:   children,
		childRects: make([]Rect, len(cells)),
		fill:       true,
	}
	viewport.Bind(&g.localViewport, g.revealChild, nil)
	viewport.BindHit(&g.localViewport, g.childAt)
	return g
}

// ID returns the stable grid identifier.
func (g *Grid) ID() ID {
	return g.id
}

// InputChildren visits the grid's children in cell declaration order.
func (g *Grid) InputChildren(yield func(Element, bool) bool) {
	for _, child := range g.children {
		if !yield(child, true) {
			return
		}
	}
}

// FitContent sizes grid tracks to their content.
func (g *Grid) FitContent() *Grid {
	g.fill = false
	return g
}

// Layout computes cell rectangles.
func (g *Grid) Layout(context *LayoutContext, constraints Constraints) (Size, error) {
	if err := g.validate(); err != nil {
		return Size{}, err
	}
	if g.fill {
		return g.layoutFill(context, constraints)
	}
	return g.layoutContent(context, constraints)
}

func (g *Grid) layoutFill(context *LayoutContext, constraints Constraints) (Size, error) {
	trackWidth := constraints.Max.Width / float32(g.columns)
	trackHeight := constraints.Max.Height / float32(g.rows)
	for i, cell := range g.cells {
		cellSize := Size{
			Width:  trackWidth * float32(cell.ColumnSpan),
			Height: trackHeight * float32(cell.RowSpan),
		}
		cellConstraints := Constraints{Min: cellSize, Max: cellSize}
		if _, err := cell.Element.Layout(g.childContext(context), cellConstraints); err != nil {
			return Size{}, fmt.Errorf("ui: layout grid cell %d: %w", i, err)
		}
		g.childRects[i] = Rect{
			X:      float32(cell.Column) * trackWidth,
			Y:      float32(cell.Row) * trackHeight,
			Width:  cellSize.Width,
			Height: cellSize.Height,
		}
	}
	size := Size{
		Width:  trackWidth * float32(g.columns),
		Height: trackHeight * float32(g.rows),
	}
	return size.Constrain(constraints), nil
}

func (g *Grid) layoutContent(context *LayoutContext, constraints Constraints) (Size, error) {
	columnWidths := make([]float32, g.columns)
	rowHeights := make([]float32, g.rows)
	for i, cell := range g.cells {
		probe := g.childContext(context)
		viewport.Probe(probe)
		size, err := cell.Element.Layout(probe, Constraints{Max: constraints.Max})
		if err != nil {
			return Size{}, fmt.Errorf("ui: layout grid cell %d: %w", i, err)
		}
		g.expandTrack(columnWidths, cell.Column, cell.ColumnSpan, size.Width)
		g.expandTrack(rowHeights, cell.Row, cell.RowSpan, size.Height)
	}
	g.fitTracks(columnWidths, constraints.Max.Width)
	g.fitTracks(rowHeights, constraints.Max.Height)

	columnOffsets := make([]float32, g.columns+1)
	rowOffsets := make([]float32, g.rows+1)
	for i := 1; i <= g.columns; i++ {
		columnOffsets[i] = columnOffsets[i-1] + columnWidths[i-1]
	}
	for i := 1; i <= g.rows; i++ {
		rowOffsets[i] = rowOffsets[i-1] + rowHeights[i-1]
	}
	size := Size{Width: columnOffsets[g.columns], Height: rowOffsets[g.rows]}
	if context != nil && viewport.Probing(context) {
		return size.Constrain(constraints), nil
	}
	for i, cell := range g.cells {
		cellConstraints := Constraints{Max: Size{
			Width:  columnOffsets[cell.Column+cell.ColumnSpan] - columnOffsets[cell.Column],
			Height: rowOffsets[cell.Row+cell.RowSpan] - rowOffsets[cell.Row],
		}}
		size, err := cell.Element.Layout(g.childContext(context), cellConstraints)
		if err != nil {
			return Size{}, fmt.Errorf("ui: layout grid cell %d: %w", i, err)
		}
		size = size.Constrain(cellConstraints)
		g.childRects[i] = Rect{
			X:      columnOffsets[cell.Column],
			Y:      rowOffsets[cell.Row],
			Width:  size.Width,
			Height: size.Height,
		}
	}
	return size.Constrain(constraints), nil
}

func (g *Grid) expandTrack(tracks []float32, start, span int, required float32) {
	var current float32
	for i := start; i < start+span; i++ {
		current += tracks[i]
	}
	if required <= current {
		return
	}
	extra := (required - current) / float32(span)
	for i := start; i < start+span; i++ {
		tracks[i] += extra
	}
}

func (g *Grid) fitTracks(tracks []float32, maximum float32) {
	maximum = max(0, maximum)
	var total float32
	for _, track := range tracks {
		total += track
	}
	if total <= maximum || total <= 0 {
		return
	}
	scale := maximum / total
	for i := range tracks {
		tracks[i] *= scale
	}
}

func (g *Grid) validate() error {
	var errs []error
	if g.rows <= 0 {
		errs = append(errs, errors.New("ui: grid rows must be positive"))
	}
	if g.columns <= 0 {
		errs = append(errs, errors.New("ui: grid columns must be positive"))
	}
	for i, cell := range g.cells {
		if cell.Element == nil {
			errs = append(errs, fmt.Errorf("ui: grid cell %d has a nil element", i))
		}
		if cell.Row < 0 || cell.Row >= g.rows {
			errs = append(errs, fmt.Errorf("ui: grid cell %d has an invalid row", i))
		}
		if cell.Column < 0 || cell.Column >= g.columns {
			errs = append(errs, fmt.Errorf("ui: grid cell %d has an invalid column", i))
		}
		if cell.RowSpan <= 0 || cell.Row+cell.RowSpan > g.rows {
			errs = append(errs, fmt.Errorf("ui: grid cell %d has an invalid row span", i))
		}
		if cell.ColumnSpan <= 0 || cell.Column+cell.ColumnSpan > g.columns {
			errs = append(errs, fmt.Errorf("ui: grid cell %d has an invalid column span", i))
		}
	}
	return errors.Join(errs...)
}

func (g *Grid) childContext(parent *LayoutContext) *LayoutContext {
	if parent == nil {
		parent = &LayoutContext{}
	}
	child := *parent
	child.Children = g.children
	return &child
}

// Paint paints cells in their recorded order.
func (g *Grid) Paint(context *PaintContext) {
	for i, cell := range g.cells {
		rect := g.childRects[i]
		childContext := context.Child(Point{X: rect.X, Y: rect.Y})
		cell.Element.Paint(childContext)
		context.Append(childContext.commands)
	}
}

// HandleEvent forwards an event to the matching cell.
func (g *Grid) HandleEvent(context *EventContext, event Event) bool {
	if event.Target == g.id && (event.Type == EventPointerMove || event.Type == EventPointerDown || event.Type == EventPointerUp || event.Type == EventMouseWheel) {
		if child, local := g.childAt(event.Pointer); child != nil {
			event.Pointer, event.Target = local, child.ID()
			return context.handleEvent(child, event)
		}
		return false
	}
	for _, cell := range g.cells {
		if cell.Element.ID() == event.Target {
			return context.handleEvent(cell.Element, event)
		}
	}
	return false
}
