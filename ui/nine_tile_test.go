package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("NineTile", func() {
	It("records a nine-slice paint command", func() {
		tile := &NineTile{Path: "panel.png", Slice: Edges{Left: 3, Right: 3, Top: 3, Bottom: 3}}
		context := NewPaintContext(Point{X: 10, Y: 20})
		context.Add(PaintCommand{
			Type:     PaintNineTile,
			Rect:     Rect{Width: 100, Height: 100},
			NineTile: tile,
		})
		commands := context.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Type).To(Equal(PaintNineTile))
		Expect(commands[0].Rect.X).To(Equal(float32(10)))
		Expect(commands[0].NineTile).To(BeIdenticalTo(tile))
	})
})
