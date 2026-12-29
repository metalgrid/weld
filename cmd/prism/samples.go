package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

func (v *galleryView) valueControls(r ui.Rect) float32 {
	g := v.g
	value := g.slider.Value()
	buttonH := min(34, v.height("input", 36))
	numberW := min(117, r.Width*.42)
	buttonW := min(32, numberW*.28)
	v.slider(rect(r.X, r.Y, r.Width-numberW-13, buttonH))
	x := r.X + r.Width - numberW
	v.actionButton(rect(x, r.Y, buttonW, buttonH), g.levelDown, false)
	v.text(rect(x+buttonW, r.Y, numberW-2*buttonW, buttonH), fmt.Sprintf("%.0f%%", value), "title", 0, center)
	v.actionButton(rect(x+numberW-buttonW, r.Y, buttonW, buttonH), g.levelUp, false)
	progressH := min(28, v.height("progress", 13))
	b := rect(r.X, r.Y+buttonH+9, r.Width-48, progressH)
	v.progress(b, value/100)
	v.text(rect(r.X+r.Width-40, b.Y-4, 40, b.Height+8), fmt.Sprintf("%.0f%%", value), "muted", 0, right)
	return b.Y + b.Height
}

func newGallerySlider(state *widget.SliderState) *widget.Slider {
	return widget.NewSlider(level, state, 0, 100, 1, widget.DefaultStyle(), nil)
}

func (g *gallery) initSlider() error {
	g.slider = widget.NewSliderState()
	g.levelControl = newGallerySlider(g.slider)
	if err := g.levelRouter.Register(g.levelControl); err != nil {
		return fmt.Errorf("prism: register slider: %w", err)
	}
	return nil
}

func (v *galleryView) slider(r ui.Rect) {
	if v.err != nil || !valid(r) {
		return
	}
	state := v.state(level, 0)
	binding, ok := v.Lookup("slider", state)
	if !ok {
		v.err = fmt.Errorf("prism: .slider has no compiled state %#x", state)
		return
	}
	slider := v.g.levelControl
	box := ui.Size{Width: r.Width, Height: r.Height}
	style := presentation.LayoutStyle{Binding: binding, FixedBorderBox: true}
	if _, err := presentation.LayoutBound(slider, nil, ui.Constraints{Min: box, Max: box}, style); err != nil {
		v.err = err
		return
	}
	v.addElement(r, slider, "", "slider", 0)
	ctx := v.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	slider.Paint(ctx)
	v.ctx.Append(ctx.Commands())
}

func newGalleryProgress(fraction float32) *widget.ProgressBar {
	// CSS supplies the fill inset and paint colors.
	return widget.NewProgressBar("gallery-progress", fraction, widget.Style{FontSize: 14})
}

func (v *galleryView) progress(r ui.Rect, fraction float32) {
	binding, ok := v.Lookup("progress", 0)
	if !ok {
		if v.err == nil {
			v.err = fmt.Errorf("prism: .progress has no compiled state 0x0")
		}
		return
	}
	bar := newGalleryProgress(fraction)
	box := ui.Size{Width: r.Width, Height: r.Height}
	style := presentation.LayoutStyle{Binding: binding, FixedBorderBox: true}
	if _, err := presentation.LayoutBound(bar, nil, ui.Constraints{Min: box, Max: box}, style); err != nil {
		if v.err == nil {
			v.err = err
		}
		return
	}
	ctx := v.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	bar.Paint(ctx)
	v.ctx.Append(ctx.Commands())
}

type fileSample struct {
	name, kind, status, date, skin string
	symbol                         rune
}

var samples = [...]fileSample{
	{"Aster", "Document", "Ready", "2026-02-18 10:24", "ready", icons.IconSuccess},
	{"Cirrus", "Image", "Syncing", "2026-02-18 10:26", "syncing", reloadGlyph},
	{"Fjord", "Dataset", "Paused", "2026-02-18 10:11", "paused", pauseGlyph},
	{"Meridian", "Archive", "Error", "2026-02-18 09:58", "error", icons.IconError},
}

