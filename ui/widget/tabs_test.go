package widget

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type replacementPanel struct {
	*Label
	replace func()
}

func (p *replacementPanel) HandleEvent(_ *ui.EventContext, event ui.Event) bool {
	if event.Type == ui.EventPointerDown {
		p.replace()
	}
	return false
}

var _ = ginkgo.Describe("Tabs", func() {
	ginkgo.It("treats a typed nil in a spacing wrapper as a missing element", func() {
		spaced := ui.NewSpaced((*Tabs)(nil), ui.Edges{}, ui.Edges{})
		Expect(spaced.ID()).To(BeEmpty())
		spaced.InputChildren(func(ui.Element, bool) bool {
			ginkgo.Fail("a missing element must not have input children")
			return false
		})
		_, err := spaced.Layout(nil, ui.Constraints{})
		Expect(err).To(MatchError(ContainSubstring("nil spaced element")))
	})
	ginkgo.It("visits hidden panels in stable order before layout and stops on request", func() {
		first := NewLabel("first-panel", "First", DefaultStyle())
		last := NewLabel("last-panel", "Last", DefaultStyle())
		state := NewTabState()
		tabs := NewTabs("tabs", []TabItem{
			{ID: "first", Content: first},
			{ID: "empty"},
			{ID: "last", Content: last},
		}, state, DefaultStyle(), nil)
		state.Select("last")
		var visited []ui.Element
		var visibility []bool
		tabs.InputChildren(func(child ui.Element, visible bool) bool {
			visited = append(visited, child)
			visibility = append(visibility, visible)
			return true
		})
		Expect(visited).To(Equal([]ui.Element{first, last}))
		Expect(visibility).To(Equal([]bool{false, true}))

		state.Select("missing")
		visited = nil
		tabs.InputChildren(func(child ui.Element, visible bool) bool {
			Expect(visible).To(BeTrue())
			visited = append(visited, child)
			return false
		})
		Expect(visited).To(Equal([]ui.Element{first}))
	})
	ginkgo.It("selects tabs and preserves state", func() {
		state := NewTabState()
		var selected ui.ID
		tabs := NewTabs(ui.ID("tabs"), []TabItem{
			{ID: ui.ID("one"), Label: "One"},
			{ID: ui.ID("two"), Label: "Two"},
		}, state, DefaultStyle(), func(id ui.ID) { selected = id })
		router := ui.Router{}
		Expect(router.Register(tabs)).To(Succeed())
		_, err := tabs.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		tabs.Paint(context)
		Expect(context.Commands()).NotTo(BeEmpty())

		rect := tabs.tabRects[1]
		pointer := ui.Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}
		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: pointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(selected).To(Equal(ui.ID("two")))
		Expect(state.Selected()).To(Equal(ui.ID("two")))

		_, err = tabs.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(state.Selected()).To(Equal(ui.ID("two")))
	})

	ginkgo.It("styles only the tabs chrome and routes events after wrapping", func() {
		clicks := 0
		panel := NewButton("panel", "Panel", DefaultStyle(), func() { clicks++ })
		state := NewTabState()
		state.Select("one")
		var selections []ui.ID
		tabs := NewTabs("tabs", []TabItem{
			{ID: "one", Label: "One", Content: panel},
			{ID: "two", Label: "Two"},
		}, state, DefaultStyle(), func(id ui.ID) { selections = append(selections, id) })
		tabsTheme := newFileThemePaths(`tabs { padding: 2px; }`, "", "")
		Expect(tabsTheme.load(tabs)).Error().NotTo(HaveOccurred())
		panelTheme := newFileThemePaths(`button { font-size: 13px; color: #f00; }`, "", "")
		Expect(panelTheme.load(panel)).Error().NotTo(HaveOccurred())
		layout := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			return ui.Size{Width: 2 * fontSize, Height: fontSize}, nil
		}}
		var router ui.Router
		Expect(router.Register(tabs)).To(Succeed())
		Expect(router.Register(panel)).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 200}}
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 9, Left: 7}
		style.FontSize, style.Padding = 20, 3

		Expect(tabs.LayoutResolved(layout, constraints, style)).Error().NotTo(HaveOccurred())
		Expect(tabs.tabRects[1].Y).To(Equal(tabs.tabRects[0].Y))
		style.Padding = 8
		style.TextColor = ui.Color{B: 220, A: 255}
		Expect(tabs.LayoutResolved(layout, constraints, style)).Error().NotTo(HaveOccurred())
		Expect(tabs.tabRects[1].Y).To(BeNumerically(">", tabs.tabRects[0].Y))
		Expect(tabs.contentRect.Y).To(Equal(float32(80)))
		Expect(state.Selected()).To(Equal(ui.ID("one")))

		paint := ui.NewPaintContext(ui.Point{})
		tabs.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(
			HaveField("Text", "One"), HaveField("FontSize", float32(20)), HaveField("Color", style.TextColor),
		)))
		Expect(paint.Commands()).To(ContainElement(And(
			HaveField("Text", "Panel"), HaveField("FontSize", float32(13)), HaveField("Color", ui.Color{R: 255, A: 255}),
		)))

		click := func(rect ui.Rect) {
			point := ui.Point{X: style.Margin.Left + rect.X + 1, Y: style.Margin.Top + rect.Y + 1}
			Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: point})).To(BeTrue())
			Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: point})).To(BeTrue())
		}
		click(tabs.contentRect)
		Expect(clicks).To(Equal(1))
		Expect(selections).To(BeEmpty())
		click(tabs.tabRects[1])
		Expect(state.Selected()).To(Equal(ui.ID("two")))
		Expect(tabs.LayoutResolved(layout, constraints, style)).Error().NotTo(HaveOccurred())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowLeft"})).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("one")))
		Expect(selections).To(Equal([]ui.ID{"two", "one"}))

		measureErr := errors.New("panel measurement failed")
		broken := *layout
		broken.Measure = func(text, fontPath string, fontSize float32) (ui.Size, error) {
			if text == "Panel" {
				return ui.Size{}, measureErr
			}
			return layout.Measure(text, fontPath, fontSize)
		}
		Expect(tabs.LayoutResolved(&broken, constraints, style)).Error().To(And(
			MatchError(ContainSubstring(`layout tab content "one"`)), MatchError(measureErr),
		))
		Expect(tabs.LayoutResolved(layout, constraints, Style{})).Error().To(MatchError(ContainSubstring("font size must be positive")))
		Expect(tabs.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(tabs.style.Padding).To(Equal(float32(2)))
		Expect(tabs.style.FontSize).To(Equal(DefaultStyle().FontSize))
	})

	ginkgo.It("keeps all wrapped tabs pointer reachable", func() {
		labels := []string{"Buttons", "Collections", "Inputs", "Typography", "Dropdowns", "Gallery"}
		items := make([]TabItem, len(labels))
		ids := make([]ui.ID, len(labels))
		for i, label := range labels {
			ids[i] = ui.ID(label)
			items[i] = TabItem{ID: ids[i], Label: label}
		}
		state := NewTabState()
		style := DefaultStyle()
		style.Padding = 4
		tabs := NewTabs(ui.ID("tabs"), items, state, style, nil)
		router := ui.Router{}
		Expect(router.Register(tabs)).To(Succeed())
		context := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			return ui.Size{Width: 100, Height: 20}, nil
		}}
		_, err := tabs.Layout(context, ui.Constraints{Max: ui.Size{Width: 640, Height: 480}})
		Expect(err).NotTo(HaveOccurred())

		Expect(tabs.tabBarHeight).To(Equal(float32(60)))
		Expect(tabs.contentRect.Y).To(Equal(tabs.tabBarHeight))
		Expect(tabs.tabRects[5].Y).To(BeNumerically(">", tabs.tabRects[0].Y))
		for i, rect := range tabs.tabRects {
			Expect(rect.X + rect.Width).To(BeNumerically("<=", 640))
			Expect(rect.Y + rect.Height).To(BeNumerically("<=", tabs.tabBarHeight))
			pointer := ui.Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}
			handled, err := router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: pointer})
			Expect(err).NotTo(HaveOccurred())
			Expect(handled).To(BeTrue())
			Expect(state.Selected()).To(Equal(ids[i]))
		}
	})

	ginkgo.It("preserves selection and keyboard navigation across a wrapping resize", func() {
		state := NewTabState()
		state.Select(ui.ID("five"))
		tabs := NewTabs(ui.ID("tabs"), []TabItem{
			{ID: ui.ID("one"), Label: "One"},
			{ID: ui.ID("two"), Label: "Two"},
			{ID: ui.ID("three"), Label: "Three"},
			{ID: ui.ID("four"), Label: "Four"},
			{ID: ui.ID("five"), Label: "Five"},
			{ID: ui.ID("six"), Label: "Six"},
		}, state, DefaultStyle(), nil)
		context := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			return ui.Size{Width: 50, Height: 20}, nil
		}}
		wide := ui.Constraints{Max: ui.Size{Width: 400, Height: 480}}
		_, err := tabs.Layout(context, wide)
		Expect(err).NotTo(HaveOccurred())
		Expect(tabs.tabBarHeight).To(Equal(float32(44)))

		narrow := ui.Constraints{Max: ui.Size{Width: 200, Height: 480}}
		_, err = tabs.Layout(context, narrow)
		Expect(err).NotTo(HaveOccurred())
		Expect(tabs.tabBarHeight).To(Equal(float32(80)))
		Expect(state.Selected()).To(Equal(ui.ID("five")))
		Expect(tabs.tabRects[4].Y).To(Equal(float32(44)))
		Expect(tabs.contentRect.Y).To(Equal(tabs.tabBarHeight))

		for _, key := range []ui.Key{"ArrowRight", "ArrowLeft"} {
			handled := tabs.HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Target: tabs.ID(), Key: key})
			Expect(handled).To(BeTrue())
		}
		Expect(state.Selected()).To(Equal(ui.ID("five")))
		_, err = tabs.Layout(context, wide)
		Expect(err).NotTo(HaveOccurred())
		Expect(state.Selected()).To(Equal(ui.ID("five")))
		Expect(tabs.tabBarHeight).To(Equal(float32(44)))
	})

	ginkgo.It("does not select a header when the press belonged to panel content", func() {
		clicks := 0
		button := NewButton("button", "Save", DefaultStyle(), func() { clicks++ })
		state := NewTabState()
		state.Select("one")
		tabs := NewTabs("tabs", []TabItem{
			{ID: "one", Label: "One", Content: button},
			{ID: "two", Label: "Two"},
		}, state, DefaultStyle(), nil)
		_, err := tabs.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		var router ui.Router
		Expect(router.Register(tabs)).To(Succeed())
		Expect(router.Register(button)).To(Succeed())
		origin := tabs.style.contentOrigin()
		pointer := func(rect ui.Rect) ui.Point {
			return ui.Point{X: origin.X + rect.X + rect.Width/2, Y: origin.Y + rect.Y + rect.Height/2}
		}
		panelPoint := pointer(tabs.contentRect)
		headerPoint := pointer(tabs.tabRects[1])

		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: panelPoint})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: headerPoint})).To(BeFalse())
		Expect(state.Selected()).To(Equal(ui.ID("one")))
		Expect(clicks).To(BeZero())

		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: panelPoint})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: panelPoint})).To(BeTrue())
		Expect(clicks).To(Equal(1))
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: headerPoint})).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("two")))
	})

	ginkgo.Context("with a text input in the selected panel", func() {
		var state *TextState
		var field *InputBox
		var tabs *Tabs
		var router ui.Router
		var panelPoint ui.Point
		var changes []string
		layout := func() {
			Expect(tabs.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})).Error().NotTo(HaveOccurred())
		}
		route := func(event ui.Event) {
			Expect(router.Route(event)).To(BeTrue())
		}
		ginkgo.BeforeEach(func() {
			state = NewTextState()
			state.SetText("abcde")
			Expect(state.SetSelection(4, 1)).To(Succeed())
			changes = nil
			field = NewInputBox("field", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
			tabs = NewTabs("tabs", []TabItem{
				{ID: "one", Label: "One", Content: field},
				{ID: "two", Label: "Two"},
			}, NewTabState(), DefaultStyle(), nil)
			router = ui.Router{}
			Expect(router.Register(tabs)).To(Succeed())
			Expect(router.Register(field)).To(Succeed())
			layout()
			origin := tabs.style.contentOrigin()
			panelPoint = ui.Point{X: origin.X + tabs.contentRect.X + 1, Y: origin.Y + tabs.contentRect.Y + 1}
		})

		ginkgo.It("protects the composing selection from Delete after a click in the same editor", func() {
			Expect(router.Focus(field.ID())).To(Succeed())
			intent := ui.TextInputIntent{Owner: field.ID(), Mode: ui.TextInputText}
			edit := preedit{text: "候補", start: 1, length: 1}
			route(ui.Event{Type: ui.EventTextEditing, Text: edit.text, EditStart: edit.start, EditLength: edit.length})
			layout()
			Expect(field.preedit).To(Equal(edit))
			Expect(router.TextInput()).To(Equal(intent))

			route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: panelPoint})
			// With active composition there is no editor selection gesture to release.
			Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: panelPoint})).To(BeFalse())
			Expect(router.Focused()).To(Equal(field.ID()))
			Expect(router.TextInput()).To(Equal(intent))
			route(ui.Event{Type: ui.EventKeyDown, Key: "Delete"})

			Expect(state.Text()).To(Equal("abcde"))
			Expect(changes).To(BeEmpty())
			Expect(field.preedit).To(Equal(edit))
			anchor, active := state.Selection()
			Expect(anchor).To(Equal(4))
			Expect(active).To(Equal(1))
		})

		ginkgo.It("transfers focus to the panel editor and blurs it on a header press", func() {
			other := NewInputBox("other", NewTextState(), DefaultStyle(), nil)
			Expect(router.Register(other)).To(Succeed())
			Expect(router.Focus(other.ID())).To(Succeed())
			route(ui.Event{Type: ui.EventTextEditing, Text: "候"})
			Expect(other.preedit.text).To(Equal("候"))

			route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: panelPoint})
			Expect(router.Focused()).To(Equal(field.ID()))
			Expect(router.TextInput()).To(Equal(ui.TextInputIntent{Owner: field.ID(), Mode: ui.TextInputText}))
			Expect(other.preedit).To(BeZero())
			route(ui.Event{Type: ui.EventTextEditing, Text: "補"})
			Expect(field.preedit.text).To(Equal("補"))

			origin := tabs.style.contentOrigin()
			header := tabs.tabRects[1]
			headerPoint := ui.Point{X: origin.X + header.X + 1, Y: origin.Y + header.Y + 1}
			route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: headerPoint})
			Expect(router.Focused()).To(Equal(tabs.ID()))
			Expect(router.TextInput()).To(BeZero())
			Expect(field.preedit).To(BeZero())
			route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: headerPoint})
			Expect(tabs.state.Selected()).To(Equal(ui.ID("two")))
		})
	})

	ginkgo.It("leaves focus with an editor that replaces an unhandled panel press", func() {
		var router ui.Router
		state := NewTextState()
		state.SetText("abc")
		field := NewInputBox("field", state, DefaultStyle(), nil)
		panel := &replacementPanel{NewLabel("panel", "Panel", DefaultStyle()), func() {
			Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: field.ID()})).To(BeTrue())
		}}
		tabs := NewTabs("tabs", []TabItem{{ID: "one", Label: "One", Content: panel}}, NewTabState(), DefaultStyle(), nil)
		for _, element := range []ui.Element{tabs, panel, field} {
			Expect(router.Register(element)).To(Succeed())
		}
		limits := ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
		Expect(tabs.Layout(nil, limits)).Error().NotTo(HaveOccurred())
		Expect(field.Layout(nil, limits)).Error().NotTo(HaveOccurred())
		origin := tabs.style.contentOrigin()
		point := ui.Point{X: origin.X + tabs.contentRect.X + 1, Y: origin.Y + tabs.contentRect.Y + 1}
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: point})).To(BeFalse())
		Expect(router.Focused()).To(Equal(field.ID()))
		Expect(router.Route(ui.Event{Type: ui.EventPointerMove, Pointer: ui.Point{X: 500}})).To(BeTrue())
		anchor, active := state.Selection()
		Expect(anchor).To(BeZero())
		Expect(active).To(Equal(3))
	})

	ginkgo.It("routes header and content pointers using their painted boundaries", func() {
		content := NewLabel(ui.ID("content"), "panel", DefaultStyle())
		state := NewTabState()
		style := DefaultStyle()
		style.Padding = 4
		tabs := NewTabs(ui.ID("tabs"), []TabItem{
			{ID: ui.ID("one"), Label: "One", Content: content},
			{ID: ui.ID("two"), Label: "Two"},
		}, state, style, nil)
		router := ui.Router{}
		Expect(router.Register(tabs)).To(Succeed())
		Expect(router.Register(content)).To(Succeed())
		context := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			return ui.Size{Width: 50, Height: 20}, nil
		}}
		_, err := tabs.Layout(context, ui.Constraints{Max: ui.Size{Width: 100, Height: 480}})
		Expect(err).NotTo(HaveOccurred())
		Expect(tabs.tabBarHeight).To(Equal(float32(60)))

		header := tabs.tabRects[1]
		headerPointer := ui.Point{X: header.X + 1, Y: header.Y + header.Height - 1}
		handled, err := router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: headerPointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("two")))

		state.Select(ui.ID("one"))
		_, err = tabs.Layout(context, ui.Constraints{Max: ui.Size{Width: 100, Height: 480}})
		Expect(err).NotTo(HaveOccurred())
		panel := tabs.contentRect
		contentPointer := ui.Point{X: panel.X + 1, Y: panel.Y + 1}
		handled, err = router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: contentPointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeFalse())
		Expect(router.Focused()).To(Equal(tabs.ID()))
		boundary := ui.Point{X: header.X + header.Width + 1, Y: panel.Y - 1}
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: boundary})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeFalse())
		Expect(state.Selected()).To(Equal(ui.ID("one")))
	})
})
