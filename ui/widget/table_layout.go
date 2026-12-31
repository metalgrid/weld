package widget

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/metalgrid/weld/internal/paintclip"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

type tableFrame struct {
	virtualFrame
	horizontal   scrollBar
	header       ui.Rect
	widths       []float32
	starts       []float32
	contentWidth float32
	editorRect   ui.Rect
	offsetX      float32
	items        []tableLayoutCell
}

type tableLayoutCell struct {
	rect, sortMark ui.Rect
	caption        textcell.Caption
	colors         partColors
	sortColor      ui.Color
	header         bool
	descending     bool
}

// Layout fits only the cells intersecting the allocated viewport.
func (t *Table) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	var style Style
	binding, err := t.resolveStyleWithParts(ctx, t, &style)
	if err != nil {
		return ui.Size{}, err
	}
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	return t.layout(ctx, c, style, binding)
}

// LayoutResolved bypasses the file theme without changing the table defaults.
func (t *Table) LayoutResolved(ctx *ui.LayoutContext, c ui.Constraints, style Style) (ui.Size, error) {
	s, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return t.layout(ctx, c, s, presentation.Binding{})
}

func (t *Table) layout(ctx *ui.LayoutContext, c ui.Constraints, s Style, b presentation.Binding) (ui.Size, error) {
	if !finiteDimension(c.Min.Width) || !finiteDimension(c.Min.Height) ||
		!finiteDimension(c.Max.Width) || !finiteDimension(c.Max.Height) ||
		c.Min.Width < 0 || c.Min.Height < 0 || c.Min.Width > c.Max.Width || c.Min.Height > c.Max.Height {
		return ui.Size{}, errors.New("widget: invalid table constraints")
	}
	sample, err := ctx.MeasureText("Mg", s.FontPath, s.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure table row: %w", err)
	}
	height := sample.Height + 2*s.Padding
	if !finiteDimension(height) || height <= 0 {
		return ui.Size{}, errors.New("widget: invalid table row height")
	}
	bounds, host := s.contentConstraints(c), b.Slots(presentation.Host)
	size := ui.Size{Width: host.Pixels("width", bounds.Max.Width), Height: host.Pixels("height", bounds.Max.Height)}
	// Keep an unbounded allocation from turning into a scan of all rows.
	if size.Width == math.MaxFloat32 {
		size.Width = 10 * height
	}
	if size.Height == math.MaxFloat32 {
		size.Height = 8 * height
	}
	size = size.Constrain(bounds)
	if !finiteDimension(size.Width) || !finiteDimension(size.Height) {
		return ui.Size{}, errors.New("widget: invalid table bounds")
	}
	outer := s.outerSize(size).Constrain(c)
	if ctx != nil && viewport.Probing(ctx) {
		return outer, nil
	}
	if err := t.prepare(); err != nil {
		return ui.Size{}, err
	}

	rows := t.rows
	f := tableFrame{style: s, height: height, box: ui.Rect{Width: size.Width, Height: size.Height}}
	f.widths, f.starts = make([]float32, len(t.columns)), make([]float32, len(t.columns))
	for i, column := range t.columns {
		f.starts[i], f.widths[i] = f.contentWidth, column.Width
		f.contentWidth += column.Width
	}
	contentHeight := float64(rows.count) * float64(height)
	f.layoutViewport(b, contentHeight, t.x)
	inset := t.inset
	if previous := t.frame.height; previous > 0 && previous != height {
		inset *= float64(height) / float64(previous)
	}
	inset, err = rows.position(rows.first, inset, height, f.body.Height)
	if err != nil {
		return ui.Size{}, err
	}
	if t.edit != nil && f.body.Height > 0 && f.body.Width > 0 {
		row, err := rows.index(t.edit.cell.Row)
		if err != nil {
			return ui.Size{}, err
		}
		col := t.column(t.edit.cell.Column)
		if col < 0 {
			return ui.Size{}, errors.New("widget: table editor column not found")
		}
		left := f.starts[col]
		f.offsetX = min(left, max(f.offsetX, left+f.widths[col]-f.body.Width))
		thumb, _ := b.PartSlots("thumb")
		f.horizontal = newScrollBar(f.horizontal.track, true, f.body.Width, f.contentWidth, f.offsetX, thumb.Pixels("width", s.IndicatorSize))
		y := float64(row-rows.first)*float64(height) - inset
		if y < 0 || y+float64(height) > float64(f.body.Height) {
			delta := 0.0
			if y >= 0 {
				delta = min(0, float64(height)-float64(f.body.Height))
			}
			inset, err = rows.position(row, delta, height, f.body.Height)
			if err != nil {
				return ui.Size{}, err
			}
		}
		f.editorRect = f.columnRect(col, f.body.Y+float32(float64(row-rows.first)*float64(height)-inset))
		f.editorRect.Width = min(f.editorRect.Width, f.body.Width)
	}
	if f.bar.track.Width > 0 {
		thumb, _ := b.PartSlots("thumb")
		offset := float64(rows.first)*float64(height) + inset
		// The scrollbar is only an approximation; keep the exact row position
		// separate and scale the bar inputs if the document exceeds float32.
		scale := max(1, contentHeight/math.MaxFloat32)
		f.bar = newScrollBar(f.bar.track, false, float32(float64(f.body.Height)/scale), float32(contentHeight/scale), float32(offset/scale), thumb.Pixels("height", s.IndicatorSize))
	}
	if err := t.layoutTableCells(ctx, b, &f, rows, inset); err != nil {
		return ui.Size{}, err
	}
	if t.edit != nil {
		if err := t.layoutEditor(ctx, f.editorRect, s, b); err != nil {
			return ui.Size{}, err
		}
	}
	if f.body.Width <= 0 || f.body.Height <= 0 {
		t.CancelEdit()
	}
	t.rows, t.inset, t.x, t.frame = rows, inset, f.offsetX, f
	return outer, nil
}

