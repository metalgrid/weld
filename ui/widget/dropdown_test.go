package widget

import (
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

	ginkgo.It("ignores preedit in both the open dropdown and its focused search field", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		state.Select(1)
		calls := 0
		dropdown := NewDropdown(ui.ID("search"), []string{"Alpha", "Beta", "Alpine"}, state, DefaultStyle(), func(int) { calls++ }, true)
		router := ui.Router{}
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.input)).To(Succeed())
		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})
		Expect(err).NotTo(HaveOccurred())

		for _, id := range []ui.ID{dropdown.ID(), dropdown.input.ID()} {
			Expect(router.Focus(id)).To(Succeed())
			Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "pha", EditStart: 3})).To(BeFalse())
			Expect(state.SearchText()).To(Equal("Al"))
			Expect(dropdown.filtered).To(Equal([]int{0, 2}))
			Expect(state.Selected()).To(Equal(1))
			Expect(state.Open()).To(BeTrue())
			Expect(calls).To(BeZero())
		}

		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "pha"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Alpha"))
		Expect(dropdown.filtered).To(Equal([]int{0}))
	})

	ginkgo.It("applies dropdown styles before layout", func() {
		dropdown := NewDropdown(ui.ID("styled"), []string{"One"}, NewDropdownState(), DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 300}}
		initial, err := dropdown.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		sheet, err := ui.ParseStyleSheet(`dropdown { padding: 14; }`)
		Expect(err).NotTo(HaveOccurred())
		styled, err := dropdown.Layout(&ui.LayoutContext{StyleSheet: sheet}, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(styled.Width).To(BeNumerically(">", initial.Width))
	})

	ginkgo.It("rejects a missing external state", func() {
		dropdown := NewDropdown(ui.ID("missing"), []string{"One"}, nil, DefaultStyle(), nil)
		_, err := dropdown.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 300}})
		Expect(err).To(MatchError(ContainSubstring("dropdown state is required")))
	})
})
