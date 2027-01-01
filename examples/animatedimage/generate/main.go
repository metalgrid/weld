// Command generate creates the original animation used by the example.
package main

import (
	"image"
	"image/color"
	"image/gif"
	"log"
	"os"
)

func main() {
	palette := color.Palette{color.RGBA{18, 30, 48, 255}, color.RGBA{48, 71, 94, 255}, color.RGBA{112, 230, 205, 255}, color.RGBA{255, 195, 115, 255}}
	anim := &gif.GIF{LoopCount: 0, Delay: []int{12, 24, 40, 18}}
	for frame := range 4 {
		img := image.NewPaletted(image.Rect(0, 0, 192, 128), palette)
		for y := range 128 {
			for x := range 192 {
				idx := uint8(0)
				if y >= 98 || (x%32 == 0 && y > 18 && y < 98) {
					idx = 1
				}
				dx, dy := x-(39+frame*38), y-62
				if dx*dx+dy*dy < 18*18 {
					idx = 2
				}
				if dx*dx+dy*dy < 6*6 {
					idx = 3
				}
				img.SetColorIndex(x, y, idx)
			}
		}
		anim.Image = append(anim.Image, img)
	}
	f, err := os.Create("assets/orbit.gif")
	if err != nil {
		log.Fatal(err)
	}
	if err := gif.EncodeAll(f, anim); err != nil {
		f.Close()
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
