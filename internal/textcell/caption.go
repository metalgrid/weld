package textcell

import (
	"math"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

// CaptionStyle holds the alignment and insets for captions in allocated cells.
type CaptionStyle struct {
	padding ui.Edges
	align   Align
}

// NewCaptionStyle reads caption alignment and padding, using the supplied
// defaults for undeclared properties.
func NewCaptionStyle(slots presentation.Slots, padding ui.Edges, align Align) CaptionStyle {
	if justify, explicit := slots.Alignment("justify-content"); explicit {
		switch justify {
		case "center", "space-around", "space-evenly":
			align = Center
		case "end":
			align = Right
		default:
			align = Left
		}
	}
	return CaptionStyle{
		padding: ui.Edges{
			Top: slots.Pixels("padding-top", padding.Top), Right: slots.Pixels("padding-right", padding.Right),
			Bottom: slots.Pixels("padding-bottom", padding.Bottom), Left: slots.Pixels("padding-left", padding.Left),
		},
		align: align,
	}
}

// Caption holds the text and paint geometry for one allocated cell.
type Caption struct {
	box                    ui.Rect
	width, horizontalInset float32
	align                  Align
	run                    Run
}

// Place insets the caption inside the caller's bounds without changing them.
func (s CaptionStyle) Place(bounds ui.Rect, run Run) Caption {
	return Caption{
		box: ui.Rect{
			X: bounds.X + s.padding.Left, Y: bounds.Y + s.padding.Top,
			Width: max(0, bounds.Width-s.padding.Horizontal()), Height: max(0, bounds.Height-s.padding.Vertical()),
		},
		width: bounds.Width, horizontalInset: s.padding.Horizontal(), align: s.align, run: run,
	}
}

// Reserve removes space for leading or trailing adornments after CSS padding.
// Call it before fitting; adornment geometry belongs to the caller.
func (c *Caption) Reserve(leading, trailing float32) {
	c.box.X += leading
	width := leading + trailing
	c.box.Width = max(0, c.box.Width-width)
	c.horizontalInset += width
}

// LimitHorizontal clips the caption to fixed horizontal edges before fitting.
func (c *Caption) LimitHorizontal(left, right float32) {
	x := max(c.box.X, left)
	width := max(0, min(c.box.Width-(x-c.box.X), right-x))
	if width > 0 && x+width > right {
		// Subtraction can round the width up past the fixed edge.
		width = math.Nextafter32(width, 0)
	}
	c.horizontalInset += c.box.Width - width
	c.box.X, c.box.Width = x, width
}

// Fit selects the caption run, using measured full-text metrics when supplied.
func (c *Caption) Fit(measure textfit.Measurer, full *ui.Size) error {
	if c.box.Width <= 0 || c.box.Height <= 0 || c.run.Color.A == 0 {
		c.run.Text = ""
		return nil
	}
	run := &c.run
	var err error
	if full == nil {
		run.Text, run.Size, err = measure.Fit(run.Text, run.Font, run.FontSize, c.box.Width)
	} else {
		width := c.box.Width
		// Subtracting fractional padding can lose precision even when the box
		// is wide enough for the measured run plus both insets.
		if c.width >= full.Width+c.horizontalInset {
			width = max(width, full.Width)
		}
		run.Text, run.Size, err = measure.FitMeasured(run.Text, run.Font, run.FontSize, width, *full)
	}
	return err
}

// FitLabel fits a text label even when it uses a registered body font.
func (c *Caption) FitLabel(measure textfit.Measurer) error {
	if c.box.Height <= 0 || c.run.Color.A == 0 {
		c.run.Text = ""
		return nil
	}
	run := &c.run
	var err error
	run.Text, run.Size, err = measure.FitLabel(run.Text, run.Font, run.FontSize, c.box.Width)
	return err
}

// Paint draws the fitted caption.
func (c Caption) Paint(context *ui.PaintContext, snap Snap) {
	c.run.Paint(context, c.box, c.align, snap)
}