func (v *galleryView) fileTable(r ui.Rect) float32 {
	const (
		glyphWidth       = 16
		sortGlyphInset   = 23
		sortReserve      = 15
		statusGlyphInset = 8
		statusReserve    = 21
	)
	g := v.g
	rowH, headH := v.height("row", 30), v.height("column", 30)
	table := rect(r.X, r.Y, r.Width, headH+float32(len(samples))*rowH+2)
	v.surface(table, "table", 0)
	inner := inset(table, 1, 1)
	type column struct {
		name  string
		key   int
		width float32
		value func(int, fileSample) string
	}
	columns := []column{
		{"#", 0, 34, func(i int, _ fileSample) string { return strconv.Itoa(i + 1) }},
		{"Name", 1, 0, func(_ int, f fileSample) string { return f.name }},
		{"Type", 2, 0, func(_ int, f fileSample) string { return f.kind }},
		{"Status", 3, 0, func(_ int, f fileSample) string { return f.status }},
		{"Modified", 4, 0, func(_ int, f fileSample) string { return f.date }},
	}
	switch {
	case r.Width >= 515:
		columns[2].width, columns[3].width, columns[4].width = r.Width*.19, r.Width*.21, r.Width*.27
	case r.Width >= 325:
		columns = columns[:4]
		columns[2].width, columns[3].width = r.Width*.24, r.Width*.32
	default:
		columns = []column{columns[1], columns[3]}
		columns[1].width = r.Width * .47
	}
	remaining := inner.Width
	for _, c := range columns {
		remaining -= c.width
	}
	for i := range columns {
		if columns[i].width == 0 {
			columns[i].width = max(0, remaining)
		}
	}
	ordered := []int{0, 1, 2, 3}
	if g.sortBy != 0 {
		value := [...]func(fileSample) string{nil, func(f fileSample) string { return f.name }, func(f fileSample) string { return f.kind }, func(f fileSample) string { return f.status }, func(f fileSample) string { return f.date }}[g.sortBy]
		slices.SortStableFunc(ordered, func(a, b int) int { return cmp.Compare(value(samples[a]), value(samples[b])) })
	}
	if g.descending {
		slices.Reverse(ordered)
	}
	x := inner.X
	for _, c := range columns {
		b := rect(x, inner.Y, c.width, headH)
		id := ui.ID(fmt.Sprintf("column-%d", c.key))
		binding := v.binding("column", v.state(id, 0))
		v.add(id, b, "column", 0, func() {
			if g.sortBy == c.key {
				g.descending = !g.descending
			} else {
				g.sortBy, g.descending = c.key, false
			}
		})
		v.surfacePainter().Surface(b, binding.Surface())
		sorted := g.sortBy == c.key && c.key != 0
		sortBox := rect(b.X+b.Width-sortGlyphInset, b.Y, glyphWidth, b.Height)
		if sorted {
			glyph := icons.IconChevronUp
			if g.descending {
				glyph = icons.IconChevronDown
			}
			v.glyph(sortBox, glyph, "muted", 0)
		}
		slots := binding.Slots(presentation.Host)
		style, run := v.tableCaption(slots)
		run.Text = c.name
		caption := style.Place(b, run)
		if sorted {
			caption.Reserve(0, sortReserve)
			// Only clamp when the CSS inset and reserve do not cover the
			// fixed glyph box. Keep the shipped fractional arithmetic.
			if slots.Pixels("padding-right", 0) < sortGlyphInset-sortReserve {
				caption.LimitHorizontal(b.X, sortBox.X)
			}
		}
		v.paintTableCaption(caption)
		if x > inner.X {
			v.separator(rect(x, inner.Y, 1, headH))
		}
		x += c.width
	}
	for row, i := range ordered {
		y := inner.Y + headH + float32(row)*rowH
		b := rect(inner.X, y, inner.Width, rowH)
		id := ui.ID(fmt.Sprintf("file-%d", i))
		binding := v.binding("row", v.state(id, on(i == g.selected)))
		v.add(id, b, "row", on(i == g.selected), func() { g.selected = i; g.note(samples[i].name + " selected · " + samples[i].status) })
		v.surfacePainter().Surface(b, binding.Surface())
		v.separator(rect(inner.X, y, inner.Width, 1))
		slots := binding.Slots(presentation.Host)
		style, run := v.tableCaption(slots)
		clearStatus := slots.Pixels("padding-left", 0) < statusGlyphInset+glyphWidth-statusReserve
		file := samples[i]
		x := inner.X
		for _, c := range columns {
			run.Text = c.value(i, file)
			caption := style.Place(rect(x, y, c.width, rowH), run)
			if c.key == 3 {
				statusBox := rect(x+statusGlyphInset, y, glyphWidth, rowH)
				v.glyph(statusBox, file.symbol, file.skin, 0)
				caption.Reserve(statusReserve, 0)
				if clearStatus {
					caption.LimitHorizontal(statusBox.X+statusBox.Width, x+c.width)
				}
			}
			v.paintTableCaption(caption)
			x += c.width
		}
	}
	return table.Y + table.Height
}

func (v *galleryView) tableCaption(slots presentation.Slots) (textcell.CaptionStyle, textcell.Run) {
	color, ok := slots.Color("color")
	if !ok {
		color = v.style("window", 0).RGBA("color")
	}
	return textcell.NewCaptionStyle(slots, ui.Edges{}, left), textcell.Run{FontSize: v.textSize(slots, 14), Color: color}
}

func (v *galleryView) paintTableCaption(caption textcell.Caption) {
	if err := caption.Fit(textfit.Measurer(v.measureWidgetText), nil); err != nil && v.err == nil {
		v.err = err
	}
	caption.Paint(v.ctx, textcell.SnapLocal)
}
