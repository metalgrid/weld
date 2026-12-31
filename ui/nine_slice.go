package ui

import (
	"errors"
	"image"
	"math"

	"github.com/metalgrid/weld/internal/imageasset"
)

// SliceInsets gives the fixed border widths in source pixels.
type SliceInsets struct{ Left, Top, Right, Bottom int }

// NineSlice references nine regions of an immutable image. Its zero value
// clears a button skin but cannot be drawn.
type NineSlice struct{ data *sliceData }

type sliceData struct {
	cells                [9]Image
	horizontal, vertical sliceAxis
}

type sliceAxis struct {
	first, last float32
	share       float64
}

// NewNineSlice divides img into fixed corners, stretchable edges and a center.
// Density is the number of source pixels per logical unit, not the display scale.
// The insets must leave at least one source pixel in each center dimension.
func NewNineSlice(img Image, insets SliceInsets, density float32) (NineSlice, error) {
	if !(density > 0 && density <= math.MaxFloat32) {
		return NineSlice{}, errors.New("ui: nine-slice density must be finite and positive")
	}
	size := img.Size()
	valid := func(n, a, b int) bool { return a >= 0 && b >= 0 && a < n && b < n-a }
	if !valid(size.X, insets.Left, insets.Right) || !valid(size.Y, insets.Top, insets.Bottom) {
		return NineSlice{}, errors.New("ui: nine-slice requires a valid image and nonnegative insets leaving a nonempty center")
	}
	axis := func(a, b int) sliceAxis {
		return sliceAxis{first: float32(a) / density, last: float32(b) / density, share: float64(a) / float64(max(1, a+b))}
	}
	s := &sliceData{horizontal: axis(insets.Left, insets.Right), vertical: axis(insets.Top, insets.Bottom)}
	if max(s.horizontal.first, s.horizontal.last, s.vertical.first, s.vertical.last) > math.MaxFloat32 {
		return NineSlice{}, errors.New("ui: nine-slice border exceeds logical range")
	}
	x := [4]int{0, insets.Left, size.X - insets.Right, size.X}
	y := [4]int{0, insets.Top, size.Y - insets.Bottom, size.Y}
	for j := range 3 {
		for i := range 3 {
			region := image.Rect(x[i], y[j], x[i+1], y[j+1])
			if region.Empty() {
				continue
			}
			cell, err := img.Region(region)
			if err != nil {
				return NineSlice{}, err
			}
			s.cells[j*3+i] = cell
		}
	}
	return NineSlice{data: s}, nil
}

type sliceSpan struct{ start, end, origin, size float32 }

func (a sliceAxis) spans(start, size float32) [3]sliceSpan {
	end := start + size
	left, right := start+a.first, end-a.last
	// Keep full sampling widths anchored at the outside edges. Clip only
	// the inner edges at one shared split when the center cannot fit.
	if size <= a.first+a.last || left > right {
		split := float32(float64(start) + float64(size)*a.share)
		left, right = split, split
	}
	return [3]sliceSpan{{start, left, start, a.first}, {left, right, left, right - left}, {right, end, end - a.last, a.last}}
}

func (c *PaintCommand) moveImageCell(x, y float32) {
	if c.Type != PaintImage || x == 0 && y == 0 {
		return
	}
	if cell := imageasset.TileOf(c); cell != nil {
		moved := imageasset.Tile{Left: cell.Left + x, Top: cell.Top + y, Right: cell.Right + x, Bottom: cell.Bottom + y}
		if cell.Mask != nil {
			moved.Mask = cell.Mask.Translate(x, y)
		}
		imageasset.SetTile(c, &moved)
	}
}

// DrawNineSlice draws skin in local logical coordinates. A small destination
// crops opposite borders in proportion to their widths instead of scaling them.
// As with DrawImage, the default filter is linear. Errors leave the list intact.
func (c *PaintContext) DrawNineSlice(skin NineSlice, dst Rect, filter ...ImageFilter) error {
	if c == nil || skin.data == nil {
		return errors.New("ui: missing paint context or nine-slice")
	}
	mode, err := imageFilter(filter)
	if err != nil {
		return err
	}
	dst.X += c.origin.X
	dst.Y += c.origin.Y
	if !dst.hasFiniteArea() {
		return errors.New("ui: nine-slice destination must have finite positive area")
	}
	x := skin.data.horizontal.spans(dst.X, dst.Width)
	y := skin.data.vertical.spans(dst.Y, dst.Height)
	for _, axis := range [2][3]sliceSpan{x, y} {
		for _, v := range axis {
			if v.end > v.start && !(v.origin+v.size > v.origin && v.origin+v.size <= math.MaxFloat32) {
				return errors.New("ui: nine-slice sampling bounds cannot be represented")
			}
		}
	}
	for j, row := range y {
		if row.end <= row.start {
			continue
		}
		for i, col := range x {
			if col.end <= col.start {
				continue
			}
			cmd := PaintCommand{Type: PaintImage, Rect: Rect{X: col.origin, Y: row.origin, Width: col.size, Height: row.size},
				Image: &ImageDraw{Image: skin.data.cells[j*3+i], Filter: mode}}
			imageasset.SetTile(&cmd, &imageasset.Tile{Left: col.start, Top: row.start, Right: col.end, Bottom: row.end})
			c.addAbsolute(cmd)
		}
	}
	return nil
}
