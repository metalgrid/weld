package widget

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

// DataTable displays construction-time columns and rows. It has no selection
// or scrolling state; callers provide a new element for a different data set.
type DataTable struct {
	styleMetadata
	dataTableLayout
	id      ui.ID
	columns []string
	rows    [][]string
}

type dataTableLayout struct {
	style        Style
	headerColors partColors
	cellColors   partColors
	width        float32
	height       float32
	columnWidths []float32
	rowHeights   []float32
	headerHeight float32
	headerSizes  []ui.Size
	cellSizes    [][]ui.Size
	headerFit    []textcell.Caption
	cellFit      [][]textcell.Caption
}

// NewDataTable creates a display-only table. Column and row slices are copied,
// including each row, so later caller mutations do not change the table.
func NewDataTable(id ui.ID, columns []string, rows [][]string, style Style) *DataTable {
	return &DataTable{
		id:              id,
		columns:         slices.Clone(columns),
		rows:            cloneDataTableRows(rows),
		dataTableLayout: dataTableLayout{style: style},
		typeName:        "data-table",
		defaultStyle:    style,
	}
}

func cloneDataTableRows(rows [][]string) [][]string {
	cloned := make([][]string, len(rows))
	for i := range rows {
		cloned[i] = slices.Clone(rows[i])
	}
	return cloned
}

// Columns returns a copy of the table schema.
func (t *DataTable) Columns() []string {
	if t == nil {
		return nil
	}
	return slices.Clone(t.columns)
}

// Rows returns a deep copy of the table data.
func (t *DataTable) Rows() [][]string {
	if t == nil {
		return nil
	}
	return cloneDataTableRows(t.rows)
}

// ID provides the stable routing key used for event targets and focus.
func (t *DataTable) ID() ui.ID {
	return t.id
}

// Layout validates the schema and dimensions, measures all cells, and caches
// the sizes needed to paint within the resulting content clip. A table with
// columns includes outer padding on all four sides as well as cell padding
// in its natural size.
func (t *DataTable) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return t.layout(context, constraints, nil)
}

// LayoutResolved lays out the data table with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (t *DataTable) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return t.layout(context, constraints, &style)
}

func (t *DataTable) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if err := t.validateConstraints(constraints); err != nil {
		return ui.Size{}, err
	}
	// Stage paint data so a failed measurement or fit leaves it unchanged.
	next := DataTable{id: t.id, columns: t.columns, rows: t.rows}
	var binding presentation.Binding
	if resolved == nil {
		var err error
		binding, err = t.resolveStyleWithParts(context, t, &next.style)
		if err != nil {
			return ui.Size{}, err
		}
		if err := next.validateStyle(); err != nil {
			return ui.Size{}, err
		}
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		next.style = style
	}
	if err := t.validateSchema(); err != nil {
		return ui.Size{}, err
	}
	if err := next.measure(context); err != nil {
		return ui.Size{}, err
	}

	contentSize := next.contentSize()
	if err := next.validateContentSize(contentSize); err != nil {
		return ui.Size{}, err
	}
	contentConstraints := next.style.contentConstraints(constraints)
	contentSize = contentSize.Constrain(contentConstraints)
	size := next.style.outerSize(contentSize).Constrain(constraints)
	insets := next.style.layoutInsets()
	next.width = max(0, size.Width-insets.Horizontal())
	next.height = max(0, size.Height-insets.Vertical())
	header, _ := binding.PartSlots("header")
	cell, _ := binding.PartSlots("cell")
	next.headerColors = partColorsFromSlots(header)
	next.cellColors = partColorsFromSlots(cell)
	if err := next.fitCaptions(context, header, cell); err != nil {
		return ui.Size{}, err
	}
	t.dataTableLayout = next.dataTableLayout
	return size, nil
}

func (t *DataTable) validateConstraints(constraints ui.Constraints) error {
	var errs []error
	dimensions := []struct {
		name  string
		value float32
	}{
		{name: "minimum width", value: constraints.Min.Width},
		{name: "minimum height", value: constraints.Min.Height},
		{name: "maximum width", value: constraints.Max.Width},
		{name: "maximum height", value: constraints.Max.Height},
	}
	valid := true
	for _, dimension := range dimensions {
		if math.IsNaN(float64(dimension.value)) || math.IsInf(float64(dimension.value), 0) {
			errs = append(errs, fmt.Errorf("widget: data table %s must be finite", dimension.name))
			valid = false
			continue
		}
		if dimension.value < 0 {
			errs = append(errs, fmt.Errorf("widget: data table %s must not be negative", dimension.name))
			valid = false
		}
	}
	if valid && (constraints.Min.Width > constraints.Max.Width || constraints.Min.Height > constraints.Max.Height) {
		errs = append(errs, errors.New("widget: data table minimum dimensions must not exceed maximum dimensions"))
	}
	return errors.Join(errs...)
}

