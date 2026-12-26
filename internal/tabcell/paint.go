// Package tabcell fits and paints the caption and selected underline of a tab.
// Callers own the surface, font, cell geometry, selection, and input routing.
package tabcell

import (
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

// Style contains the resolved decoration of an already allocated tab cell.
type Style struct {
	caption   textcell.CaptionStyle
	underline underline
}

type underline struct {
	color                       ui.Color
	left, right, height, radius float32
}

// NewStyle reads caption alignment/insets and underline geometry from compiled
// slots. A fill without positive height and visible color does not paint.
func NewStyle(caption, fill presentation.Slots, padding ui.Edges, align textcell.Align) Style {
	return Style{
		caption: textcell.NewCaptionStyle(caption, padding, align),
		underline: underline{
			color: fill.RGBA("background-color"), left: fill.Pixels("margin-left", 0), right: fill.Pixels("margin-right", 0),
			height: fill.Pixels("height", 0), radius: fill.Pixels("border-radius", 0),
		},
	}
}

// Cell holds paint data for one tab.
type Cell struct {
	caption textcell.Caption
	bounds  ui.Rect
	style   underline
}

// Place allocates the caption box inside the caller's tab bounds. The run
// supplies the unfitted caption and its effective font and color.
func (s Style) Place(bounds ui.Rect, run textcell.Run) Cell {
	return Cell{caption: s.caption.Place(bounds, run), bounds: bounds, style: s.underline}
}

// Fit selects the caption run, using measured full-text metrics when supplied.
func (c *Cell) Fit(measure textfit.Measurer, full *ui.Size) error {
	return c.caption.Fit(measure, full)
}

// Paint draws the fitted caption followed by the optional selected underline.
func (c Cell) Paint(context *ui.PaintContext, snap textcell.Snap, selected bool) {
	c.caption.Paint(context, snap)
	if !selected {
		return
	}
	u := c.style
	height := min(u.height, c.bounds.Height)
	// The CSS compiler rejects negative margins, so the insets can only
	// shrink the underline. Do not draw it if either dimension is empty.
	width := c.bounds.Width - (u.left + u.right)
	if width <= 0 || height <= 0 {
		return
	}
	bounds := ui.Rect{
		X: c.bounds.X + u.left, Y: c.bounds.Y + (c.bounds.Height - height), Width: width, Height: height,
	}
	// Match surface fills: the radius fits the actual rectangle and the
	// GPU backend accepts at most 64 logical pixels.
	radius := min(u.radius, width/2, height/2, 64)
	surface.Painter{Context: context}.Solid(bounds, u.color, radius)
}
