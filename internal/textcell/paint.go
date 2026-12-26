// Package textcell places already fitted and measured runs in fixed paint cells.
// Callers own font resolution, measurement, fitting, and error handling.
package textcell

import (
	"math"

	"github.com/metalgrid/weld/ui"
)

// Align positions a run horizontally within its cell.
type Align uint8

const (
	Left Align = iota
	Center
	Right
)

// Snap selects the coordinate space in which the run origin is rounded.
type Snap uint8

const (
	// SnapLocal rounds before translating and takes the clip as already absolute.
	SnapLocal Snap = iota
	// SnapWindow rounds after translating and takes the clip in local coordinates.
	SnapWindow
)

// Run holds the paint payload and metrics for a fitted string.
type Run struct {
	Text, Font string
	FontSize   float32
	Color      ui.Color
	Size       ui.Size
}

// Paint aligns the run horizontally and centers it vertically. Only the text
// origin is rounded; the cell clip is never rounded.
func (r Run) Paint(context *ui.PaintContext, cell ui.Rect, align Align, snap Snap) {
	if r.Text == "" {
		return
	}
	x := cell.X
	switch align {
	case Center:
		x += (cell.Width - r.Size.Width) / 2
	case Right:
		x += cell.Width - r.Size.Width
	}
	command := ui.PaintCommand{
		Type: ui.PaintText,
		Rect: ui.Rect{X: x, Y: cell.Y + (cell.Height-r.Size.Height)/2, Width: r.Size.Width, Height: r.Size.Height},
		Text: r.Text, FontPath: r.Font, FontSize: r.FontSize, Color: r.Color,
	}
	if snap == SnapWindow {
		label := context.Child(ui.Point{})
		label.SetClip(cell)
		label.AddPixelAligned(command)
		context.Append(label.Commands())
		return
	}
	command.Rect.X = float32(math.Round(float64(command.Rect.X)))
	command.Rect.Y = float32(math.Round(float64(command.Rect.Y)))
	// Preserve Prism's legacy rectangle normalization on this path.
	command.Rect.Width = max(0, command.Rect.Width)
	command.Rect.Height = max(0, command.Rect.Height)
	command.Clip = new(cell)
	context.Add(command)
}