func (t *DataTable) validateStyle() error {
	var errs []error
	if err := t.style.validate(); err != nil {
		errs = append(errs, err)
	}
	dimensions := []struct {
		name  string
		value float32
	}{
		{name: "font size", value: t.style.FontSize},
		{name: "padding", value: t.style.Padding},
		{name: "indicator size", value: t.style.IndicatorSize},
		{name: "item gap", value: t.style.ItemGap},
		{name: "margin top", value: t.style.Margin.Top},
		{name: "margin right", value: t.style.Margin.Right},
		{name: "margin bottom", value: t.style.Margin.Bottom},
		{name: "margin left", value: t.style.Margin.Left},
	}
	for _, dimension := range dimensions {
		if math.IsNaN(float64(dimension.value)) || math.IsInf(float64(dimension.value), 0) {
			errs = append(errs, fmt.Errorf("widget: data table style %s must be finite", dimension.name))
		}
	}
	return errors.Join(errs...)
}

func (t *DataTable) validateSchema() error {
	for i, row := range t.rows {
		if len(row) > len(t.columns) {
			return fmt.Errorf("widget: data table row %d has %d cells; schema has %d columns", i, len(row), len(t.columns))
		}
	}
	return nil
}

func (t *DataTable) measure(context *ui.LayoutContext) error {
	t.columnWidths = make([]float32, len(t.columns))
	t.rowHeights = make([]float32, len(t.rows))
	t.headerSizes = make([]ui.Size, len(t.columns))
	t.cellSizes = make([][]ui.Size, len(t.rows))
	minimumColumnWidth := t.style.IndicatorSize + 2*t.style.Padding
	defaultRowHeight := t.style.FontSize*1.2 + 2*t.style.Padding
	t.headerHeight = defaultRowHeight

	for i, column := range t.columns {
		size, err := context.MeasureText(column, t.style.FontPath, t.style.FontSize)
		if err != nil {
			return fmt.Errorf("widget: measure data table %q header %d: %w", t.id, i, err)
		}
		t.headerSizes[i] = size
		t.headerHeight = max(t.headerHeight, size.Height+2*t.style.Padding)
		t.columnWidths[i] = max(minimumColumnWidth, size.Width+2*t.style.Padding)
	}
	for i, row := range t.rows {
		t.cellSizes[i] = make([]ui.Size, len(row))
		rowHeight := defaultRowHeight
		for j, cell := range row {
			size, err := context.MeasureText(cell, t.style.FontPath, t.style.FontSize)
			if err != nil {
				return fmt.Errorf("widget: measure data table %q row %d cell %d: %w", t.id, i, j, err)
			}
			t.cellSizes[i][j] = size
			t.columnWidths[j] = max(t.columnWidths[j], size.Width+2*t.style.Padding)
			rowHeight = max(rowHeight, size.Height+2*t.style.Padding)
		}
		t.rowHeights[i] = rowHeight
	}
	return nil
}

func (t *DataTable) contentSize() ui.Size {
	size := ui.Size{Height: t.headerHeight}
	for _, width := range t.columnWidths {
		size.Width += width
	}
	for _, height := range t.rowHeights {
		size.Height += height
	}
	if len(t.columns) > 0 {
		size.Width += 2 * t.style.Padding
		size.Height += 2 * t.style.Padding
	}
	return size
}

func (t *DataTable) validateContentSize(size ui.Size) error {
	if math.IsNaN(float64(size.Width)) || math.IsInf(float64(size.Width), 0) ||
		math.IsNaN(float64(size.Height)) || math.IsInf(float64(size.Height), 0) {
		return errors.New("widget: data table content dimensions must be finite")
	}
	if size.Width < 0 || size.Height < 0 {
		return errors.New("widget: data table content dimensions must not be negative")
	}
	return nil
}

func (t *DataTable) fitCaptions(context *ui.LayoutContext, header, cell presentation.Slots) error {
	_, fitHeader := header.Alignment("justify-content")
	_, fitCells := cell.Alignment("justify-content")
	if !fitHeader && !fitCells {
		return nil
	}
	padding := uniformPadding(t.style.Padding)
	if fitHeader {
		style := textcell.NewCaptionStyle(header, padding, textcell.Left)
		fitted, err := t.fitRow(context, 0, t.headerHeight, t.columns, t.headerSizes, style, t.headerColors)
		if err != nil {
			return fmt.Errorf("widget: fit data table %q header: %w", t.id, err)
		}
		t.headerFit = fitted
	}
	if fitCells {
		style := textcell.NewCaptionStyle(cell, padding, textcell.Left)
		t.cellFit = make([][]textcell.Caption, len(t.rows))
		y := t.headerHeight
		for i, row := range t.rows {
			fitted, err := t.fitRow(context, y, t.rowHeights[i], row, t.cellSizes[i], style, t.cellColors)
			if err != nil {
				return fmt.Errorf("widget: fit data table %q row %d: %w", t.id, i, err)
			}
			t.cellFit[i] = fitted
			y += t.rowHeights[i]
		}
	}
	return nil
}

