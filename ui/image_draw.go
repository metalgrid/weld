package ui

import "errors"

// ImageFilter selects how to sample source pixels when an image changes size.
type ImageFilter uint8

const (
	// FilterLinear interpolates adjacent pixels within the selected region.
	FilterLinear ImageFilter = iota
	// FilterNearest selects the nearest source pixel without interpolation.
	FilterNearest
)

// ImageDraw supplies the source and sampling mode for a PaintImage command.
type ImageDraw struct {
	Image  Image
	Filter ImageFilter
}

// DrawImage scales img to a local logical rectangle. The current clip limits
// visible pixels without changing the mapping. The default is FilterLinear.
// Invalid arguments leave the command list unchanged.
func (c *PaintContext) DrawImage(img Image, dst Rect, filter ...ImageFilter) error {
	if c == nil {
		return errors.New("ui: missing image paint context")
	}
	if img == (Image{}) {
		return errors.New("ui: missing image")
	}
	mode, err := imageFilter(filter)
	if err != nil {
		return err
	}
	dst.X += c.origin.X
	dst.Y += c.origin.Y
	if !dst.hasFiniteArea() {
		return errors.New("ui: image destination must have finite positive area")
	}
	c.addAbsolute(PaintCommand{Type: PaintImage, Rect: dst, Image: &ImageDraw{Image: img, Filter: mode}})
	return nil
}

func imageFilter(filter []ImageFilter) (ImageFilter, error) {
	if len(filter) == 0 {
		return FilterLinear, nil
	}
	if len(filter) != 1 || filter[0] > FilterNearest {
		return 0, errors.New("ui: expected one linear or nearest image filter")
	}
	return filter[0], nil
}
