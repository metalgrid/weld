package widget

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

const menuLabelMaxBytes = 256

type menuFrame struct {
	style                          Style
	box                            ui.Rect
	rows                           []menuRow
	offsets                        []float32
	selection, disabled, separator partColors
}

type menuRow struct {
	text    string
	size    ui.Size
	enabled bool
}

// Layout measures bounded one-line labels and constrains the menu to its
// allocation. Scrolling changes which rows are painted, not the allocation.
func (m *Menu) Layout(ctx *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	handle := m.opening
	var style Style
	binding, err := m.resolveStyleWithParts(m, &style)
	if err != nil {
		return ui.Size{}, err
	}
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	frame := menuFrame{
		style:     style,
		rows:      make([]menuRow, len(m.items)),
		offsets:   make([]float32, len(m.items)+1),
		selection: newPartColors(binding, "selection"),
		disabled:  newPartColors(binding, "disabled"),
		separator: newPartColors(binding, "separator"),
	}
	measure := textfit.Measurer(func(label, font string, size float32) (ui.Size, error) {
		measured, err := ctx.MeasureText(label, font, size)
		if err != nil {
			return ui.Size{}, err
		}
		if measured.Width < 0 || measured.Height < 0 || !finiteDimension(measured.Width) || !finiteDimension(measured.Height) {
			return ui.Size{}, fmt.Errorf("invalid text measurement %v", measured)
		}
		return measured, nil
	})

	padding := style.Padding
	var width float32
	for i, item := range m.items {
		row := &frame.rows[i]
		height := max(5, 2*padding+1)
		if !item.Separator {
			row.text = item.caption()
			row.size, err = measure(row.text, style.FontPath, style.FontSize)
			if err != nil {
				return ui.Size{}, fmt.Errorf("widget: measure menu %.32q item %.32q: %w", m.id, item.ID, err)
			}
			height = max(1, row.size.Height) + 2*padding
		}
		width = max(width, max(1, row.size.Width)+2*padding)
		end := frame.offsets[i] + height
		if !finiteDimension(end) || end <= frame.offsets[i] || !finiteDimension(width) {
			return ui.Size{}, fmt.Errorf("widget: menu %.32q row dimensions exceed layout range", m.id)
		}
		frame.offsets[i+1] = end
	}
	height := frame.offsets[len(m.items)]
	host := binding.Slots(presentation.Host)
	preferred := ui.Size{Width: host.Pixels("width", width), Height: host.Pixels("height", height)}
	size := style.outerSize(preferred.Constrain(style.contentConstraints(constraints))).Constrain(constraints)
	insets := style.layoutInsets()
	frame.box = ui.Rect{Width: max(0, size.Width-insets.Horizontal()), Height: max(0, size.Height-insets.Vertical())}
	if !finiteDimension(size.Width) || !finiteDimension(size.Height) || !finiteDimension(frame.box.Width) || !finiteDimension(frame.box.Height) {
		return ui.Size{}, fmt.Errorf("widget: invalid menu %.32q bounds", m.id)
	}
	labelWidth := max(0, frame.box.Width-2*padding)
	for i := range frame.rows {
		row := &frame.rows[i]
		if row.size.Width > labelWidth {
			row.text, row.size, err = measure.FitLabel(row.text, style.FontPath, style.FontSize, labelWidth)
			if err != nil {
				return ui.Size{}, fmt.Errorf("widget: fit menu %.32q item %.32q: %w", m.id, m.items[i].ID, err)
			}
		}
		if m.opening != handle || (handle != nil && !handle.Open()) {
			return size, nil
		}
		row.enabled = m.itemEnabled(i)
	}
	if m.opening != handle || (handle != nil && !handle.Open()) {
		return size, nil
	}
	previous := m.scroll.Offset()
	m.scroll.SetContentSize(height)
	m.scroll.SetViewportSize(frame.box.Height)
	m.scroll.SetOffset(previous)
	if m.pressed >= 0 && (m.frame.box != frame.box || m.frame.style.contentOrigin() != style.contentOrigin() ||
		m.pressed >= len(frame.rows) || !frame.rows[m.pressed].enabled || m.scroll.Offset() != previous ||
		m.frame.offsets[m.pressed] != frame.offsets[m.pressed] || m.frame.offsets[m.pressed+1] != frame.offsets[m.pressed+1]) {
		m.pressed = -1
	}
	firstLayout := len(m.frame.offsets) == 0
	m.frame = frame
	if firstLayout {
		m.reveal(m.active)
	}
	return size, nil
}

