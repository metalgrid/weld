package widget

import (
	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// resolveCursor reads the current publication and state, independent of when
// the widget last laid out. Parts are ordered from most to least specific.
func (m *styleMetadata) resolveCursor(fallback ui.Cursor, checked bool, parts ...string) ui.Cursor {
	if m.state.Disabled {
		fallback = ui.CursorDefault
	}
	if b := m.hostBinding; b != nil {
		binding, _ := b.frame().Lookup(b.key, m.interactionState()|checkedState(checked))
		for _, part := range parts {
			slots, _ := binding.PartSlots(part)
			if keyword, ok := slots.Alignment("cursor"); ok {
				return cursorKeyword(keyword, fallback)
			}
		}
		if keyword, ok := binding.Slots(presentation.Host).Alignment("cursor"); ok {
			return cursorKeyword(keyword, fallback)
		}
	}
	return fallback
}

// cursorKeyword maps canonical keywords already validated by the CSS compiler.
func cursorKeyword(keyword string, fallback ui.Cursor) ui.Cursor {
	switch keyword {
	case "default":
		return ui.CursorDefault
	case "pointer":
		return ui.CursorPointer
	case "text":
		return ui.CursorText
	case "ew-resize":
		return ui.CursorEWResize
	case "ns-resize":
		return ui.CursorNSResize
	case "grab":
		return ui.CursorGrab
	case "grabbing":
		return ui.CursorGrabbing
	case "not-allowed":
		return ui.CursorNotAllowed
	case "progress":
		return ui.CursorProgress
	default: // auto
		return fallback
	}
}

// CursorAt returns the cursor over the button and its caption or icon.
func (b *Button) CursorAt(local ui.Point) ui.Cursor {
	point := b.style.contentPoint(local)
	if !(ui.Rect{Width: b.width, Height: b.height}).Contains(point) {
		return ui.CursorDefault
	}
	fallback := ui.CursorDefault
	if b.onClick != nil {
		fallback = ui.CursorPointer
	}
	if b.iconPaint != nil && b.iconPaint.box.Contains(point) {
		return b.resolveCursor(fallback, false, "icon")
	}
	if b.cssPaint != nil {
		if b.cssPaint.label != "" && b.cssPaint.labelBox.Contains(point) {
			return b.resolveCursor(fallback, false, "label")
		}
	} else if b.paintedText != "" && b.plainLabelBox().Contains(point) {
		return b.resolveCursor(fallback, false, "label")
	}
	return b.resolveCursor(fallback, false)
}

// CursorAt returns the cursor over the checkbox row.
func (c *Checkbox) CursorAt(local ui.Point) ui.Cursor {
	if !(ui.Rect{Width: c.width, Height: c.height}).Contains(c.style.contentPoint(local)) {
		return ui.CursorDefault
	}
	return c.resolveCursor(ui.CursorPointer, c.state.Checked())
}

// CursorAt returns the cursor over the radio row.
func (r *Radio) CursorAt(local ui.Point) ui.Cursor {
	if !(ui.Rect{Width: r.width, Height: r.height}).Contains(r.style.contentPoint(local)) {
		return ui.CursorDefault
	}
	return r.resolveCursor(ui.CursorPointer, r.group.Selected() == r.id)
}

// CursorAt returns the cursor over a radio-group option or its background.
func (g *RadioGroup) CursorAt(local ui.Point) ui.Cursor {
	if !(ui.Rect{Width: g.width, Height: g.height}).Contains(g.style.contentPoint(local)) {
		return ui.CursorDefault
	}
	if radio, point := g.radioAt(local); radio != nil && !g.StateMetadata().Disabled {
		return g.resolveCursor(pointer.CursorAt(radio, point), false, "option")
	}
	return g.resolveCursor(ui.CursorDefault, false)
}

// CursorAt returns the cursor over the switch, respecting thumb precedence.
func (s *Switch) CursorAt(local ui.Point) ui.Cursor {
	point := s.style.contentPoint(local)
	if !(ui.Rect{Width: s.width, Height: s.height}).Contains(point) {
		return ui.CursorDefault
	}
	checked := s.state.Checked()
	track, thumb := s.trackAndThumb(checked)
	if thumb.Contains(point) {
		if track.Contains(point) {
			return s.resolveCursor(ui.CursorPointer, checked, "thumb", "track")
		}
		return s.resolveCursor(ui.CursorPointer, checked, "thumb")
	}
	if track.Contains(point) {
		return s.resolveCursor(ui.CursorPointer, checked, "track")
	}
	return s.resolveCursor(ui.CursorPointer, checked)
}

// CursorAt returns the cursor over the slider's current thumb, range and track.
func (s *Slider) CursorAt(local ui.Point) ui.Cursor {
	point := s.style.contentPoint(local)
	if !(ui.Rect{Width: s.width, Height: s.height}).Contains(point) {
		return ui.CursorDefault
	}
	fraction, travel := s.position()
	parts := [3]string{}
	n := 0
	if s.thumbAt(travel).Contains(point) {
		parts[n] = "thumb"
		n++
	}
	if s.rangeAt(fraction, travel).Contains(point) {
		parts[n] = "range"
		n++
	}
	if s.track.Contains(point) {
		parts[n] = "track"
		n++
	}
	return s.resolveCursor(ui.CursorPointer, false, parts[:n]...)
}

// CursorAt returns an I-beam over the editable viewport unless CSS overrides it.
func (b *textBox) CursorAt(local ui.Point) ui.Cursor {
	point := b.style.contentPoint(local)
	if !(ui.Rect{Width: b.width, Height: b.height}).Contains(point) {
		return ui.CursorDefault
	}
	fallback := ui.CursorDefault
	if b.state != nil && b.viewport.Contains(point) {
		fallback = ui.CursorText
	}
	return b.resolveCursor(fallback, false)
}

// CursorAt distinguishes the dropdown header, open search box and options.
func (d *Dropdown) CursorAt(local ui.Point) ui.Cursor {
	point := d.style.contentPoint(local)
	if !(ui.Rect{Width: d.width, Height: d.height}).Contains(point) {
		return ui.CursorDefault
	}
	if d.headerRect.Contains(point) {
		return d.resolveCursor(ui.CursorPointer, false)
	}
	if d.state.Open() {
		if d.searchable && d.inputRect.Contains(point) {
			return d.searchCursor()
		}
		if option := d.optionAt(point); option >= 0 {
			if option == d.state.activeIndex() {
				return d.resolveCursor(ui.CursorPointer, false, "selection", "option")
			}
			return d.resolveCursor(ui.CursorPointer, false, "option")
		}
	}
	return d.resolveCursor(ui.CursorDefault, false)
}

func (d *Dropdown) searchCursor() ui.Cursor {
	fallback := ui.CursorDefault
	if d.canSearch(nil) {
		fallback = ui.CursorText
	}
	return d.resolveCursor(fallback, false, "search")
}

func (i *dropdownInput) CursorAt(local ui.Point) ui.Cursor {
	d := i.dropdown
	if !d.state.Open() || !(ui.Rect{Width: d.inputRect.Width, Height: d.inputRect.Height}).Contains(local) {
		return ui.CursorDefault
	}
	return d.searchCursor()
}

// CursorAt returns the cursor over a visible list row or the surrounding gap.
func (l *List) CursorAt(local ui.Point) ui.Cursor {
	point := l.style.contentPoint(local)
	if !(ui.Rect{Width: l.width, Height: l.height}).Contains(point) {
		return ui.CursorDefault
	}
	if i := l.rowAt(point); i >= 0 {
		if i == l.state.Selected() {
			return l.resolveCursor(ui.CursorPointer, false, "selection", "row")
		}
		return l.resolveCursor(ui.CursorPointer, false, "row")
	}
	return l.resolveCursor(ui.CursorDefault, false)
}

// CursorAt returns the cursor over a visible tree row or the surrounding gap.
func (t *Tree) CursorAt(local ui.Point) ui.Cursor {
	point := t.style.contentPoint(local)
	if !(ui.Rect{Width: t.width, Height: t.height}).Contains(point) {
		return ui.CursorDefault
	}
	if i := t.rowAt(point); i >= 0 {
		if t.rows[i].node.ID == t.state.Selected() {
			return t.resolveCursor(ui.CursorPointer, false, "selection", "row")
		}
		return t.resolveCursor(ui.CursorPointer, false, "row")
	}
	return t.resolveCursor(ui.CursorDefault, false)
}

// CursorAt forwards panel points to the selected child and styles the tab bar.
func (t *Tabs) CursorAt(local ui.Point) ui.Cursor {
	point := t.style.contentPoint(local)
	if !(ui.Rect{Width: t.width, Height: t.height}).Contains(point) {
		return ui.CursorDefault
	}
	if !t.StateMetadata().Disabled {
		if child, childLocal := t.panelAt(point); child != nil {
			return pointer.CursorAt(child, childLocal)
		}
	}
	if t.tabAt(point) >= 0 {
		return t.resolveCursor(ui.CursorPointer, false, "tab")
	}
	return t.resolveCursor(ui.CursorDefault, false)
}

// CursorAt returns the cursor over the picker when it has a selectable value.
func (p *picker) CursorAt(local ui.Point) ui.Cursor {
	if !(ui.Rect{Width: p.width, Height: p.height}).Contains(p.style.contentPoint(local)) {
		return ui.CursorDefault
	}
	fallback := ui.CursorDefault
	if p.state != nil && len(p.options) != 0 {
		fallback = ui.CursorPointer
	}
	return p.resolveCursor(fallback, false)
}

// CursorAt returns the themed cursor over the label, or the default arrow.
func (l *Label) CursorAt(local ui.Point) ui.Cursor {
	insets := l.style.layoutInsets()
	if !(ui.Rect{Width: l.size.Width - insets.Horizontal(), Height: l.size.Height - insets.Vertical()}).Contains(l.style.contentPoint(local)) {
		return ui.CursorDefault
	}
	return l.resolveCursor(ui.CursorDefault, false)
}

// CursorAt returns the default arrow because an image is display-only.
func (*Image) CursorAt(ui.Point) ui.Cursor { return ui.CursorDefault }

// CursorAt returns the themed cursor over the display-only table, if set.
func (t *DataTable) CursorAt(local ui.Point) ui.Cursor {
	if t.hostBinding == nil {
		return ui.CursorDefault
	}
	point := t.style.contentPoint(local)
	if !(ui.Rect{Width: t.width, Height: t.height}).Contains(point) {
		return ui.CursorDefault
	}
	if part := t.tablePartAt(point); part != "" {
		return t.resolveCursor(ui.CursorDefault, false, part)
	}
	return t.resolveCursor(ui.CursorDefault, false)
}

// CursorAt returns the themed cursor over the display-only progress bar, if set.
func (p *ProgressBar) CursorAt(local ui.Point) ui.Cursor {
	point := p.paint.style.contentPoint(local)
	if !p.paint.box.Contains(point) {
		return ui.CursorDefault
	}
	rangeRect := p.paint.rangeBox()
	rangeRect.Width *= p.Value()
	if rangeRect.Contains(point) {
		return p.resolveCursor(ui.CursorDefault, false, "range", "track")
	}
	return p.resolveCursor(ui.CursorDefault, false, "track")
}