func (f *tableFrame) layoutViewport(b presentation.Binding, contentHeight float64, offsetX float32) {
	s := f.style
	track, _ := b.PartSlots("track")
	thumb, _ := b.PartSlots("thumb")
	headerHeight := min(f.height, f.box.Height)
	bodyHeight := f.box.Height - headerHeight
	verticalGutter := min(f.box.Width, track.Pixels("width", s.IndicatorSize))
	horizontalGutter := min(bodyHeight, track.Pixels("height", s.IndicatorSize))
	width, height := f.box.Width, bodyHeight
	// Allocating one scrollbar can make the other necessary.
	for range 2 {
		if contentHeight > float64(height) && height > 0 {
			width = f.box.Width - verticalGutter
		}
		if f.contentWidth > width {
			height = bodyHeight - horizontalGutter
		}
	}
	f.header = ui.Rect{Width: width, Height: headerHeight}
	f.body = ui.Rect{Y: headerHeight, Width: width, Height: height}
	f.maximum = max(0, contentHeight-float64(height))
	f.offsetX = min(max(0, offsetX), max(0, f.contentWidth-width))
	f.track = b.PartSurface("track").WithBackground(s.BackgroundColor, s.BorderRadius, nil, nil)
	f.thumb = b.PartSurface("thumb").WithBackground(s.SelectionColor, s.BorderRadius, nil, nil)
	f.bar.track = ui.Rect{X: width, Y: headerHeight, Width: f.box.Width - width, Height: height}
	horizontal := ui.Rect{Y: headerHeight + height, Width: width, Height: bodyHeight - height}
	f.horizontal = newScrollBar(horizontal, true, width, f.contentWidth, f.offsetX, thumb.Pixels("width", s.IndicatorSize))
}

func (t *Table) layoutTableCells(ctx *ui.LayoutContext, b presentation.Binding, f *tableFrame, rows virtualRows, inset float64) error {
	if f.header.Width <= 0 || f.header.Height <= 0 {
		return nil
	}
	first := f.columnAt(0)
	if first < 0 {
		return nil
	}
	end := sort.Search(len(f.starts), func(i int) bool { return f.starts[i]-f.offsetX >= f.body.Width })
	band := virtualBand{rect: ui.Rect{Width: f.body.Width, Height: f.height}}
	if err := t.layoutTableBand(ctx, b, f, band, "header", rows, -1, first, end); err != nil {
		return err
	}
	for row := rows.first; row < rows.count && f.body.Height > 0; row++ {
		y := float32(float64(row-rows.first)*float64(f.height) - inset)
		if y >= f.body.Height {
			break
		}
		id, err := rows.id(row)
		if err != nil {
			return err
		}
		band.id, band.rect.Y = id, f.body.Y+y
		if err := t.layoutTableBand(ctx, b, f, band, "cell", rows, row, first, end); err != nil {
			return err
		}
	}
	return nil
}

