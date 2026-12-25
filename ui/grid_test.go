package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Grid", func() {
	It("visits input children in declaration order and honors early stop", func() {
		first := &fixedElement{id: "first"}
		second := &fixedElement{id: "second"}
		grid := NewGrid("grid", 2, 1,
			GridCell{Element: first, Row: 1},
			GridCell{Element: second, Row: 0},
		)
		var visited []Element
		grid.InputChildren(func(child Element, visible bool) bool {
			Expect(visible).To(BeTrue())
			visited = append(visited, child)
			return false
		})
		Expect(visited).To(Equal([]Element{first}))
	})
	It("places cells in equal tracks", func() {
		first := &fixedElement{id: ID("first"), size: Size{Width: 10, Height: 20}}
		second := &fixedElement{id: ID("second"), size: Size{Width: 20, Height: 10}}
		third := &fixedElement{id: ID("third"), size: Size{Width: 30, Height: 10}}
		fourth := &fixedElement{id: ID("fourth"), size: Size{Width: 10, Height: 30}}
		grid := NewGrid(ID("grid"), 2, 2,
			GridCell{Element: first, Row: 0, Column: 0},
			GridCell{Element: second, Row: 0, Column: 1},
			GridCell{Element: third, Row: 1, Column: 0},
			GridCell{Element: fourth, Row: 1, Column: 1},
		)
		size, err := grid.Layout(nil, Constraints{Max: Size{Width: 200, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 200, Height: 100}))

		context := NewPaintContext(Point{})
		grid.Paint(context)
		commands := context.Commands()
		Expect(commands).To(HaveLen(4))
		Expect(commands[1].Rect.X).To(Equal(float32(100)))
		Expect(commands[2].Rect.Y).To(Equal(float32(50)))
	})

	It("sizes tracks to content when requested", func() {
		first := &fixedElement{id: ID("first"), size: Size{Width: 10, Height: 20}}
		second := &fixedElement{id: ID("second"), size: Size{Width: 20, Height: 10}}
		third := &fixedElement{id: ID("third"), size: Size{Width: 30, Height: 10}}
		fourth := &fixedElement{id: ID("fourth"), size: Size{Width: 10, Height: 30}}
		grid := NewGrid(ID("grid"), 2, 2,
			GridCell{Element: first, Row: 0, Column: 0},
			GridCell{Element: second, Row: 0, Column: 1},
			GridCell{Element: third, Row: 1, Column: 0},
			GridCell{Element: fourth, Row: 1, Column: 1},
		).FitContent()
		size, err := grid.Layout(nil, Constraints{Max: Size{Width: 200, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 50, Height: 50}))

		context := NewPaintContext(Point{})
		grid.Paint(context)
		commands := context.Commands()
		Expect(commands[1].Rect.X).To(Equal(float32(30)))
		Expect(commands[2].Rect.Y).To(Equal(float32(20)))
	})

	It("rejects out-of-range cells", func() {
		element := &fixedElement{id: ID("element"), size: Size{Width: 10, Height: 10}}
		grid := NewGrid(ID("grid"), 1, 1, GridCell{Element: element, Row: 1, Column: 0})
		_, err := grid.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).To(MatchError(ContainSubstring("invalid row")))
	})
})
