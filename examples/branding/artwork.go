package main

import (
	"fmt"
	"image"
	"image/color"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

var (
	cursorHotspot = image.Pt(4, 11) // Logical pixels, even for the 2× raster.
	ink           = color.RGBA{R: 12, G: 23, B: 32, A: 255}
	ivory         = color.RGBA{R: 255, G: 235, B: 194, A: 255}
	mint          = color.RGBA{R: 107, G: 244, B: 196, A: 255}
)

type cursorArt struct {
	kind ui.Cursor
	name string
}

func cursorArtwork() [2]cursorArt {
	return [...]cursorArt{{ui.CursorDefault, "default"}, {ui.CursorPointer, "pointer"}}
}

func (a cursorArt) cursorImage() (weld.CursorImage, error) {
	regular, err := ui.NewImage(a.raster(1))
	if err != nil {
		return weld.CursorImage{}, fmt.Errorf("branding: create %s cursor: %w", a.name, err)
	}
	highDPI, err := ui.NewImage(a.raster(2))
	if err != nil {
		return weld.CursorImage{}, fmt.Errorf("branding: create %s cursor at 2×: %w", a.name, err)
	}
	return weld.CursorImage{Image: regular, Image2x: highDPI, Hotspot: cursorHotspot}, nil
}

func (a cursorArt) raster(scale int) *image.RGBA {
	const size = 28
	c := canvas{image.NewRGBA(image.Rect(0, 0, size*scale, size*scale)), cursorHotspot, scale}
	p := image.Pt
	// The tip of each silhouette is (0,0) relative to the hotspot. Draw the
	// edges on the target grid, not by doubling pixels from the 1× image.
	if a.kind == ui.CursorDefault {
		c.fill(ink, p(9, -4), p(19, -4), p(19, 4), p(9, 4))
		c.fill(ink, p(0, 0), p(12, -9), p(12, 9))
		c.fill(ivory, p(9, -2), p(17, -2), p(17, 2), p(9, 2))
		c.fill(ivory, p(0, 0), p(10, -6), p(10, 6))
	} else {
		c.fill(ink, p(0, 0), p(7, -6), p(17, -6), p(21, 0), p(17, 6), p(7, 6))
		c.fill(mint, p(0, 0), p(8, -4), p(16, -4), p(19, 0), p(16, 4), p(8, 4))
		c.fill(ink, p(9, 0), p(12, -2), p(15, 0), p(12, 2))
	}
	return c.pixels
}

func beaconIcon() *image.RGBA {
	c := canvas{pixels: image.NewRGBA(image.Rect(0, 0, 48, 48)), scale: 1}
	p := image.Pt
	c.fill(ink, p(13, 2), p(34, 2), p(45, 13), p(45, 34), p(34, 45), p(13, 45), p(2, 34), p(2, 13))
	c.fill(mint, p(7, 24), p(23, 8), p(39, 24), p(23, 40))
	c.fill(ink, p(17, 24), p(23, 18), p(29, 24), p(23, 30))
	c.fill(ivory, p(21, 24), p(23, 22), p(25, 24), p(23, 26))
	return c.pixels
}

type canvas struct {
	pixels *image.RGBA
	origin image.Point
	scale  int
}

// fill draws a convex, clockwise polygon, including pixels on its edges.
func (c canvas) fill(paint color.RGBA, points ...image.Point) {
	for i, p := range points {
		points[i] = p.Add(c.origin).Mul(c.scale)
	}
	for y := range c.pixels.Bounds().Dy() {
		for x := range c.pixels.Bounds().Dx() {
			inside := true
			for i, p := range points {
				edge := points[(i+1)%len(points)].Sub(p)
				if edge.X*(y-p.Y) < edge.Y*(x-p.X) {
					inside = false
					break
				}
			}
			if inside {
				c.pixels.SetRGBA(x, y, paint)
			}
		}
	}
}
