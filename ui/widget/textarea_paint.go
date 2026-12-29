package widget

import (
	"github.com/metalgrid/weld/internal/caret"
	"github.com/metalgrid/weld/ui"
)

// Paint draws the current viewport without measuring or changing the document.
func (a *TextArea) Paint(context *ui.PaintContext) {
	f := &a.frame
	if f.height <= 0 {
		return
	}
	box := context.Child(f.style.contentOrigin())
	f.style.paintBackground(box, f.box)
	context.Append(box.Commands())
	if f.view.Width <= 0 || f.view.Height <= 0 || f.edit != a.preedit && !(f.edit.text == "" && a.staleComposition()) {
		return
	}
	view := box.Child(ui.Point{X: f.view.X, Y: f.view.Y})
	view.SetClip(ui.Rect{Width: f.view.Width, Height: f.view.Height})
	doc := view.Child(ui.Point{X: -a.offset.X, Y: -a.offset.Y})
	clip, _ := doc.LocalClip()
	if clip.Width <= 0 || clip.Height <= 0 {
		return
	}
	first, last := f.visible(a.offset)
	for i := first; i < last; i++ {
		top := float32(i) * f.height
		if top >= clip.Y+clip.Height || top+f.height <= clip.Y || len(f.stops[i].stops) == 0 {
			continue
		}
		if a.focused && f.anchor != f.active {
			f.paintRange(doc, i, min(f.anchor, f.active), max(f.anchor, f.active), false)
		}
		for _, run := range f.lines[i].Runs {
			if run.X+run.Size.Width < clip.X || run.X >= clip.X+clip.Width {
				continue
			}
			doc.Add(ui.PaintCommand{Type: ui.PaintText, Rect: ui.Rect{X: run.X, Y: top, Width: run.Size.Width, Height: run.Size.Height}, Text: run.Text, FontPath: f.style.FontPath, FontSize: f.style.FontSize, Color: f.style.TextColor})
		}
		if f.edit.text != "" {
			f.paintRange(doc, i, f.compositionStart, f.compositionEnd, true)
		}
	}
	r := f.cursor
	if a.focused && r.Y < clip.Y+clip.Height && r.Y+r.Height > clip.Y && r.X < clip.X+clip.Width && r.X+r.Width > clip.X {
		if !caret.Hidden(doc, string(a.id), a.caretRevision+f.revision) {
			doc.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: r, Color: f.style.TextColor})
		}
		doc.ReportTextInputArea(ui.TextInputArea{Owner: a.id, Bounds: ui.Rect{X: a.offset.X, Y: r.Y, Width: f.view.Width, Height: f.height}, Cursor: r.X})
	}
	context.Append(doc.Commands())
}

func (f *areaFrame) paintRange(ctx *ui.PaintContext, i, start, end int, underline bool) {
	line := f.lines[i]
	if start > line.End || end <= line.Start {
		return
	}
	left, right := f.x(i, f.stops[i].floor(start)), f.x(i, end)
	// Give a selected hard break visible width, including on an empty line.
	if end > line.End && i+1 < len(f.lines) && f.lines[i+1].Start > line.End {
		right += max(1, f.height/4)
	}
	if right <= left {
		return
	}
	rect := ui.Rect{X: left, Y: float32(i) * f.height, Width: right - left, Height: f.height}
	color := f.style.SelectionColor
	if underline {
		rect.Y += max(0, f.height-1)
		rect.Height = 1
		color = f.style.TextColor
	}
	ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: rect, Color: color})
}