func (t *Table) layoutTableBand(ctx *ui.LayoutContext, b presentation.Binding, f *tableFrame, band virtualBand, part string, rows virtualRows, row, first, end int) error {
	s := f.style
	slots, _ := b.PartSlots(part)
	base := partColorsFromSlots(slots)
	header := row < 0
	enabled := header || t.enabled(band.id)
	selection := newPartColors(b, "selection")
	if !enabled {
		base = base.withOverrides(newPartColors(b, "disabled"))
	}
	pad := uniformPadding(s.Padding)
	captionStyle := textcell.NewCaptionStyle(slots, pad, textcell.Left)
	for i := first; i < end; i++ {
		column := t.columns[i]
		cell := tableLayoutCell{rect: f.columnRect(i, band.rect.Y), colors: base, header: header}
		text := column.Title
		if !header {
			text = rows.model.CellText(row, i)
			if enabled && t.selected.Row == band.id && (t.selected.Column == "" || t.selected.Column == column.ID) {
				cell.colors = cell.colors.withOverrides(selection)
				if !selection.hasFill {
					cell.colors.fill, cell.colors.hasFill = s.SelectionColor, true
				}
			}
		}
		ink := cell.colors.textColor(s.TextColor)
		captionBox := cell.rect
		if header && column.Sortable && t.sortColumn == column.ID {
			padding, _ := paddingFromSlots(slots, pad)
			mark := min(8, f.height/4, max(0, cell.rect.Width-padding.Horizontal())/3)
			cell.sortMark = ui.Rect{X: cell.rect.X + cell.rect.Width - padding.Right - mark, Y: (f.height - mark) / 2, Width: mark, Height: mark}
			cell.sortColor, cell.descending = ink, t.descending
			captionBox.Width -= 2 * mark
		}
		caption, err := virtualCaption(ctx.MeasureText, captionStyle, captionBox, textcell.Run{Text: text, Font: s.FontPath, FontSize: s.FontSize, Color: ink})
		if err != nil {
			return fmt.Errorf("widget: layout table %q row %q column %q: %w", t.id, band.id, column.ID, err)
		}
		cell.caption = caption
		f.items = append(f.items, cell)
	}
	f.bands = append(f.bands, band)
	return nil
}

func (f *tableFrame) columnAt(x float32) int {
	i := sort.Search(len(f.starts), func(i int) bool { return f.starts[i]-f.offsetX+f.widths[i] > x })
	if i == len(f.starts) || x < f.starts[i]-f.offsetX {
		return -1
	}
	return i
}

func (f *tableFrame) columnRect(column int, y float32) ui.Rect {
	return ui.Rect{X: f.starts[column] - f.offsetX, Y: y, Width: f.widths[column], Height: f.height}
}

// cellAt takes a point relative to the content origin, not the widget origin.
func (t *Table) cellAt(p ui.Point) TableCell {
	f := &t.frame
	if !f.header.Contains(p) && !f.body.Contains(p) {
		return TableCell{}
	}
	column := f.columnAt(p.X)
	if column < 0 {
		return TableCell{}
	}
	if f.header.Contains(p) {
		return TableCell{Column: t.columns[column].ID}
	}
	if row := f.hit(p); row != "" {
		return TableCell{Row: row, Column: t.columns[column].ID}
	}
	return TableCell{}
}

// cellRect returns the full rectangle for a cell in the laid-out rows.
func (t *Table) cellRect(cell TableCell) ui.Rect {
	f := &t.frame
	if cell == (TableCell{}) {
		return ui.Rect{}
	}
	column := t.column(cell.Column)
	if cell.Column != "" && (column < 0 || column >= len(f.widths)) {
		return ui.Rect{}
	}
	for _, band := range f.bands {
		if band.id == cell.Row {
			if column < 0 {
				return band.rect
			}
			return f.columnRect(column, band.rect.Y)
		}
	}
	return ui.Rect{}
}

// Paint uses the last complete layout without calling the row model.
func (t *Table) Paint(ctx *ui.PaintContext) {
	f := &t.frame
	if ctx == nil || f.box.Width <= 0 || f.box.Height <= 0 {
		return
	}
	host := ctx.Child(f.style.contentOrigin())
	host.ReportAccessibilityBounds(t.id, f.box)
	f.style.paintBackground(host, f.box)
	host.SetClip(f.box)
	header, body := host.Child(ui.Point{}), host.Child(ui.Point{})
	header.SetClip(f.header)
	body.SetClip(f.body)
	paintclip.Seal(header)
	paintclip.Seal(body)
	for _, cell := range f.items {
		target := body
		if cell.header {
			target = header
		}
		cell.paint(target)
	}
	if t.edit != nil && f.editorRect != (ui.Rect{}) && f.body.Width > 0 && f.body.Height > 0 {
		t.paintEditor(body)
	}
	host.Append(header.Commands())
	host.Append(body.Commands())
	painter := surface.Painter{Context: host}
	for _, bar := range [...]scrollBar{f.bar, f.horizontal} {
		if bar.track.Width > 0 && bar.track.Height > 0 {
			painter.Surface(bar.track, f.track)
			painter.Surface(bar.thumb, f.thumb)
		}
	}
	ctx.Append(host.Commands())
}

func (c tableLayoutCell) paint(ctx *ui.PaintContext) {
	if c.colors.hasFill && c.colors.fill.A != 0 {
		ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: c.rect, Color: c.colors.fill})
	}
	c.caption.Paint(ctx, textcell.SnapWindow)
	if c.sortMark.Width <= 0 || c.sortColor.A == 0 {
		return
	}
	// Draw the indicator without relying on glyph availability in the font.
	for i := range 3 {
		level := i + 1
		if c.descending {
			level = 3 - i
		}
		width, step := c.sortMark.Width*float32(level)/3, c.sortMark.Height/3
		ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Color: c.sortColor, Rect: ui.Rect{
			X: c.sortMark.X + (c.sortMark.Width-width)/2, Y: c.sortMark.Y + float32(i)*step, Width: width, Height: step,
		}})
	}
}
