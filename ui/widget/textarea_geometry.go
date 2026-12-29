package widget

import (
	"errors"
	"math"
	"sort"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/metalgrid/weld/ui"
)

func (f *areaFrame) row(offset int, upstream bool) int {
	i := max(0, sort.Search(len(f.lines), func(i int) bool { return f.lines[i].Start > offset })-1)
	if upstream && i > 0 && f.lines[i-1].End == offset {
		return i - 1
	}
	return i
}

func (f *areaFrame) visible(offset ui.Point) (int, int) {
	return max(0, int(offset.Y/f.height)), min(len(f.lines), int(math.Ceil(float64((offset.Y+f.view.Height)/f.height))))
}

func (f *areaFrame) page() int { return max(1, min(len(f.lines), int(f.view.Height/f.height))) }

func (f *areaFrame) clamp(p ui.Point) ui.Point {
	p.X = max(0, min(p.X, f.width+1-f.view.Width))
	p.Y = max(0, min(p.Y, float32(len(f.lines))*f.height-f.view.Height))
	return p
}

// Prepare grapheme stops for visible lines and keyboard destinations only.
// Reuse single-line ligature handling and trailing-space correction.
func (f *areaFrame) prepare(ctx *ui.LayoutContext, i int, left float32) error {
	if len(f.stops[i].stops) > 0 && (len(f.lines[i].Runs) <= 1 || left < 0) {
		return nil
	}
	line := f.lines[i]
	stops := []inputStop{{source: line.Start}}
	for _, run := range line.Runs {
		// Keep endpoints but skip detailed shaping for distant runs of a long line.
		active := f.active >= run.Start && f.active <= run.End
		visible := left >= 0 && run.X <= left+f.view.Width && run.X+run.Size.Width >= left
		preferred := f.preferred >= run.X && f.preferred <= run.X+run.Size.Width
		if len(line.Runs) > 1 && !active && !visible && !preferred {
			stops = append(stops, inputStop{source: run.End, caret: ui.Rect{X: run.X + run.Size.Width}})
			continue
		}
		geometry, err := ctx.ShapeText(run.Text, f.style.FontPath, f.style.FontSize)
		shaped := err == nil
		if !shaped && !errors.Is(err, ui.ErrTextShapeUnsupported) {
			return err
		}
		edges := []inputBoundary{{source: run.Start}}
		it := graphemes.FromString(run.Text)
		for it.Next() {
			source := run.Start + it.End()
			if it.End() == len(run.Text) {
				source = run.End
			}
			edges = append(edges, inputBoundary{source: source, display: it.End()})
		}
		win := inputWindow{text: run.Text}
		view, _, err := win.selectionLayout(ctx, f.style, edges, run.Start, run.Start, run.Size, geometry, shaped)
		if err != nil {
			return err
		}
		for _, edge := range view.stops[1:] {
			edge.caret.X = max(stops[len(stops)-1].caret.X, run.X+edge.caret.X)
			stops = append(stops, edge)
		}
	}
	f.stops[i].stops = stops
	return nil
}

func (v inputSelectionLayout) floor(offset int) int {
	i := v.index(offset)
	if i > 0 && v.stops[i].source > offset {
		i--
	}
	return v.stops[i].source
}

func (f *areaFrame) x(row, offset int) float32 {
	v := f.stops[row]
	return v.stops[v.index(offset)].caret.X
}

func (a *TextArea) wheel(e ui.Event) bool {
	f := &a.frame
	if f.height == 0 || !f.box.Contains(f.style.contentPoint(e.Pointer)) || !finiteDimension(e.Wheel.X) || !finiteDimension(e.Wheel.Y) {
		return false
	}
	p := f.clamp(ui.Point{X: a.offset.X - e.Wheel.X*f.height, Y: a.offset.Y - e.Wheel.Y*f.height})
	if p == a.offset {
		return false
	}
	a.offset = p
	return true
}

func (a *TextArea) hit(p ui.Point) int {
	f := &a.frame
	if f.height <= 0 || f.view.Width <= 0 || f.view.Height <= 0 || f.valueRevision != a.state.value.valueRevision || f.edit.text != "" {
		return -1
	}
	p = f.style.contentPoint(p)
	if !a.selecting && !f.box.Contains(p) {
		return -1
	}
	first, last := f.visible(a.offset)
	if last <= first {
		return -1
	}
	row := min(last-1, max(first, int((p.Y-f.view.Y+a.offset.Y)/f.height)))
	if len(f.stops[row].stops) == 0 {
		return -1
	}
	x := p.X - f.view.X
	if !a.selecting {
		x = max(0, min(x, f.view.Width))
	}
	offset := f.stops[row].nearestOffset(x + a.offset.X)
	a.setAffinity(row, offset)
	return offset
}

// At a soft wrap the same byte offset ends one line and starts the next.
func (a *TextArea) setAffinity(row, offset int) {
	a.upstream = row+1 < len(a.frame.lines) && a.frame.lines[row+1].Start == offset
	a.affinityRevision = a.state.value.revision
	if offset != a.state.value.active {
		a.affinityRevision++
	}
}

func (a *TextArea) moveEdge(end, extend bool) {
	s, f := &a.state.value, &a.frame
	if len(f.lines) == 0 || f.valueRevision != s.valueRevision || f.edit.text != "" {
		return
	}
	i := f.row(s.active, a.upstream && a.affinityRevision == s.revision)
	offset := f.lines[i].Start
	if end {
		offset = f.lines[i].End
	}
	a.setAffinity(i, offset)
	s.moveCaret(offset, extend)
	a.vertical = false
	a.resetCaret()
}

func (a *TextArea) moveVertical(direction int, page, extend bool) {
	s, f := &a.state.value, &a.frame
	if len(f.lines) == 0 || f.valueRevision != s.valueRevision || f.edit.text != "" {
		return
	}
	row := f.row(s.active, a.upstream && a.affinityRevision == s.revision)
	if len(f.stops[row].stops) == 0 {
		return
	}
	if !a.vertical || a.verticalRevision != s.revision {
		a.preferredX = f.x(row, s.active)
		a.vertical = true
	}
	if page {
		direction *= f.page()
	}
	target := min(len(f.lines)-1, max(0, row+direction))
	if len(f.stops[target].stops) == 0 {
		return
	}
	offset := f.stops[target].nearestOffset(a.preferredX)
	if target == row {
		if direction < 0 {
			offset = 0
		} else {
			offset = len(s.text)
		}
	}
	a.setAffinity(target, offset)
	s.moveCaret(offset, extend)
	a.verticalRevision = s.revision
	a.resetCaret()
}
