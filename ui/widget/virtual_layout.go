package widget

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/internal/paintclip"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

type virtualFrame struct {
	style        Style
	box, body    ui.Rect
	height       float32
	maximum      float64
	bar          scrollBar
	track, thumb surface.Style
	bands        []virtualBand
	cells        []textcell.Caption
}

type virtualBand struct {
	id       ui.ID // The header has no row ID.
	rect     ui.Rect
	colors   partColors
	selected bool
}

// Layout fits only the rows intersecting the allocated body.
func (v *VirtualView) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	var style Style
	binding, err := v.resolveStyleWithParts(v, &style)
	if err != nil {
		return ui.Size{}, err
	}
	if err = style.validate(); err != nil {
		return ui.Size{}, err
	}
	return v.layout(ctx, c, style, binding)
}

// LayoutResolved bypasses file themes for this layout.
func (v *VirtualView) LayoutResolved(ctx *ui.LayoutContext, c ui.Constraints, style Style) (ui.Size, error) {
	s, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return v.layout(ctx, c, s, presentation.Binding{})
}

func (v *VirtualView) layout(ctx *ui.LayoutContext, c ui.Constraints, s Style, b presentation.Binding) (ui.Size, error) {
	table := v.typeName == "data-table"
	if table && len(v.columns) == 0 {
		return ui.Size{}, errors.New("widget: virtual table needs columns")
	}
	sample, err := ctx.MeasureText("Mg", s.FontPath, s.FontSize)
	if err != nil {
		return ui.Size{}, err
	}
	height := sample.Height + 2*s.Padding
	if !finiteDimension(height) || height <= 0 {
		return ui.Size{}, errors.New("widget: invalid virtual row height")
	}
	bounds := s.contentConstraints(c)
	host := b.Slots(presentation.Host)
	size := ui.Size{Width: host.Pixels("width", bounds.Max.Width), Height: host.Pixels("height", bounds.Max.Height)}
	// An unbounded parent must not cause a full scan.
	if size.Height == math.MaxFloat32 {
		size.Height = height * 8
	}
	if size.Width == math.MaxFloat32 {
		size.Width = height * 10
	}
	size = size.Constrain(bounds)
	if !finiteDimension(size.Height) || !finiteDimension(size.Width) {
		return ui.Size{}, errors.New("widget: invalid virtual view bounds")
	}
	result := s.outerSize(size).Constrain(c)
	if ctx != nil && viewport.Probing(ctx) {
		return result, nil
	}
	if err = v.prepare(); err != nil {
		return ui.Size{}, err
	}
	r := v.rows
	f := virtualFrame{style: s, box: ui.Rect{Width: size.Width, Height: size.Height}, height: height}
	f.body = f.box
	part := "row"
	if table {
		part = "cell"
		f.body.Y = min(height, size.Height)
		f.body.Height -= f.body.Y
	}
	content := float64(r.count) * float64(height)
	f.maximum = max(0, content-float64(f.body.Height))
	// Keep document coordinates in float64. Convert only viewport-local
	// positions and scrollbar geometry to float32.
	inset := v.inset
	if previous := v.frame.height; previous > 0 && previous != height {
		inset *= float64(height) / float64(previous)
	}
	offset := float64(r.first)*float64(height) + inset
	// Preserve the exact model index on jumps and style changes.
	if f.body.Height > 0 && offset > f.maximum {
		offset = f.maximum
		inset, err = r.position(offset, height)
		if err != nil {
			return ui.Size{}, err
		}
	}
	if f.maximum > 0 && f.body.Height > 0 {
		track, _ := b.PartSlots("track")
		thumb, _ := b.PartSlots("thumb")
		gutter := min(size.Width, track.Pixels("width", s.IndicatorSize))
		f.body.Width -= gutter
		rect := ui.Rect{X: f.body.Width, Y: f.body.Y, Width: gutter, Height: f.body.Height}
		f.bar = newScrollBar(rect, false, f.body.Height, float32(content), float32(offset), thumb.Pixels("height", s.IndicatorSize))
		f.track = b.PartSurface("track").WithBackground(s.BackgroundColor, s.BorderRadius, nil, nil)
		f.thumb = b.PartSurface("thumb").WithBackground(s.SelectionColor, s.BorderRadius, nil, nil)
	}
	if f.body.Width > 0 && size.Height > 0 {
		if table {
			if err = f.addBand(ctx, b, "header", v.columns, r, -1, 0); err != nil {
				return ui.Size{}, err
			}
		}
		for i := r.first; i < r.count && f.body.Height > 0; i++ {
			y := float32(float64(i-r.first)*float64(height) - inset)
			if y >= f.body.Height {
				break
			}
			if err = f.addBand(ctx, b, part, v.columns, r, i, f.body.Y+y); err != nil {
				return ui.Size{}, err
			}
		}
	}
	if d := v.drag; d != nil && (f.style.contentOrigin() != v.frame.style.contentOrigin() || d.bar.track != f.bar.track || d.bar.maximum != f.bar.maximum || d.bar.thumb.Height != f.bar.thumb.Height) {
		v.drag = nil
	}
	v.rows, v.inset, v.frame = r, inset, f
	return result, nil
}