func (item MenuItem) caption() string {
	const ellipsis = "…"
	label := item.Label
	truncated := len(label) > menuLabelMaxBytes
	if truncated {
		end := menuLabelMaxBytes - len(ellipsis)
		for end > 0 && !utf8.RuneStart(label[end]) {
			end--
		}
		label = label[:end]
	}
	if end := strings.IndexAny(label, "\x00\r\n"); end >= 0 {
		label, truncated = label[:end], true
	}
	label = strings.ToValidUTF8(label, "?")
	if truncated {
		return strings.TrimRight(label, " ") + ellipsis
	}
	return label
}

// rowRect returns the part of a row visible in the menu's local coordinates.
func (m *Menu) rowRect(index int) ui.Rect {
	if index < 0 || index >= len(m.frame.rows) {
		return ui.Rect{}
	}
	rect := overlayIntersection(m.rowBox(index), m.frame.box)
	if rect != (ui.Rect{}) {
		origin := m.frame.style.contentOrigin()
		rect.X += origin.X
		rect.Y += origin.Y
	}
	return rect
}

func (m *Menu) rowBox(index int) ui.Rect {
	offsets := m.frame.offsets
	return ui.Rect{Y: offsets[index] - m.scroll.Offset(), Width: m.frame.box.Width, Height: offsets[index+1] - offsets[index]}
}

// Paint draws the menu surface and the rows intersecting its viewport.
func (m *Menu) Paint(ctx *ui.PaintContext) {
	frame := &m.frame
	if frame.box.Width <= 0 || frame.box.Height <= 0 {
		return
	}
	content := ctx.Child(frame.style.contentOrigin())
	frame.style.paintBackground(content, frame.box)
	content.SetClip(frame.box)
	first, end := m.scroll.VisibleRange(frame.offsets)
	for i := first; i < end; i++ {
		m.paintRow(content, i)
	}
	ctx.Append(content.Commands())
}

func (m *Menu) paintRow(ctx *ui.PaintContext, index int) {
	frame := &m.frame
	row := frame.rows[index]
	bounds := m.rowBox(index)
	visible := overlayIntersection(bounds, frame.box)
	if visible == (ui.Rect{}) {
		return
	}
	padding := frame.style.Padding
	textColor := frame.style.TextColor
	var colors partColors
	switch {
	case m.items[index].Separator:
		line := ui.Rect{X: padding, Y: bounds.Y + (bounds.Height-1)/2, Width: bounds.Width - 2*padding, Height: 1}
		line = overlayIntersection(line, visible)
		if line != (ui.Rect{}) {
			textColor.A /= 3
			color := frame.separator.textColor(textColor)
			if frame.separator.hasFill {
				color = frame.separator.fill
			}
			ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: line, Color: color})
		}
		return
	case !row.enabled:
		colors = frame.disabled
		textColor.A /= 2
	case m.active == index:
		colors = frame.selection
		if !colors.hasFill {
			colors.fill, colors.hasFill = frame.style.SelectionColor, true
		}
	}
	if colors.hasFill && colors.fill.A != 0 {
		ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: visible, Color: colors.fill})
	}
	cell := ui.Rect{X: padding, Y: bounds.Y, Width: bounds.Width - 2*padding, Height: bounds.Height}
	if row.text == "" || row.size.Width <= 0 || row.size.Height <= 0 || row.size.Width > cell.Width || cell.Height < row.size.Height {
		return
	}
	run := textcell.Run{Text: row.text, Size: row.size, Font: frame.style.FontPath, FontSize: frame.style.FontSize, Color: colors.textColor(textColor)}
	run.Paint(ctx, cell, textcell.Left, textcell.SnapWindow)
}
