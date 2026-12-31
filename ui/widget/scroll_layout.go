package widget

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/internal/paintclip"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

type scrollFrame struct {
	style        Style
	box, inner   ui.Size
	track, thumb surface.Style
	minimum      ui.Size
}

// Layout gives the document room to grow along each scrolling axis.
func (v *ScrollView) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	return v.layout(ctx, c, false)
}

func (v *ScrollView) layout(ctx *ui.LayoutContext, c ui.Constraints, fit bool) (ui.Size, error) {
	if v.child == nil {
		if fit {
			return ui.Size{}, errors.New("widget: popover requires a child")
		}
		return ui.Size{}, errors.New("widget: scroll view requires a child")
	}
	var f scrollFrame
	binding, err := v.resolveStyleWithParts(ctx, v, &f.style)
	if err != nil {
		return ui.Size{}, err
	}
	if err = f.style.validate(); err != nil {
		return ui.Size{}, err
	}
	track, _ := binding.PartSlots("track")
	thumb, _ := binding.PartSlots("thumb")
	f.track = binding.PartSurface("track").WithBackground(f.style.BackgroundColor, f.style.BorderRadius, nil, nil)
	f.thumb = binding.PartSurface("thumb").WithBackground(f.style.SelectionColor, f.style.BorderRadius, nil, nil)
	size := f.style.IndicatorSize
	thickness := ui.Size{Width: track.Pixels("width", size), Height: track.Pixels("height", size)}
	f.minimum = ui.Size{Width: thumb.Pixels("width", size), Height: thumb.Pixels("height", size)}
	bounds := f.style.contentConstraints(c)
	host := binding.Slots(presentation.Host)
	var child ui.LayoutContext
	if ctx != nil {
		child = *ctx
		child.Children = nil
	}
	if fit {
		return v.layoutPopover(child, c, bounds, host, f, thickness.Width)
	}
	f.box = ui.Size{Width: host.Pixels("width", bounds.Max.Width), Height: host.Pixels("height", bounds.Max.Height)}.Constrain(bounds)
	probing := viewport.Probing(&child)
	autoW, autoH := f.box.Width == math.MaxFloat32, f.box.Height == math.MaxFloat32
	if probing && !autoW && !autoH {
		return f.style.outerSize(f.box).Constrain(c), nil
	}
	padding := 2 * f.style.Padding
	f.inner = ui.Size{Width: max(0, f.box.Width-padding), Height: max(0, f.box.Height-padding)}
	// A probe never starts a second pass. A bounded nested view answers
	// from its allocation alone, without visiting its document.
	retry := !probing && !autoW && !autoH && (v.axes == ScrollVertical || v.axes == ScrollHorizontal)
	content, err := v.measureDocument(child, f.inner, retry)
	if err != nil {
		return ui.Size{}, err
	}
	if autoW {
		f.inner.Width = max(bounds.Min.Width-padding, content.Width)
	}
	if autoH {
		f.inner.Height = max(bounds.Min.Height-padding, content.Height)
	}
	port := f.inner
	// One gutter can make the other necessary.
	for range 2 {
		if v.axes&ScrollVertical != 0 && content.Height > port.Height {
			if autoW {
				f.inner.Width = max(bounds.Min.Width-padding, content.Width+thickness.Width)
			}
			port.Width = max(0, f.inner.Width-thickness.Width)
		}
		if v.axes&ScrollHorizontal != 0 && content.Width > port.Width {
			if autoH {
				f.inner.Height = max(bounds.Min.Height-padding, content.Height+thickness.Height)
			}
			port.Height = max(0, f.inner.Height-thickness.Height)
		}
	}
	if autoW {
		f.box.Width = f.inner.Width + padding
	}
	if autoH {
		f.box.Height = f.inner.Height + padding
	}
	result := f.style.outerSize(f.box).Constrain(c)
	if probing {
		return result, nil
	}
	if retry {
		content, err = v.measureDocument(child, port, false)
		if err != nil {
			return ui.Size{}, err
		}
	}
	v.applyFrame(f, content, port)
	return result, nil
}

