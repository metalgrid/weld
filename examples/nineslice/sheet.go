package main

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/metalgrid/weld/ui"
)

const (
	cellWidth  = 211
	cellHeight = 59
	assetScale = 2
	capPixels  = 44
	edgePixels = 29
)

type finish uint8

const (
	rest finish = iota
	hover
	pressed
	finishCount
)

type specimen struct {
	name  string
	image ui.Image
	skin  ui.NineSlice
}

type enamel struct {
	name             string
	rim, satin, well color.NRGBA
}

var finishes = [finishCount]enamel{
	{"Rest", color.NRGBA{R: 175, G: 160, B: 252}, color.NRGBA{R: 73, G: 62, B: 128}, color.NRGBA{R: 37, G: 31, B: 70}},
	{"Hover", color.NRGBA{R: 171, G: 250, B: 229}, color.NRGBA{R: 43, G: 111, B: 108}, color.NRGBA{R: 20, G: 55, B: 62}},
	{"Pressed", color.NRGBA{R: 249, G: 174, B: 135}, color.NRGBA{R: 114, G: 56, B: 66}, color.NRGBA{R: 67, G: 30, B: 49}},
}

func newSpecimens() ([finishCount]specimen, error) {
	var samples [finishCount]specimen
	sheet, err := ui.NewImage(drawSheet())
	if err != nil {
		return samples, fmt.Errorf("nineslice: create enamel sheet: %w", err)
	}
	insets := ui.SliceInsets{Left: capPixels, Top: edgePixels, Right: capPixels, Bottom: edgePixels}
	for i, palette := range finishes {
		top := i * cellHeight
		view, err := sheet.Region(image.Rect(0, top, cellWidth, top+cellHeight))
		if err != nil {
			return samples, fmt.Errorf("nineslice: select %s row: %w", palette.name, err)
		}
		skin, err := ui.NewNineSlice(view, insets, assetScale)
		if err != nil {
			return samples, fmt.Errorf("nineslice: create %s skin: %w", palette.name, err)
		}
		samples[i] = specimen{name: palette.name, image: view, skin: skin}
	}
	return samples, nil
}

// drawSheet makes one 211 × 177 atlas. The artwork is mirrored into the two
// caps; no engraved detail straddles the strips that stretch.
func drawSheet() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, cellWidth, cellHeight*int(finishCount)))
	for i, palette := range finishes {
		for y := range cellHeight {
			for x := range cellWidth {
				img.Set(x, i*cellHeight+y, palette.pixel(float64(x)+0.5, float64(y)+0.5))
			}
		}
	}
	return img
}

func (e enamel) pixel(x, y float64) color.NRGBA {
	// Signed distance to a rounded capsule gives coverage for the transparent
	// corners and the depth of each inset bevel.
	const radius = 17.0
	capX := min(x, cellWidth-x)
	edgeY := min(y, cellHeight-y)
	dx, dy := radius-capX, radius-edgeY
	depth := radius - (math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0))
	if depth <= 0 {
		return color.NRGBA{}
	}

	// Keep the middle row and its neighbors flat so a tall stretch does not
	// magnify a highlight or a seam. The upper bevel catches more light.
	light := 0.18 + 0.72*unit((27-y)/24)
	ink := mix(e.well, e.satin, light)
	switch {
	case depth < 1:
		ink = e.well
	case depth < 2.8:
		ink = mix(e.satin, e.rim, 0.32+0.58*light)
	case depth < 4:
		ink = mix(e.well, e.rim, 0.12)
	case depth < 5.2:
		ink = mix(ink, e.rim, 0.24+0.33*light)
	}

	// Two engraved lozenges and pinpricks sit entirely on the cap side of
	// the cut lines. Mirroring keeps their spacing symmetric after cropping.
	diamond := math.Abs(capX-21)*0.82 + math.Abs(edgeY-18)*1.12
	outline := unit(1.25 - math.Abs(diamond-4.1))
	pin := unit(1.6 - math.Hypot(capX-31, edgeY-18))
	ink = mix(ink, e.rim, max(0.82*outline, 0.58*pin))
	ink.A = uint8(255 * unit(depth))
	return ink
}

func unit(v float64) float64 { return min(1, max(0, v)) }

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	blend := func(x, y uint8) uint8 { return uint8(math.Round((1-t)*float64(x) + t*float64(y))) }
	return color.NRGBA{R: blend(a.R, b.R), G: blend(a.G, b.G), B: blend(a.B, b.B)}
}
