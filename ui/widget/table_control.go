package widget

import (
	"errors"
	"fmt"
	"slices"

	"github.com/metalgrid/weld/internal/tablesem"
	"github.com/metalgrid/weld/ui"
)

// TableColumn describes one model column in display order. Width and
// MinWidth are logical pixels. Zero uses 144 and 48 respectively.
type TableColumn struct {
	ID                 ui.ID
	Title              string
	Width, MinWidth    float32
	Sortable, Editable bool
}

// TableCell identifies a cell by stable keys. An empty Column selects a row.
// The zero value represents no selection.
type TableCell struct{ Row, Column ui.ID }

// TableOptions supplies optional UI-thread callbacks. Call Refresh after
// changing the model in OnSort. Commit must update the model only on success.
type TableOptions struct {
	RowEnabled        func(ui.ID) bool
	OnSelect          func(TableCell)
	OnSort            func(column ui.ID, descending bool)
	OnResize          func(column ui.ID, width float32)
	Commit            func(TableCell, string) error
	AccessibilityName string
}

type localTableAccess = tablesem.Slot

// Table is a single keyboard target with virtual rows and a fixed header.
type Table struct {
	styleMetadata
	localTableAccess
	selectedRow int
	committing  bool
	id          ui.ID
	columns     []TableColumn
	options     TableOptions
	rows        virtualRows
	selected    TableCell
	inset       float64
	frame       tableFrame
	edit        *tableEdit
	sortColumn  ui.ID
	descending  bool
	x           float32
	ready       bool
	pressed     TableCell
	drag        *tableDrag
}

// NewTable copies the column definitions. The application owns the model.
func NewTable(id ui.ID, columns []TableColumn, model RowModel, style Style, options TableOptions) *Table {
	t := &Table{id: id, columns: slices.Clone(columns), options: options, rows: virtualRows{model: model}, typeName: "data-table", defaultStyle: style}
	if options.AccessibilityName != "" {
		tablesem.Bind(&t.localTableAccess, t.selectionInfo)
	}
	for i := range t.columns {
		c := &t.columns[i]
		if c.MinWidth == 0 {
			c.MinWidth = 48
		}
		if c.Width == 0 {
			c.Width = max(144, c.MinWidth)
		}
	}
	return t
}

func (t *Table) selectionInfo() (string, int, int) {
	if !t.ready || t.selected.Row == "" {
		return t.options.AccessibilityName, 0, 0
	}
	return t.options.AccessibilityName, t.selectedRow + 1, t.column(t.selected.Column) + 1
}

// ID returns the routing key for the table and its inline editor.
func (t *Table) ID() ui.ID { return t.id }

// TabStop gives the whole table one place in keyboard traversal.
func (*Table) TabStop() bool { return true }

// IntrinsicSize leaves allocation to the parent.
func (*Table) IntrinsicSize(*ui.LayoutContext) (ui.Size, error) { return ui.Size{}, nil }

func (t *Table) column(id ui.ID) int {
	return slices.IndexFunc(t.columns, func(c TableColumn) bool { return c.ID == id })
}

func (t *Table) enabled(id ui.ID) bool {
	return t.options.RowEnabled == nil || t.options.RowEnabled(id)
}

func (t *Table) prepare() error {
	if !t.ready {
		return t.Refresh()
	}
	return nil
}

// Refresh cancels any draft and reconciles the selection and top row by ID.
// Call it after changing the data, order or enabled rows.
func (t *Table) Refresh() error {
	t.cancelGestures()
	t.CancelEdit()
	t.ready = false
	if len(t.columns) == 0 {
		return errors.New("widget: table needs columns")
	}
	seen := make(map[ui.ID]bool, len(t.columns))
	var width float32
	for _, c := range t.columns {
		width += c.Width
		if c.ID == "" || seen[c.ID] || !finiteDimension(width) || !finiteDimension(c.MinWidth) || c.MinWidth <= 0 || c.Width < c.MinWidth {
			return fmt.Errorf("widget: invalid table column %q", c.ID)
		}
		seen[c.ID] = true
	}
	rows := t.rows
	if err := rows.refresh(); err != nil {
		return err
	}
	h, page := t.frame.height, t.frame.body.Height
	inset, err := rows.position(rows.first, t.inset, h, page)
	if err != nil {
		return err
	}
	if rows.selected == "" || !t.enabled(rows.selected) {
		rows.selected = ""
		t.selected = TableCell{}
	} else {
		index, err := rows.index(rows.selected)
		if err != nil {
			return err
		}
		t.selectedRow = index
	}
	t.rows, t.inset, t.ready = rows, inset, true
	t.frame = tableFrame{virtualFrame: virtualFrame{height: h, body: ui.Rect{Width: t.frame.body.Width, Height: page}, maximum: max(0, float64(rows.count)*float64(h)-float64(page))}}
	return nil
}

