package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Clip intersection", func() {
	It("intersects nested clips", func() {
		parent := NewPaintContext(Point{})
		parent.SetClip(Rect{Width: 100, Height: 100})
		child := parent.Child(Point{X: 10, Y: 10})
		child.SetClip(Rect{X: 20, Y: 20, Width: 100, Height: 100})
		grandchild := child.Child(Point{X: 5, Y: 5})
		grandchild.Add(PaintCommand{Type: PaintRect, Rect: Rect{Width: 10, Height: 10}})
		commands := grandchild.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(*commands[0].Clip).To(Equal(Rect{X: 30, Y: 30, Width: 70, Height: 70}))
	})
})
