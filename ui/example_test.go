package ui_test

import (
	"fmt"
	"image"

	"github.com/metalgrid/weld/ui"
)

func ExampleRect_Contains() {
	bounds := ui.Rect{X: 10, Y: 20, Width: 30, Height: 40}
	fmt.Println(bounds.Contains(ui.Point{X: 10, Y: 20}))
	fmt.Println(bounds.Contains(ui.Point{X: 40, Y: 20}))
	// Output:
	// true
	// false
}

func ExampleSize_Constrain() {
	available := ui.Constraints{
		Min: ui.Size{Width: 20, Height: 10},
		Max: ui.Size{Width: 100, Height: 60},
	}
	size := (ui.Size{Width: 120, Height: 5}).Constrain(available)
	fmt.Println(size.Width, size.Height)
	// Output: 100 10
}

func ExampleNewCoordinates() {
	coords, err := ui.NewCoordinates(ui.Size{Width: 100, Height: 50}, image.Pt(200, 150))
	if err != nil {
		panic(err)
	}
	pixel, ok := coords.ToPhysical(ui.Point{X: 25, Y: 10})
	fmt.Println(pixel.X, pixel.Y, ok)
	fmt.Println(coords.PixelClip(ui.Rect{X: 10, Y: 5, Width: 20, Height: 10}))
	// Output:
	// 50 30 true
	// (20,15)-(60,45)
}
