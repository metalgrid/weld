package widget

import (
	"errors"
	"fmt"
	"math"

	"github.com/metalgrid/weld/internal/animationplay"
	"github.com/metalgrid/weld/ui"
)

// ImageFit controls how an image scales within its layout box.
type ImageFit uint8

const (
	// ImageContain fits the whole image without changing its aspect ratio.
	ImageContain ImageFit = iota
	// ImageCover fills the box without changing the aspect ratio, clipping overflow.
	ImageCover
	// ImageStretch fills the box by scaling each axis independently.
	ImageStretch
)

// ImageAlignment anchors the fitted image within its layout box.
type ImageAlignment uint8

const (
	ImageCenter ImageAlignment = iota
	ImageTopLeft
	ImageTop
	ImageTopRight
	ImageLeft
	ImageRight
	ImageBottomLeft
	ImageBottom
	ImageBottomRight
)

// Image displays a retained image or source region without handling input.
// Its setters take effect after the next successful layout.
type Image struct {
	id        ui.ID
	image     ui.Image
	fit       ImageFit
	alignment ImageAlignment
	filter    ui.ImageFilter
	paint     imagePaint
}

type imagePaint struct {
	image  ui.Image
	filter ui.ImageFilter
	box    ui.Rect
	dst    ui.Rect
	cover  bool
}

// NewImage creates a centered image with contain fitting and linear filtering.
func NewImage(id ui.ID, img ui.Image) *Image {
	return &Image{id: id, image: img, filter: ui.FilterLinear}
}

// ID returns the stable image identifier.
func (i *Image) ID() ui.ID { return i.id }

// SetImage stages a replacement image or source region. Layout rejects an invalid image.
func (i *Image) SetImage(img ui.Image) { i.image = img }

// SetFit stages a fitting mode. Layout rejects an unknown mode.
func (i *Image) SetFit(fit ImageFit) { i.fit = fit }

// SetAlignment stages an alignment. Layout rejects an unknown alignment.
func (i *Image) SetAlignment(alignment ImageAlignment) { i.alignment = alignment }

// SetFilter stages a sampling filter. Layout rejects an unknown filter.
func (i *Image) SetFilter(filter ui.ImageFilter) { i.filter = filter }

// Layout constrains the intrinsic size (one logical unit per source pixel),
// then fits the image within that box. Only a successful layout updates paint.
func (i *Image) Layout(_ *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	pixels := i.image.Size()
	var errs []error
	if pixels.X <= 0 || pixels.Y <= 0 {
		errs = append(errs, errors.New("invalid image"))
	}
	if i.fit > ImageStretch {
		errs = append(errs, fmt.Errorf("invalid fit %d", i.fit))
	}
	if i.alignment > ImageBottomRight {
		errs = append(errs, fmt.Errorf("invalid alignment %d", i.alignment))
	}
	if i.filter != ui.FilterLinear && i.filter != ui.FilterNearest {
		errs = append(errs, fmt.Errorf("invalid filter %d", i.filter))
	}
	for _, axis := range [...]struct {
		name     string
		min, max float32
	}{
		{"width", constraints.Min.Width, constraints.Max.Width},
		{"height", constraints.Min.Height, constraints.Max.Height},
	} {
		// An infinite upper bound is unbounded, but the layout box must be finite.
		if !(0 <= axis.min && axis.min <= math.MaxFloat32 && axis.min <= axis.max) {
			errs = append(errs, fmt.Errorf("invalid %s constraints [%g, %g]", axis.name, axis.min, axis.max))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return ui.Size{}, fmt.Errorf("widget: layout image %q: %w", i.id, err)
	}

	size := ui.Size{Width: float32(pixels.X), Height: float32(pixels.Y)}.Constrain(constraints)
	if size.Width == 0 || size.Height == 0 {
		i.paint = imagePaint{}
		return size, nil
	}

	box := ui.Rect{Width: size.Width, Height: size.Height}
	dst := box
	if i.fit != ImageStretch {
		// Fit in float64 so an intermediate scale cannot overflow or underflow.
		xScale := float64(box.Width) / float64(pixels.X)
		yScale := float64(box.Height) / float64(pixels.Y)
		if (i.fit == ImageContain && xScale <= yScale) || (i.fit == ImageCover && xScale >= yScale) {
			dst.Height = float32(xScale * float64(pixels.Y))
		} else {
			dst.Width = float32(yScale * float64(pixels.X))
		}
		if !(dst.Width > 0 && dst.Width <= math.MaxFloat32 && dst.Height > 0 && dst.Height <= math.MaxFloat32) {
			return ui.Size{}, fmt.Errorf("widget: layout image %q: fitted destination is outside the logical size range", i.id)
		}
		anchor := i.alignment.anchor()
		dst.X = (box.Width - dst.Width) * anchor.X
		dst.Y = (box.Height - dst.Height) * anchor.Y
	}
	i.paint = imagePaint{image: i.image, filter: i.filter, box: box, dst: dst, cover: i.fit == ImageCover}
	return size, nil
}

func (a ImageAlignment) anchor() ui.Point {
	return [...]ui.Point{
		ImageCenter:      {X: 0.5, Y: 0.5},
		ImageTopLeft:     {},
		ImageTop:         {X: 0.5},
		ImageTopRight:    {X: 1},
		ImageLeft:        {Y: 0.5},
		ImageRight:       {X: 1, Y: 0.5},
		ImageBottomLeft:  {Y: 1},
		ImageBottom:      {X: 0.5, Y: 1},
		ImageBottomRight: {X: 1, Y: 1},
	}[a]
}

// Paint draws the image from the last successful layout.
func (i *Image) Paint(context *ui.PaintContext) {
	i.paint.draw(context, nil)
}

func (p imagePaint) draw(context *ui.PaintContext, playback *animationplay.Playback[ui.Image]) {
	if context == nil || p.dst.Width == 0 || p.dst.Height == 0 {
		return
	}
	target := context
	if p.cover {
		// Keep the full destination for sampling; clip only this image.
		target = context.Child(ui.Point{})
		target.SetClip(p.box)
	}
	if playback == nil {
		// Layout validated the image, filter, and local destination.
		_ = target.DrawImage(p.image, p.dst, p.filter)
	} else {
		command := ui.PaintCommand{
			Type: ui.PaintImage, Rect: p.dst,
			Image: &ui.ImageDraw{Image: playback.HeldImage(), Filter: p.filter},
		}
		animationplay.Mark(&command, playback)
		target.Add(command)
	}
	if p.cover {
		context.Append(target.Commands())
	}
}

// HandleEvent ignores input for an image.
func (i *Image) HandleEvent(*ui.EventContext, ui.Event) bool { return false }
