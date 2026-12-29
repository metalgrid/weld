package widget

import (
	"math"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
)

type tableDrag struct {
	bar    scrollBar
	column ui.ID
	start  float32
	offset float64
}

func (t *Table) cancelGestures() {
	t.drag = nil
	t.pressed = TableCell{}
}

func (t *Table) divider(p ui.Point) int {
	f := &t.frame
	if p.X < 0 || p.X >= f.body.Width || p.Y < 0 || p.Y >= f.body.Y {
		return -1
	}
	for i, start := range f.starts {
		edge := start - f.offsetX + f.widths[i]
		if edge >= 0 && edge <= f.body.Width && math.Abs(float64(edge-p.X)) <= 4 {
			return i
		}
	}
	return -1
}

func (t *Table) barAt(p ui.Point) (scrollBar, bool) {
	if t.frame.bar.track.Contains(p) {
		return t.frame.bar, true
	}
	return t.frame.horizontal, t.frame.horizontal.track.Contains(p)
}

// CursorAt uses the same header dividers and body cells as pointer dispatch.
func (t *Table) CursorAt(local ui.Point) ui.Cursor {
	p := t.frame.style.contentPoint(local)
	if !t.ready || t.state.Disabled || !t.frame.box.Contains(p) {
		return ui.CursorDefault
	}
	if t.divider(p) >= 0 {
		return t.resolveCursor(ui.CursorEWResize, false, "header")
	}
	if bar, ok := t.barAt(p); ok {
		if bar.thumb.Contains(p) {
			return t.resolveCursor(ui.CursorGrab, false, "thumb", "track")
		}
		return t.resolveCursor(ui.CursorPointer, false, "track")
	}
	cell := t.cellAt(p)
	if cell.Row != "" {
		if !t.enabled(cell.Row) {
			return t.resolveCursor(ui.CursorDefault, false, "disabled")
		}
		if t.edit != nil && t.edit.cell == cell {
			return t.resolveCursor(ui.CursorText, false, "editor")
		}
		if t.selected.Row == cell.Row && (t.selected.Column == "" || t.selected.Column == cell.Column) {
			return t.resolveCursor(ui.CursorPointer, false, "selection", "cell")
		}
		return t.resolveCursor(ui.CursorPointer, false, "cell")
	}
	if i := t.column(cell.Column); i >= 0 {
		cursor := ui.CursorDefault
		if t.columns[i].Sortable && t.options.OnSort != nil {
			cursor = ui.CursorPointer
		}
		return t.resolveCursor(cursor, false, "header")
	}
	return t.resolveCursor(ui.CursorDefault, false)
}

func (t *Table) scrollBy(dx, dy float64) bool {
	f := &t.frame
	first, inset, x := t.rows.first, t.inset, t.x
	if dy != 0 && f.body.Height > 0 {
		next, err := t.rows.position(first, inset+dy, f.height, f.body.Height)
		if err != nil {
			return false
		}
		t.inset = next
	}
	if dx != 0 && !math.IsNaN(dx) {
		t.x = min(max(0, f.contentWidth-f.body.Width), max(0, t.x+float32(dx)))
	}
	if first == t.rows.first && inset == t.inset && x == t.x {
		return false
	}
	t.pressed = TableCell{}
	return true
}

func (t *Table) activate(cell TableCell) bool {
	if cell.Row == "" {
		i := t.column(cell.Column)
		if i < 0 || !t.columns[i].Sortable || t.options.OnSort == nil {
			return false
		}
		t.descending = t.sortColumn == cell.Column && !t.descending
		t.sortColumn = cell.Column
		t.options.OnSort(cell.Column, t.descending)
		return true
	}
	if t.Select(cell) != nil {
		return false
	}
	if t.options.OnSelect != nil {
		t.options.OnSelect(t.selected)
	}
	return true
}

func (t *Table) key(ctx *ui.EventContext, key ui.Key) bool {
	mods := editor.Keys(ctx)
	cell := t.selected
	if mods.Ctrl || mods.Other {
		return false
	}
	if mods.Shift {
		if key == "Space" && cell.Row != "" {
			return t.activate(TableCell{Row: cell.Row})
		}
		return false
	}
	if key == "Enter" || key == "F2" {
		if mods.Repeat || cell.Row == "" {
			return false
		}
		if i := t.column(cell.Column); i >= 0 && t.columns[i].Editable && t.options.Commit != nil {
			return t.BeginEdit(cell) == nil
		}
		return key == "Enter" && t.activate(cell)
	}
	count := t.rows.count
	if count == 0 {
		return false
	}
	row := -1
	if cell.Row != "" {
		var err error
		row, err = t.rows.index(cell.Row)
		if err != nil {
			return false
		}
	}
	origin := row
	step := 1
	switch key {
	case "ArrowLeft", "ArrowRight":
		col := t.column(cell.Column)
		if key == "ArrowLeft" {
			col--
		} else {
			col++
		}
		if row < 0 || col < 0 || col >= len(t.columns) {
			return false
		}
		cell.Column = t.columns[col].ID
		return t.activate(cell)
	case "Home":
		row = 0
	case "End":
		row, step = count-1, -1
	case "ArrowUp", "ArrowDown":
		if key == "ArrowUp" {
			step = -1
		}
		if row < 0 {
			row = 0
			if step < 0 {
				row = count - 1
			}
		} else {
			row += step
		}
	case "PageUp", "PageDown":
		if key == "PageUp" {
			step = -1
		}
		distance := max(1, int(t.frame.body.Height/t.frame.height))
		row = min(count-1, max(0, row+step*distance))
	default:
		return false
	}
	if cell.Row == "" {
		cell.Column = t.columns[0].ID
	}
	target := row
	for ; row >= 0 && row < count; row += step {
		id, err := t.rows.id(row)
		if err != nil {
			return false
		}
		if t.enabled(id) {
			cell.Row = id
			return t.activate(cell)
		}
	}
	// A locked page boundary must not strand enabled rows on this page.
	if key == "PageUp" || key == "PageDown" {
		for row = target - step; row >= 0 && row < count && (row-origin)*step > 0; row -= step {
			id, err := t.rows.id(row)
			if err != nil {
				return false
			}
			if t.enabled(id) {
				cell.Row = id
				return t.activate(cell)
			}
		}
	}
	return false
}