func (t *DataTable) fitRow(context *ui.LayoutContext, y, height float32, texts []string, sizes []ui.Size, style textcell.CaptionStyle, colors partColors) ([]textcell.Caption, error) {
	fitted := make([]textcell.Caption, len(texts))
	run := textcell.Run{Font: t.style.FontPath, FontSize: t.style.FontSize, Color: colors.textColor(t.style.TextColor)}
	x := float32(0)
	for i, text := range texts {
		width := t.columnWidths[i]
		if sizes[i].Width > 0 && sizes[i].Height > 0 {
			run.Text = text
			caption := style.Place(ui.Rect{X: x, Y: y, Width: width, Height: height}, run)
			if err := caption.Fit(textfit.Measurer(context.MeasureText), &sizes[i]); err != nil {
				return nil, fmt.Errorf("cell %d: %w", i, err)
			}
			fitted[i] = caption
		}
		x += width
	}
	return fitted, nil
}

// Paint emits the table background and clipped text cells. Missing cells in
// ragged rows and cells beyond the current clip produce no paint commands.
func (t *DataTable) Paint(context *ui.PaintContext) {
	if context == nil || t.width <= 0 || t.height <= 0 {
		return
	}
	contentContext := context.Child(t.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: t.width, Height: t.height})
	t.style.paintBackground(contentContext, ui.Rect{Width: t.width, Height: t.height})

	padding, viewport := t.style.Padding, t.tableViewport()
	if viewport.Width > 0 && viewport.Height > 0 {
		tableContext := contentContext.Child(ui.Point{X: padding, Y: padding})
		tableContext.SetClip(ui.Rect{Width: viewport.Width, Height: viewport.Height})
		y := float32(0)
		t.paintRow(tableContext, y, t.headerHeight, t.columns, t.headerSizes, viewport, t.headerColors, t.headerFit)
		y += t.headerHeight
		for i := range t.rows {
			if y >= viewport.Height {
				break
			}
			var fitted []textcell.Caption
			if t.cellFit != nil {
				fitted = t.cellFit[i]
			}
			t.paintRow(tableContext, y, t.rowHeights[i], t.rows[i], t.cellSizes[i], viewport, t.cellColors, fitted)
			y += t.rowHeights[i]
		}
		contentContext.Append(tableContext.Commands())
	}
	context.Append(contentContext.Commands())
}

func (t *DataTable) tableViewport() ui.Size {
	padding := t.style.Padding
	return ui.Size{Width: max(0, t.width-2*padding), Height: max(0, t.height-2*padding)}
}

func (t *DataTable) tablePartAt(point ui.Point) string {
	padding, viewport := t.style.Padding, t.tableViewport()
	if !(ui.Rect{X: padding, Y: padding, Width: viewport.Width, Height: viewport.Height}).Contains(point) {
		return ""
	}
	x := point.X - padding
	for _, width := range t.columnWidths {
		if x < width {
			y := point.Y - padding
			if y < t.headerHeight {
				return "header"
			}
			y -= t.headerHeight
			for _, height := range t.rowHeights {
				if y < height {
					return "cell"
				}
				y -= height
			}
			return ""
		}
		x -= width
	}
	return ""
}

func (t *DataTable) paintRow(context *ui.PaintContext, y, rowHeight float32, texts []string, sizes []ui.Size, viewport ui.Size, colors partColors, fitted []textcell.Caption) {
	if rowHeight <= 0 || y >= viewport.Height {
		return
	}
	x := float32(0)
	for column, columnWidth := range t.columnWidths {
		if x >= viewport.Width {
			break
		}
		if columnWidth > 0 && column < len(sizes) && column < len(texts) {
			if colors.hasFill && colors.fill.A != 0 {
				context.Add(ui.PaintCommand{
					Type: ui.PaintRect, Rect: ui.Rect{X: x, Y: y, Width: columnWidth, Height: rowHeight},
					Color: colors.fill,
				})
			}
			if fitted != nil {
				fitted[column].Paint(context, textcell.SnapWindow)
			} else if textSize := sizes[column]; textSize.Width > 0 && textSize.Height > 0 {
				cellContext := context.Child(ui.Point{
					X: x + t.style.Padding,
					Y: y + t.style.Padding,
				})
				cellContext.SetClip(ui.Rect{
					Width:  max(0, columnWidth-2*t.style.Padding),
					Height: max(0, rowHeight-2*t.style.Padding),
				})
				cellContext.Add(ui.PaintCommand{
					Type:     ui.PaintText,
					Rect:     ui.Rect{Width: textSize.Width, Height: textSize.Height},
					Color:    colors.textColor(t.style.TextColor),
					Text:     texts[column],
					FontPath: t.style.FontPath,
					FontSize: t.style.FontSize,
				})
				context.Append(cellContext.Commands())
			}
		}
		x += columnWidth
	}
}

// HandleEvent ignores all input because a data table is display-only.
func (t *DataTable) HandleEvent(*ui.EventContext, ui.Event) bool {
	return false
}