func (f *virtualFrame) addBand(ctx *ui.LayoutContext, b presentation.Binding, part string, titles []string, r virtualRows, index int, y float32) error {
	slots, _ := b.PartSlots(part)
	band := virtualBand{rect: ui.Rect{Y: y, Width: f.body.Width, Height: f.height}, colors: partColorsFromSlots(slots)}
	if index >= 0 {
		id, err := r.id(index)
		if err != nil {
			return err
		}
		band.id = id
		band.selected = id == r.selected
		if band.selected {
			band.colors = band.colors.withOverrides(newPartColors(b, "selection"))
		}
	}
	s := f.style
	p := s.Padding
	style := textcell.NewCaptionStyle(slots, ui.Edges{Left: p, Right: p, Top: p, Bottom: p}, textcell.Left)
	run := textcell.Run{Font: s.FontPath, FontSize: s.FontSize, Color: band.colors.textColor(s.TextColor)}
	columns := max(1, len(titles))
	for col := range columns {
		if index < 0 {
			run.Text = titles[col]
		} else {
			run.Text = r.model.CellText(index, col)
		}
		cell := band.rect
		cell.X = cell.Width * float32(col) / float32(columns)
		cell.Width = cell.Width*float32(col+1)/float32(columns) - cell.X
		caption, err := virtualCaption(ctx.MeasureText, style, cell, run)
		if err != nil {
			return err
		}
		f.cells = append(f.cells, caption)
	}
	f.bands = append(f.bands, band)
	return nil
}

// Paint uses the last complete layout without calling the model.
func (v *VirtualView) Paint(ctx *ui.PaintContext) {
	f := &v.frame
	if f.box.Width <= 0 || f.box.Height <= 0 {
		return
	}
	host := ctx.Child(f.style.contentOrigin())
	f.style.paintBackground(host, f.box)
	host.SetClip(f.box)
	body := host.Child(ui.Point{})
	body.SetClip(f.body)
	paintclip.Seal(body)
	columns := max(1, len(v.columns))
	for i, band := range f.bands {
		target := body
		if band.id == "" {
			target = host
		}
		band.colors.paintSelectableFill(target, band.rect, f.style, band.selected)
		for _, caption := range f.cells[i*columns : (i+1)*columns] {
			caption.Paint(target, textcell.SnapWindow)
		}
	}
	host.Append(body.Commands())
	if f.bar.track.Width > 0 {
		painter := surface.Painter{Context: host}
		painter.Surface(f.bar.track, f.track)
		painter.Surface(f.bar.thumb, f.thumb)
	}
	ctx.Append(host.Commands())
}