func (t *Table) press(ctx *ui.EventContext, p ui.Point) bool {
	t.cancelGestures()
	if !t.frame.box.Contains(p) || ctx.Focus(t.id) != nil {
		return false
	}
	cursor := ui.CursorEWResize
	if i := t.divider(p); i >= 0 {
		c := t.columns[i]
		t.drag = &tableDrag{column: c.ID, start: p.X, offset: float64(c.Width)}
	} else if bar, ok := t.barAt(p); ok {
		at, thumb, page := p.Y, bar.thumb.Y, t.frame.body.Height
		offset := float64(t.rows.first)*float64(t.frame.height) + t.inset
		if bar.horizontal {
			at, thumb, page = p.X, bar.thumb.X, t.frame.body.Width
			offset = float64(t.x)
		}
		if !bar.thumb.Contains(p) {
			if at < thumb {
				page = -page
			}
			if bar.horizontal {
				t.scrollBy(float64(page), 0)
			} else {
				t.scrollBy(0, float64(page))
			}
			return true
		}
		cursor = ui.CursorGrabbing
		t.drag = &tableDrag{bar: bar, start: at, offset: offset}
	} else {
		cell := t.cellAt(p)
		if cell.Row == "" || t.enabled(cell.Row) {
			t.pressed = cell
		}
		return true
	}
	if req := editor.Capture(ctx); req != nil {
		drag := t.drag
		req.Cursor = editor.CaptureCursor(cursor)
		req.Current = func() bool { return t.drag == drag }
	}
	return true
}

func (t *Table) dragTo(d *tableDrag, p ui.Point) {
	if d.column != "" {
		col := t.columns[t.column(d.column)]
		width := max(col.MinWidth, float32(d.offset)+(p.X-d.start))
		if width != col.Width && t.SetColumnWidth(d.column, width) == nil && t.options.OnResize != nil {
			t.options.OnResize(d.column, width)
		}
	} else if d.bar.horizontal {
		t.x = d.bar.dragOffset(float32(d.offset), p.X-d.start)
	} else {
		to := d.bar.dragPosition(d.offset, p.Y-d.start, t.frame.maximum)
		if to == float64(t.rows.first)*float64(t.frame.height)+t.inset {
			return
		}
		if inset, err := t.rows.position(0, to, t.frame.height, t.frame.body.Height); err == nil {
			t.inset = inset
		}
	}
}

// HandleEvent tracks presses by stable keys. Refresh invalidates them.
func (t *Table) HandleEvent(ctx *ui.EventContext, e ui.Event) bool {
	if e.Target != t.id {
		return false
	}
	if e.Type == ui.EventPointerCancel {
		active := t.drag != nil || t.pressed != (TableCell{})
		t.cancelGestures()
		if t.edit != nil {
			return t.editEvent(ctx, e) || active
		}
		return active
	}
	if !t.ready || t.state.Disabled || t.frame.height <= 0 && t.edit == nil {
		return false
	}
	p := t.frame.style.contentPoint(e.Pointer)
	if t.edit != nil {
		if e.Type == ui.EventPointerDown && (!t.frame.body.Contains(p) || !t.frame.editorRect.Contains(p)) {
			t.CancelEdit()
		} else {
			return t.editEvent(ctx, e)
		}
	}
	switch e.Type {
	case ui.EventKeyDown:
		return t.key(ctx, e.Key)
	case ui.EventMouseWheel:
		step := float64(t.frame.height)
		return t.frame.box.Contains(p) && t.scrollBy(float64(e.Wheel.X)*step, -float64(e.Wheel.Y)*step)
	case ui.EventPointerDown:
		return t.press(ctx, p)
	case ui.EventPointerUp, ui.EventPointerMove:
		if d := t.drag; d != nil {
			if e.Type == ui.EventPointerUp {
				t.drag = nil
			}
			t.dragTo(d, p)
			return true
		}
		if e.Type == ui.EventPointerUp {
			cell := t.pressed
			t.pressed = TableCell{}
			if cell == (TableCell{}) || cell != t.cellAt(p) || t.divider(p) >= 0 {
				return false
			}
			if cell.Row != "" && editor.Keys(ctx).Shift {
				cell.Column = ""
			}
			return t.activate(cell)
		}
	}
	return false
}
