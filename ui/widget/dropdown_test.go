package widget

import (
	"fmt"
	"strings"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Dropdown", func() {
	var route func(*ui.Router, ui.Event) bool

	ginkgo.BeforeEach(func() {
		route = func(router *ui.Router, event ui.Event) bool {
			handled, err := router.Route(event)
			Expect(err).NotTo(HaveOccurred())
			return handled
		}
	})

	ginkgo.It("keeps search configuration fixed after tree insertion", func() {
		plain := NewDropdown(ui.ID("plain"), []string{"Alpha", "Beta"}, NewDropdownState(), DefaultStyle(), nil)
		searchable := NewDropdown(ui.ID("searchable"), []string{"Alpha", "Beta"}, NewDropdownState(), DefaultStyle(), nil, true)
		Expect(plain.Searchable()).To(BeFalse())
		Expect(searchable.Searchable()).To(BeTrue())
		Expect(plain.input).To(BeNil())
		Expect(searchable.input).NotTo(BeNil())

		column := ui.NewColumn(ui.ID("dropdown-tree"), plain, searchable)
		router := ui.Router{}
		Expect(router.Register(column)).To(Succeed())
		Expect(router.Register(plain)).To(Succeed())
		Expect(router.Register(searchable)).To(Succeed())
		_, err := column.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 500}})
		Expect(err).NotTo(HaveOccurred())

		plainPoint := ui.Point{X: plain.headerRect.X + 2, Y: plain.headerRect.Y + 2}
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: plain.ID(), Pointer: plainPoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: plain.ID(), Pointer: plainPoint})).To(BeTrue())
		Expect(plain.state.Open()).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "Alpha"})).To(BeFalse())
		Expect(plain.state.SearchText()).To(BeEmpty())

		searchablePoint := ui.Point{X: searchable.headerRect.X + 2, Y: searchable.headerRect.Y + 2}
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: searchable.ID(), Pointer: searchablePoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: searchable.ID(), Pointer: searchablePoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "Alp"})).To(BeTrue())
		Expect(searchable.state.SearchText()).To(Equal("Alp"))
	})

	ginkgo.It("preserves selection, open state, and search across reconstruction", func() {
		state := NewDropdownState()
		state.Select(1)
		state.SetOpen(true)
		state.SetSearchText("alp")
		options := []string{"Alpha", "Beta", "Alpine"}
		first := NewDropdown(ui.ID("first"), options, state, DefaultStyle(), nil, true)
		_, err := first.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 500}})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.filtered).To(Equal([]int{0, 2}))

		second := NewDropdown(ui.ID("second"), options, state, DefaultStyle(), nil, true)
		Expect(second.state).To(BeIdenticalTo(state))
		Expect(second.state.Selected()).To(Equal(1))
		Expect(second.state.Open()).To(BeTrue())
		Expect(second.state.SearchText()).To(Equal("alp"))
		_, err = second.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 500}})
		Expect(err).NotTo(HaveOccurred())
		Expect(second.filtered).To(Equal([]int{0, 2}))
	})

	ginkgo.DescribeTable("bounds its independent search measurement without truncating the filter query", func(open bool) {
		suffix := strings.Repeat("q", 256)
		query := "x" + suffix
		state := NewDropdownState()
		state.SetOpen(open)
		state.SetSearchText(query)
		style := DefaultStyle()
		dropdown := NewDropdown("bounded-search", []string{suffix}, state, style, nil, true)
		// Use a different font size to isolate the parent's measurement from
		// the nested InputBox, whose display window is integrated separately.
		dropdown.input.defaultStyle.FontSize++
		var measured []string
		context := &ui.LayoutContext{Measure: func(text, _ string, fontSize float32) (ui.Size, error) {
			if fontSize == style.FontSize {
				if len(text) > 256 {
					return ui.Size{}, fmt.Errorf("text exceeds 256 bytes: %d", len(text))
				}
				measured = append(measured, text)
			}
			return ui.Size{Width: float32(len(text)), Height: 16}, nil
		}}
		_, err := dropdown.Layout(context, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		Expect(measured).To(Equal([]string{suffix, suffix})) // Option, then search.
		Expect(state.SearchText()).To(Equal(query))
		Expect(dropdown.filtered).To(BeEmpty()) // The visible suffix alone would match.
		Expect(dropdown.inputRect.Height > 0).To(Equal(open))
	},
		ginkgo.Entry("while closed", false),
		ginkgo.Entry("while open", true),
	)

	ginkgo.DescribeTable("clips truncated menu row text without clipping shadows", func(fileTheme bool) {
		state := NewDropdownState()
		state.SetOpen(true)
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 3, Top: 5}
		style.Shadow = &ui.Shadow{Spread: 2}
		dropdown := NewDropdown("clipped", []string{"Alpha"}, state, style, nil)
		layout := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 75, Height: 16}, nil
		}}
		bounds := ui.Size{Width: 100, Height: 45}
		constraints := ui.Constraints{Max: bounds}
		if fileTheme {
			paths := newFileThemePaths(`dropdown { padding: 4px; gap: 0px; }`, "", "")
			Expect(paths.load(dropdown)).Error().NotTo(HaveOccurred())
			Expect(dropdown.Layout(layout, constraints)).To(Equal(bounds))
		} else {
			style.Padding, style.ItemGap = 4, 0
			Expect(dropdown.LayoutResolved(layout, constraints, style)).To(Equal(bounds))
		}

		// Use a translated child and a clip that cuts across the row in both axes.
		root := ui.NewPaintContext(ui.Point{X: 20, Y: 30})
		root.SetClip(ui.Rect{X: 18, Y: 43, Width: 45, Height: 4})
		clipped := root.Child(ui.Point{X: 7, Y: 9})
		unclipped := ui.NewPaintContext(ui.Point{X: 27, Y: 39})
		row := ui.Rect{X: 36, Y: 74, Width: 85, Height: 4}
		text := ui.Rect{X: 40, Y: 68, Width: 75, Height: 16}
		background := ui.Rect{X: 32, Y: 46, Width: 93, Height: 36}
		for _, tc := range []struct {
			paint      *ui.PaintContext
			textClip   ui.Rect
			shadowClip ui.Rect
		}{
			{unclipped, row, background},
			{clipped, ui.Rect{X: 38, Y: 74, Width: 45, Height: 3}, style.Shadow.Bounds(row)},
		} {
			dropdown.Paint(tc.paint)
			Expect(tc.paint.Commands()).To(ContainElements(
				And(HaveField("Type", ui.PaintShadow), HaveField("Rect", background), HaveField("Clip", Equal(new(style.Shadow.Bounds(background))))),
				And(HaveField("Type", ui.PaintShadow), HaveField("Rect", row), HaveField("Clip", Equal(new(tc.shadowClip)))),
				And(HaveField("Type", ui.PaintText), HaveField("Text", "Alpha"), HaveField("Rect", text), HaveField("Clip", Equal(new(tc.textClip)))),
			))
		}
	},
		ginkgo.Entry("with a resolved style", false),
		ginkgo.Entry("with an attached file theme", true),
	)

	ginkgo.It("handles empty options without selecting or panicking", func() {
		for _, searchable := range []bool{false, true} {
			state := NewDropdownState()
			calls := 0
			dropdown := NewDropdown(ui.ID("empty"), nil, state, DefaultStyle(), func(int) { calls++ }, searchable)
			router := ui.Router{}
			Expect(router.Register(dropdown)).To(Succeed())
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("Enter")})).To(BeTrue())
			Expect(state.Open()).To(BeTrue())
			_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 300}})
			Expect(err).NotTo(HaveOccurred())
			Expect(dropdown.filtered).To(BeEmpty())
			Expect(dropdown.rowRects).To(BeEmpty())
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("Enter")})).To(BeTrue())
			Expect(calls).To(Equal(0))
			Expect(state.Selected()).To(Equal(-1))
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("Escape")})).To(BeTrue())
			Expect(state.Open()).To(BeFalse())
		}
	})

	ginkgo.It("opens and closes with the pointer and selects a row with a callback", func() {
		state := NewDropdownState()
		var selected []int
		dropdown := NewDropdown(ui.ID("pointer"), []string{"One", "Two", "Three"}, state, DefaultStyle(), func(index int) {
			selected = append(selected, index)
		})
		router := ui.Router{}
		Expect(router.Register(dropdown)).To(Succeed())
		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		headerPoint := ui.Point{X: dropdown.headerRect.X + 4, Y: dropdown.headerRect.Y + 4}
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(router.Focused()).To(Equal(dropdown.ID()))
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		_, err = dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		Expect(dropdown.rowRects).To(HaveLen(3))
		paintContext := ui.NewPaintContext(ui.Point{})
		dropdown.Paint(paintContext)
		Expect(paintContext.Commands()).NotTo(BeEmpty())

		row := dropdown.rowRects[1]
		rowPoint := ui.Point{X: row.X + row.Width/2, Y: row.Y + row.Height/2}
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: rowPoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: rowPoint})).To(BeTrue())
		Expect(state.Selected()).To(Equal(1))
		Expect(state.Open()).To(BeFalse())
		Expect(selected).To(Equal([]int{1}))

		_, err = dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(state.Open()).To(BeFalse())
	})

	ginkgo.It("opens, navigates, selects, and closes with the keyboard", func() {
		state := NewDropdownState()
		var selected []int
		dropdown := NewDropdown(ui.ID("keyboard"), []string{"One", "Two", "Three"}, state, DefaultStyle(), func(index int) {
			selected = append(selected, index)
		})
		router := ui.Router{}
		Expect(router.Register(dropdown)).To(Succeed())
		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("ArrowDown")})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		Expect(state.activeIndex()).To(Equal(0))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("ArrowDown")})).To(BeTrue())
		Expect(state.activeIndex()).To(Equal(1))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("Enter")})).To(BeTrue())
		Expect(state.Selected()).To(Equal(1))
		Expect(state.Open()).To(BeFalse())
		Expect(selected).To(Equal([]int{1}))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("Enter")})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		Expect(state.activeIndex()).To(Equal(1))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.ID(), Key: ui.Key("Escape")})).To(BeTrue())
		Expect(state.Open()).To(BeFalse())
	})

	ginkgo.It("filters case-insensitively while focused text input and backspace edit the query", func() {
		state := NewDropdownState()
		calls := 0
		dropdown := NewDropdown(ui.ID("search"), []string{"Alpha", "Beta", "Alpine", "Gamma"}, state, DefaultStyle(), func(int) { calls++ }, true)
		router := ui.Router{}
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.input)).To(Succeed())
		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		headerPoint := ui.Point{X: dropdown.headerRect.X + 4, Y: dropdown.headerRect.Y + 4}
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(router.Focused()).To(Equal(dropdown.ID()))

		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "ALP"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("ALP"))
		Expect(dropdown.filtered).To(Equal([]int{0, 2}))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: ui.Key("Backspace")})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("AL"))
		Expect(dropdown.filtered).To(Equal([]int{0, 2}))
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "x"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("ALx"))
		Expect(dropdown.filtered).To(BeEmpty())
		_, err = dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		Expect(dropdown.rowRects).To(BeEmpty())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: ui.Key("Enter")})).To(BeTrue())
		Expect(calls).To(Equal(0))
		Expect(state.Selected()).To(Equal(-1))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: dropdown.input.ID(), Key: ui.Key("Escape")})).To(BeTrue())
		Expect(state.Open()).To(BeFalse())
	})

	ginkgo.DescribeTable("inserts repeated spaces only on commit while open search has focus", func(nestedFocus bool) {
		state := NewDropdownState()
		var selected []int
		dropdown := NewDropdown("search", []string{"A   B", "AB"}, state, DefaultStyle(), func(index int) {
			selected = append(selected, index)
		}, true)
		input := dropdown.SearchInput()
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(input)).To(Succeed())
		focus := dropdown.ID()
		Expect(router.Focus(focus)).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventKeyUp, Key: "Space"})).To(BeFalse())
		if nestedFocus {
			focus = input.ID()
			Expect(router.Focus(focus)).To(Succeed())
		}
		intent := ui.TextInputIntent{Owner: dropdown.ID(), Mode: ui.TextInputText}
		Expect(router.TextInput()).To(Equal(intent))
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "A"})).To(BeTrue())

		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 400}}
		layout := &ui.LayoutContext{Shape: func(text, _ string, _ float32) (ui.TextGeometry, error) {
			return ui.TextGeometry{
				Size:     ui.Size{Width: 14 + 6*float32(len(text)-1), Height: 20},
				EndCaret: ui.Rect{X: 14, Y: 2, Height: 16},
			}, nil
		}}
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		dropdown.Paint(paint)
		initial, ok := paint.TextInputArea(dropdown.ID())
		Expect(ok).To(BeTrue())

		for i, key := range []ui.Key{"Space", "Space", " "} {
			query := "A" + strings.Repeat(" ", i)
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: key})).To(BeTrue())
			Expect(state.Open()).To(BeTrue())
			Expect(state.SearchText()).To(Equal(query), "key-down must not insert text")
			Expect(selected).To(BeEmpty())
			Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: " "})).To(BeTrue())
			Expect(route(&router, ui.Event{Type: ui.EventKeyUp, Key: key})).To(BeFalse())
			Expect(state.SearchText()).To(Equal(query + " "))
			Expect(state.Open()).To(BeTrue())
			Expect(router.Focused()).To(Equal(focus))
			Expect(router.TextInput()).To(Equal(intent))
			Expect(dropdown.filtered).To(Equal([]int{0}))

			Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			dropdown.Paint(paint)
			Expect(paintedText(paint.Commands())).To(ContainElement(query + " "))
			area, ok := paint.TextInputArea(dropdown.ID())
			Expect(ok).To(BeTrue())
			Expect(area.Cursor).To(Equal(initial.Cursor + 6*float32(i+1)))
			Expect(paint.Commands()).To(ContainElement(And(HaveField("Type", ui.PaintRect),
				HaveField("Rect", And(HaveField("X", area.Cursor), HaveField("Width", float32(1)), HaveField("Height", float32(16)))))))
		}
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(selected).To(Equal([]int{0}))
		Expect(state.Open()).To(BeFalse())
	}, ginkgo.Entry("with dropdown focus", false), ginkgo.Entry("with nested search focus", true))

	ginkgo.DescribeTable("uses Space to select a menu option when search is not active", func(searchable bool) {
		state := NewDropdownState()
		dropdown := NewDropdown("menu", []string{"Alpha"}, state, DefaultStyle(), nil, searchable)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		if searchable {
			input := dropdown.SearchInput()
			Expect(router.Register(input)).To(Succeed())
			Expect(router.SetDisabled(input.ID(), true)).To(Succeed())
		}
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: " "})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		Expect(router.TextInput()).To(BeZero())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(BeTrue())
		Expect(state.Selected()).To(Equal(0))
		Expect(state.Open()).To(BeFalse())
	}, ginkgo.Entry("in a nonsearchable menu", false), ginkgo.Entry("with a disabled search input", true))

	ginkgo.It("requests text for an open search and stops when the field or its parent is disabled", func() {
		state := NewDropdownState()
		dropdown := NewDropdown("search", []string{"Alpha"}, state, DefaultStyle(), nil, true)
		var router ui.Router
		input := dropdown.SearchInput()
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(router.TextInput()).To(BeZero())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(router.TextInput()).To(Equal(ui.TextInputIntent{Owner: dropdown.ID(), Mode: ui.TextInputText}))

		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		rect := dropdown.inputRect
		origin := dropdown.style.contentOrigin()
		pointer := ui.Point{X: origin.X + rect.X + rect.Width/2, Y: origin.Y + rect.Y + rect.Height/2}
		for _, typ := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
			Expect(route(&router, ui.Event{Type: typ, Target: dropdown.ID(), Pointer: pointer})).To(BeTrue())
			Expect(router.Focused()).To(Equal(input.ID()))
			Expect(router.TextInput()).To(Equal(ui.TextInputIntent{Owner: dropdown.ID(), Mode: ui.TextInputText}))
		}

		Expect(router.SetDisabled(dropdown.ID(), true)).To(Succeed())
		Expect(router.TextInput()).To(BeZero())
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "Al"})).To(BeFalse())
		Expect(state.SearchText()).To(BeEmpty())
		Expect(router.SetDisabled(dropdown.ID(), false)).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "Al"})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Escape"})).To(BeTrue())
		Expect(router.TextInput()).To(BeZero())
		Expect(state.SearchText()).To(Equal("Al"))

		state.SetOpen(true)
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(router.SetDisabled(input.ID(), true)).To(Succeed())
		Expect(router.TextInput()).To(BeZero())
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "pha"})).To(BeFalse())
		Expect(state.SearchText()).To(Equal("Al"))
	})

	ginkgo.DescribeTable("returns search focus to the dropdown on keyboard close",
		func(key ui.Key, selected int) {
			state := NewDropdownState()
			dropdown := NewDropdown("search", []string{"Alpha"}, state, DefaultStyle(), nil, true)
			input := dropdown.SearchInput()
			var router ui.Router
			Expect(router.Register(dropdown)).To(Succeed())
			Expect(router.Register(input)).To(Succeed())
			Expect(router.Focus(dropdown.ID())).To(Succeed())
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
			Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: input.ID()})).To(BeTrue())
			Expect(router.Focused()).To(Equal(input.ID()))
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: key})).To(BeTrue())
			Expect(state.Open()).To(BeFalse())
			Expect(state.Selected()).To(Equal(selected))
			Expect(router.Focused()).To(Equal(dropdown.ID()))
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
			Expect(state.Open()).To(BeTrue())
		},
		ginkgo.Entry("Escape", ui.Key("Escape"), -1),
		ginkgo.Entry("selection with Enter", ui.Key("Enter"), 0),
	)

	ginkgo.It("does not return focus to a dropdown disabled by its selection callback", func() {
		var router ui.Router
		state := NewDropdownState()
		dropdown := NewDropdown("search", []string{"Alpha"}, state, DefaultStyle(), func(int) {
			Expect(router.SetDisabled("search", true)).To(Succeed())
		}, true)
		input := dropdown.SearchInput()
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(router.Focus(input.ID())).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(state.Open()).To(BeFalse())
		Expect(router.Focused()).NotTo(Equal(dropdown.ID()))
		Expect(router.TextInput()).To(BeZero())
	})

	ginkgo.It("uses the dropdown as the focus target when search is not registered", func() {
		state := NewDropdownState()
		dropdown := NewDropdown("search", []string{"Alpha"}, state, DefaultStyle(), nil, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())
		rect := dropdown.inputRect
		origin := dropdown.style.contentOrigin()
		pointer := ui.Point{X: origin.X + rect.X + rect.Width/2, Y: origin.Y + rect.Y + rect.Height/2}
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: pointer})).To(BeTrue())
		Expect(router.Focused()).To(Equal(dropdown.ID()))
		Expect(router.TextInput()).To(Equal(ui.TextInputIntent{Owner: dropdown.ID(), Mode: ui.TextInputText}))
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "Al"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Al"))
	})

	ginkgo.It("displays one shared preedit across dropdown and search focus without filtering until commit", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		state.Select(1)
		calls := 0
		dropdown := NewDropdown(ui.ID("search"), []string{"Alpha", "Beta", "Alpine"}, state, DefaultStyle(), func(int) { calls++ }, true)
		router := ui.Router{}
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.input)).To(Succeed())
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "p日", EditStart: 1, EditLength: 1})).To(BeTrue())
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Alp日"))

		Expect(router.Focus(dropdown.input.ID())).To(Succeed())
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Alp日"))
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Target: dropdown.ID(), Text: "stale"})).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "ぴね"})).To(BeTrue())
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Alぴね"))
		Expect(state.SearchText()).To(Equal("Al"))
		Expect(dropdown.filtered).To(Equal([]int{0, 2}))
		Expect(state.Selected()).To(Equal(1))
		Expect(state.Open()).To(BeTrue())
		Expect(calls).To(BeZero())

		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Alぴね"))
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "pha"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Alpha"))
		Expect(dropdown.filtered).To(Equal([]int{0}))
		Expect(dropdown.input.currentPreedit()).To(BeZero())
		Expect(calls).To(BeZero())
	})

	ginkgo.DescribeTable("keeps search and option keys in the active composition", func(focusSearch bool) {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		var selections []int
		dropdown := NewDropdown("search", []string{"Alpha", "Alpine", "Beta"}, state, DefaultStyle(), func(index int) {
			selections = append(selections, index)
		}, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.input)).To(Succeed())
		focus := dropdown.ID()
		if focusSearch {
			focus = dropdown.input.ID()
		}
		Expect(router.Focus(focus)).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "ぴ"})).To(BeTrue())
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Alぴ"))

		for _, key := range []ui.Key{"Backspace", "ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight", "Enter", "Space", " "} {
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: key})).To(BeTrue(), "key %q", key)
			Expect(state.SearchText()).To(Equal("Al"), "key %q", key)
			Expect(dropdown.filtered).To(Equal([]int{0, 1}), "key %q", key)
			Expect(state.activeIndex()).To(Equal(0), "key %q", key)
			Expect(state.Open()).To(BeTrue(), "key %q", key)
			Expect(selections).To(BeEmpty(), "key %q", key)
		}
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Alぴ"))
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "pine"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Alpine"))
		Expect(dropdown.filtered).To(Equal([]int{1}))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(selections).To(Equal([]int{1}))
	},
		ginkgo.Entry("with dropdown focus", false),
		ginkgo.Entry("with nested search focus", true),
	)

	ginkgo.It("backspaces the query after an external close and reopen without a layout", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		dropdown := NewDropdown("search", []string{"Alpha", "Beta"}, state, DefaultStyle(), nil, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "変"})).To(BeTrue())

		state.SetOpen(false)
		state.SetOpen(true)
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("A"))
		Expect(dropdown.filtered).To(Equal([]int{0, 1}))
	})

	ginkgo.DescribeTable("drops stale search composition when ownership ends", func(endComposition func(*ui.Router, *Dropdown)) {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		dropdown := NewDropdown("search", []string{"Alpha", "Beta"}, state, DefaultStyle(), nil, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.input)).To(Succeed())
		Expect(router.Focus(dropdown.input.ID())).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "変"})).To(BeTrue())
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Al変"))

		endComposition(&router, dropdown)
		state.SetOpen(true)
		paint := ui.NewPaintContext(ui.Point{})
		dropdown.Paint(paint)
		Expect(paintedText(paint.Commands())).NotTo(ContainElement("Al変"))
		Expect(router.SetDisabled(dropdown.ID(), false)).To(Succeed())
		Expect(router.SetDisabled(dropdown.input.ID(), false)).To(Succeed())
		Expect(router.Focus(dropdown.input.ID())).To(Succeed())
		Expect(paintedText(paintCommandsForWidget(dropdown))).To(ContainElement("Al"))
		Expect(dropdown.input.currentPreedit()).To(BeZero())
		Expect(state.SearchText()).To(Equal("Al"))
	},
		ginkgo.Entry("cancel event", func(router *ui.Router, _ *Dropdown) {
			Expect(route(router, ui.Event{Type: ui.EventTextEditing})).To(BeTrue())
		}),
		ginkgo.Entry("blur", func(router *ui.Router, dropdown *Dropdown) {
			router.Blur()
			Expect(route(router, ui.Event{Type: ui.EventTextEditing, Target: dropdown.input.ID(), Text: "stale"})).To(BeFalse())
		}),
		ginkgo.Entry("Escape closes the menu", func(router *ui.Router, dropdown *Dropdown) {
			Expect(route(router, ui.Event{Type: ui.EventKeyDown, Key: "Escape"})).To(BeTrue())
			Expect(dropdown.state.Open()).To(BeFalse())
			Expect(router.Focused()).To(Equal(dropdown.ID()))
			Expect(route(router, ui.Event{Type: ui.EventTextEditing, Text: "stale"})).To(BeFalse())
		}),
		ginkgo.Entry("external close", func(_ *ui.Router, dropdown *Dropdown) {
			dropdown.state.SetOpen(false)
		}),
		ginkgo.Entry("parent disable", func(router *ui.Router, dropdown *Dropdown) {
			Expect(router.SetDisabled(dropdown.ID(), true)).To(Succeed())
			Expect(route(router, ui.Event{Type: ui.EventTextEditing, Text: "stale"})).To(BeFalse())
		}),
		ginkgo.Entry("child disable while the parent remains focused", func(router *ui.Router, dropdown *Dropdown) {
			Expect(router.Focus(dropdown.ID())).To(Succeed())
			Expect(router.SetDisabled(dropdown.input.ID(), true)).To(Succeed())
			Expect(route(router, ui.Event{Type: ui.EventTextEditing, Text: "stale"})).To(BeFalse())
		}),
	)

	ginkgo.It("applies dropdown styles before layout", func() {
		dropdown := NewDropdown(ui.ID("styled"), []string{"One"}, NewDropdownState(), DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 300}}
		initial, err := dropdown.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		paths := newFileThemePaths(`dropdown { padding: 14px; }`, "", "")
		Expect(paths.load(dropdown)).Error().NotTo(HaveOccurred())
		styled, err := dropdown.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(styled.Width).To(BeNumerically(">", initial.Width))
	})

	ginkgo.It("restores constructor styles for both the dropdown and its owned editor", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		defaults := DefaultStyle()
		defaults.Margin = ui.Edges{Left: 7, Top: 3}
		dropdown := NewDropdown("search", []string{"Alpha"}, state, defaults, nil, true)
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 300}}
		initial, err := dropdown.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())

		style := defaults
		style.Padding = 5
		style.FontSize = 21
		Expect(dropdown.LayoutResolved(nil, constraints, style)).Error().NotTo(HaveOccurred())
		Expect(dropdown.style).To(Equal(style))
		searchStyle := style
		searchStyle.Margin = ui.Edges{}
		Expect(dropdown.input.style).To(Equal(searchStyle))
		Expect(dropdown.input.resolved).To(BeTrue())
		Expect(dropdown.LayoutResolved(nil, constraints, Style{})).Error().To(MatchError(ContainSubstring("font size must be positive")))

		Expect(dropdown.Layout(nil, constraints)).To(Equal(initial))
		Expect(dropdown.style).To(Equal(defaults))
		searchDefaults := defaults
		searchDefaults.Margin = ui.Edges{}
		Expect(dropdown.input.style).To(Equal(searchDefaults))
		Expect(dropdown.input.resolved).To(BeFalse())
	})

	ginkgo.It("keeps the focused search, preedit and menu routing across typed geometry changes", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		state.Select(2)
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 16, Left: 20}
		var selections []int
		dropdown := NewDropdown("search", []string{"Alpha", "Alpine", "Beta"}, state, style, func(index int) {
			selections = append(selections, index)
		}, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.SearchInput())).To(Succeed())
		layout := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			return ui.Size{Width: float32(len([]rune(text))) * fontSize / 2, Height: fontSize}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 300}}
		first, err := dropdown.Layout(layout, constraints)
		Expect(err).NotTo(HaveOccurred())
		inputPoint := ui.Point{X: style.Margin.Left + dropdown.inputRect.X + dropdown.inputRect.Width - 1, Y: style.Margin.Top + dropdown.inputRect.Y + 1}
		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: inputPoint})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: inputPoint})).To(BeTrue())
		Expect(router.Focused()).To(Equal(dropdown.SearchInput().ID()))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "ArrowDown"})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "日", EditLength: 1})).To(BeTrue())

		style.Padding, style.ItemGap, style.FontSize = 11, 12, 22
		style.TextColor = ui.Color{R: 220, A: 255}
		style.SelectionColor = ui.Color{B: 120, A: 255}
		second, err := dropdown.LayoutResolved(layout, constraints, style)
		Expect(err).NotTo(HaveOccurred())
		Expect(second.Height).To(BeNumerically(">", first.Height))
		Expect(dropdown.headerRect.Height).To(Equal(float32(44)))
		Expect(dropdown.inputRect.Height).To(Equal(float32(44)))
		Expect(router.Focused()).To(Equal(dropdown.SearchInput().ID()))
		Expect(state.Open()).To(BeTrue())
		Expect(state.Selected()).To(Equal(2))
		Expect(state.activeIndex()).To(Equal(1))
		Expect(state.SearchText()).To(Equal("Al"))
		Expect(dropdown.filtered).To(Equal([]int{0, 1}))

		paint := ui.NewPaintContext(ui.Point{})
		dropdown.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(
			HaveField("Text", "Al日"), HaveField("Color", style.TextColor), HaveField("FontSize", style.FontSize),
		)))
		area, ok := paint.TextInputArea(dropdown.ID())
		Expect(ok).To(BeTrue())
		wantBounds := dropdown.inputRect
		wantBounds.X += style.Margin.Left
		wantBounds.Y += style.Margin.Top
		Expect(area.Bounds).To(Equal(wantBounds))

		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		Expect(selections).To(BeEmpty())
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "pine"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Alpine"))
		Expect(dropdown.filtered).To(Equal([]int{1}))
		Expect(dropdown.input.currentPreedit()).To(BeZero())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(selections).To(Equal([]int{1}))
		Expect(state.Open()).To(BeFalse())
		Expect(router.Focused()).To(Equal(dropdown.ID()))
	})

	ginkgo.It("rejects a missing external state", func() {
		dropdown := NewDropdown(ui.ID("missing"), []string{"One"}, nil, DefaultStyle(), nil)
		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 300}})
		Expect(err).To(MatchError(ContainSubstring("dropdown state is required")))
	})
})