func (t *Table) cellText(cell TableCell) (string, error) {
	if err := t.prepare(); err != nil {
		return "", err
	}
	i, err := t.rows.index(cell.Row)
	if err != nil {
		return "", err
	}
	col := t.column(cell.Column)
	if col < 0 {
		return "", errors.New("widget: unavailable table cell")
	}
	if !t.enabled(cell.Row) {
		return "", errors.New("widget: table row is disabled")
	}
	return t.rows.model.CellText(i, col), nil
}

// Selected returns the current cell, whole row or zero value.
func (t *Table) Selected() TableCell { return t.selected }

// Select selects and reveals a cell or row without calling OnSelect.
// An invalid target leaves the current selection unchanged.
func (t *Table) Select(cell TableCell) error {
	if err := t.prepare(); err != nil {
		return err
	}
	if cell != (TableCell{}) {
		i, err := t.rows.index(cell.Row)
		if err != nil {
			return err
		}
		col := t.column(cell.Column)
		if !t.enabled(cell.Row) || cell.Column != "" && col < 0 {
			return errors.New("widget: unavailable table selection")
		}
		if err = t.reveal(i, col); err != nil {
			return err
		}
		t.selectedRow = i
	}
	t.CancelEdit()
	t.cancelGestures()
	cell.Row = ownRowID(cell.Row)
	cell.Column = ownRowID(cell.Column)
	t.rows.selected, t.selected = cell.Row, cell
	return nil
}

func (t *Table) reveal(i, col int) error {
	h, page := float64(t.frame.height), float64(t.frame.body.Height)
	top := float64(i-t.rows.first)*h - t.inset
	if page <= 0 {
		id, err := t.rows.id(i)
		if err != nil {
			return err
		}
		t.rows.first, t.rows.anchor, t.inset = i, id, 0
	} else if top < 0 || top+h > page {
		delta := 0.0
		if top >= 0 {
			delta = min(0, h-page)
		}
		inset, err := t.rows.position(i, delta, t.frame.height, t.frame.body.Height)
		if err != nil {
			return err
		}
		t.inset = inset
	}
	if col >= 0 {
		var left float32
		for _, c := range t.columns[:col] {
			left += c.Width
		}
		t.x = min(left, max(t.x, left+t.columns[col].Width-t.frame.body.Width))
	}
	return nil
}

// ScrollTo places the requested row at the top, subject to the page limit.
func (t *Table) ScrollTo(id ui.ID) error {
	if err := t.prepare(); err != nil {
		return err
	}
	i, err := t.rows.index(id)
	if err != nil {
		return err
	}
	t.CancelEdit()
	t.cancelGestures()
	t.rows.first, t.rows.anchor, t.inset = i, ownRowID(id), 0
	return nil
}

// ColumnWidth returns the current width or zero for an unknown column.
func (t *Table) ColumnWidth(id ui.ID) float32 {
	if i := t.column(id); i >= 0 {
		return t.columns[i].Width
	}
	return 0
}

// SetColumnWidth changes a column without calling OnResize.
func (t *Table) SetColumnWidth(id ui.ID, width float32) error {
	i := t.column(id)
	if i < 0 || !finiteDimension(width) || width < t.columns[i].MinWidth {
		return errors.New("widget: invalid table column width")
	}
	var total float32
	for j, c := range t.columns {
		if j == i {
			total += width
		} else {
			total += c.Width
		}
	}
	if !finiteDimension(total) {
		return errors.New("widget: table width overflow")
	}
	t.columns[i].Width = width
	return nil
}
