package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Dropdown pointer feedback", func() {
	var router ui.Router
	var menu *Dropdown
	var state *DropdownState
	var commits []int
	var style Style
	var bounds ui.Constraints
	ginkgo.BeforeEach(func() {
		router = ui.Router{}
		state = NewDropdownState()
		state.Select(0)
		commits = nil
		style = DefaultStyle()
		style.BorderRadius = 16
		style.Padding = 6
		style.Margin = ui.Edges{Left: 11, Top: 7}
		bounds = ui.Constraints{Min: ui.Size{Width: 256, Height: 40}, Max: ui.Size{Width: 256, Height: 220}}
	})
	mount := func(search bool) {
		menu = NewDropdown("session", []string{"Harbor", "Summit", "Harbor East"}, state, style, func(n int) { commits = append(commits, n) }, search)
		Expect(router.Register(menu)).To(Succeed())
		if search {
			Expect(router.Register(menu.SearchInput())).To(Succeed())
		}
	}
	layout := func() { Expect(menu.Layout(nil, bounds)).Error().NotTo(HaveOccurred()) }
	point := func(rect ui.Rect) ui.Point {
		return ui.Point{X: style.Margin.Left + rect.X + rect.Width/2, Y: style.Margin.Top + rect.Y + rect.Height/2}
	}
	send := func(kind ui.EventType, where ui.Point) bool {
		handled, err := router.Route(ui.Event{Target: menu.ID(), Type: kind, Pointer: where})
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	key := func(k ui.Key) { Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: k})).To(BeTrue()) }
	ginkgo.It("tints the closed plain host without changing its text, bounds, focus or selection", func() {
		mount(false)
		layout()
		idle := hostPaintCommands(menu)
		send(ui.EventPointerMove, point(menu.headerRect))
		layout()
		hovered := hostPaintCommands(menu)
		Expect(hovered).NotTo(Equal(idle))
		Expect(hovered).To(HaveLen(len(idle) + 1))
		Expect(hovered[0]).To(Equal(idle[0]))
		Expect(hovered[1]).To(And(
			HaveField("Type", ui.PaintRoundedRect),
			HaveField("Rect", idle[0].Rect),
			HaveField("RoundedRect", idle[0].RoundedRect),
			HaveField("Color.R", style.SelectionColor.R),
			HaveField("Color.A", BeNumerically("<", style.SelectionColor.A)),
		))
		Expect(hovered[2:]).To(Equal(idle[1:]))
		Expect(router.Focused()).To(BeEmpty())
		Expect(state.Open()).To(BeFalse())
		Expect(commits).To(BeEmpty())
		Expect(menu.LayoutResolved(nil, bounds, style)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(menu)).To(Equal(idle))
		layout()
		Expect(hostPaintCommands(menu)).To(Equal(hovered))
		menu.SetStateMetadata(ui.StateMetadata{Hover: true, Disabled: true})
		Expect(hostPaintCommands(menu)).To(Equal(idle))
		menu.SetStateMetadata(ui.StateMetadata{})
		Expect(hostPaintCommands(menu)).To(Equal(idle))
	})
	ginkgo.It("leaves closed file-theme colors entirely to the cascade", func() {
		mount(false)
		paths := newFileThemePaths("dropdown { background-color: #123; } dropdown:hover { background-color: #789; }", "", "")
		Expect(paths.load(menu)).Error().NotTo(HaveOccurred())
		layout()
		idle := hostPaintCommands(menu)
		send(ui.EventPointerMove, point(menu.headerRect))
		layout()
		hovered := hostPaintCommands(menu)
		Expect(hovered).To(HaveLen(len(idle)))
		Expect(hovered[0].Color.R).To(Equal(uint8(0x77)))
	})
	ginkgo.It("moves the active row without committing and leaves Enter and Escape to the keyboard", func() {
		mount(false)
		Expect(router.Focus(menu.ID())).To(Succeed())
		key("Enter")
		layout()
		for _, index := range []int{2, 0, 1} {
			Expect(send(ui.EventPointerMove, point(menu.rowRects[index]))).To(BeTrue())
			Expect(state.activeIndex()).To(Equal(index))
			Expect(state.Selected()).To(Equal(0))
			Expect(state.Open()).To(BeTrue())
			Expect(commits).To(BeEmpty())
		}
		key("ArrowDown")
		Expect(state.activeIndex()).To(Equal(2))
		key("Escape")
		Expect(state.Selected()).To(Equal(0))
		Expect(commits).To(BeEmpty())
		key("Enter")
		layout()
		Expect(state.activeIndex()).To(Equal(0))
		send(ui.EventPointerMove, point(menu.rowRects[1]))
		key("Enter")
		Expect(state.Selected()).To(Equal(1))
		Expect(commits).To(Equal([]int{1}))
	})
	ginkgo.It("uses visible filtered positions without stealing search focus or acting on retired rows", func() {
		mount(true)
		state.SetSearchText("Harbor")
		state.SetOpen(true)
		layout()
		Expect(router.Focus(menu.SearchInput().ID())).To(Succeed())
		second := point(menu.rowRects[1])
		send(ui.EventPointerMove, second)
		Expect(state.activeIndex()).To(Equal(2))
		Expect(router.Focused()).To(Equal(menu.SearchInput().ID()))
		send(ui.EventPointerMove, point(menu.inputRect))
		Expect(state.activeIndex()).To(Equal(2))
		state.SetSearchText("Summit")
		send(ui.EventPointerMove, point(menu.rowRects[0]))
		Expect(state.activeIndex()).To(Equal(2))
		layout()
		Expect(state.activeIndex()).To(Equal(1))
		send(ui.EventPointerMove, second)
		Expect(state.activeIndex()).To(Equal(1))
		Expect(state.Selected()).To(Equal(0))
		Expect(commits).To(BeEmpty())
	})
	ginkgo.It("checks the current filter before Enter even without another layout", func() {
		mount(true)
		Expect(router.Focus(menu.ID())).To(Succeed())
		key("Enter")
		layout()
		send(ui.EventPointerMove, point(menu.rowRects[2]))
		state.SetSearchText("Summit")
		key("Enter")
		Expect(commits).To(Equal([]int{1}))
	})
	ginkgo.It("checks the pointer again when hover styling moves the rows", func() {
		mount(false)
		paths := newFileThemePaths("dropdown:hover { gap: 34px; }", "", "")
		Expect(paths.load(menu)).Error().NotTo(HaveOccurred())
		Expect(router.Focus(menu.ID())).To(Succeed())
		key("Enter")
		layout()
		p := point(menu.rowRects[1])
		send(ui.EventPointerMove, p)
		layout()
		Expect(menu.optionAt(menu.style.contentPoint(p))).To(Equal(0))
		Expect(state.activeIndex()).To(Equal(0))
		key("ArrowDown")
		layout()
		Expect(state.activeIndex()).To(Equal(1))
	})
	ginkgo.It("keeps the previous highlight if hover styling puts the pointer in a gap", func() {
		mount(false)
		paths := newFileThemePaths("dropdown:hover { gap: 80px; }", "", "")
		Expect(paths.load(menu)).Error().NotTo(HaveOccurred())
		Expect(router.Focus(menu.ID())).To(Succeed())
		key("Enter")
		layout()
		p := point(menu.rowRects[1])
		send(ui.EventPointerMove, p)
		layout()
		Expect(menu.optionAt(menu.style.contentPoint(p))).To(Equal(-1))
		key("Enter")
		Expect(state.Selected()).To(Equal(0))
	})
	ginkgo.It("rejects disabled and stale rows and commits a valid click once", func() {
		mount(false)
		state.SetOpen(true)
		layout()
		last := point(menu.rowRects[2])
		state.SetOpen(false)
		state.SetOpen(true)
		send(ui.EventPointerMove, last)
		Expect(state.activeIndex()).To(Equal(0))
		layout()
		menu.SetStateMetadata(ui.StateMetadata{Disabled: true})
		send(ui.EventPointerMove, last)
		Expect(state.activeIndex()).To(Equal(0))
		menu.SetStateMetadata(ui.StateMetadata{})
		send(ui.EventPointerMove, last)
		Expect(state.activeIndex()).To(Equal(2))
		Expect(send(ui.EventPointerDown, last)).To(BeTrue())
		Expect(send(ui.EventPointerUp, last)).To(BeTrue())
		Expect(state.Open()).To(BeFalse())
		Expect(commits).To(Equal([]int{2}))
	})
	ginkgo.It("does not turn a captured search selection drag into menu navigation", func() {
		mount(true)
		state.SetOpen(true)
		layout()
		Expect(send(ui.EventPointerDown, point(menu.inputRect))).To(BeTrue())
		p := point(menu.rowRects[1])
		send(ui.EventPointerMove, p)
		send(ui.EventPointerUp, p)
		Expect(state.activeIndex()).To(Equal(0))
		Expect(state.Open()).To(BeTrue())
		Expect(commits).To(BeEmpty())
	})
})