func (v *ScrollView) measureDocument(pass ui.LayoutContext, port ui.Size, probe bool) (ui.Size, error) {
	if v.axes&ScrollHorizontal != 0 {
		port.Width = math.MaxFloat32
	}
	if v.axes&ScrollVertical != 0 {
		port.Height = math.MaxFloat32
	}
	if probe {
		viewport.Probe(&pass)
	}
	limits := ui.Constraints{Max: port}
	s, err := v.child.Layout(&pass, limits)
	if err != nil {
		return ui.Size{}, err
	}
	if !finiteDimension(s.Width) || !finiteDimension(s.Height) || s.Width < 0 || s.Height < 0 {
		return ui.Size{}, errors.New("widget: invalid scroll content size")
	}
	return s.Constrain(limits), nil
}

func (v *ScrollView) applyFrame(f scrollFrame, content, port ui.Size) {
	oldOrigin := v.frame.origin()
	v.frame = f
	v.setBounds(content, port)
	if d := v.drag; d != nil {
		bar, h := v.bars()
		if d.bar.horizontal {
			bar = h
		}
		if oldOrigin != f.origin() || d.bar.track != bar.track || d.bar.maximum != bar.maximum || d.bar.thumb.Width != bar.thumb.Width || d.bar.thumb.Height != bar.thumb.Height {
			v.drag = nil
		}
	}
}

func (f *scrollFrame) origin() ui.Point {
	p := f.style.contentOrigin()
	return ui.Point{X: p.X + f.style.Padding, Y: p.Y + f.style.Padding}
}
func (f *scrollFrame) local(p ui.Point) ui.Point {
	origin := f.origin()
	return ui.Point{X: p.X - origin.X, Y: p.Y - origin.Y}
}

func (v *ScrollView) bars() (vertical, horizontal scrollBar) {
	p, b := v.viewport, v.frame.inner
	vertical = newScrollBar(ui.Rect{X: p.Width, Width: b.Width - p.Width, Height: p.Height}, false, p.Height, v.content.Height, v.y.Offset(), v.frame.minimum.Height)
	horizontal = newScrollBar(ui.Rect{Y: p.Height, Width: p.Width, Height: b.Height - p.Height}, true, p.Width, v.content.Width, v.x.Offset(), v.frame.minimum.Width)
	return vertical, horizontal
}

func (v *ScrollView) portRect() ui.Rect {
	return ui.Rect{Width: v.viewport.Width, Height: v.viewport.Height}
}

// Paint clips the translated document before painting the fixed scrollbars.
func (v *ScrollView) Paint(ctx *ui.PaintContext) {
	f := &v.frame
	box := ui.Rect{Width: f.box.Width, Height: f.box.Height}
	if box.Width <= 0 || box.Height <= 0 {
		return
	}
	host := ctx.Child(f.style.contentOrigin())
	f.style.paintBackground(host, box)
	ctx.Append(host.Commands())
	host.SetClip(box)
	inner := host.Child(ui.Point{X: f.style.Padding, Y: f.style.Padding})
	port := inner.Child(ui.Point{})
	port.SetClip(v.portRect())
	paintclip.Seal(port)
	offset := v.Offset()
	doc := port.Child(ui.Point{X: -offset.X, Y: -offset.Y})
	v.child.Paint(doc)
	ctx.Append(doc.Commands())
	painter := surface.Painter{Context: inner}
	vertical, horizontal := v.bars()
	for _, bar := range [...]scrollBar{vertical, horizontal} {
		if bar.track.Width > 0 && bar.track.Height > 0 {
			painter.Surface(bar.track, f.track)
			painter.Surface(bar.thumb, f.thumb)
		}
	}
	ctx.Append(inner.Commands())
}
