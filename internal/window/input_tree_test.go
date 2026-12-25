package window

import (
	"strconv"
	"testing"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type inputParent struct {
	*testElement
	children []ui.Element
	hidden   bool
	state    ui.StateMetadata
	visits   int
}

func (p *inputParent) InputChildren(yield func(ui.Element, bool) bool) {
	p.visits++
	for _, child := range p.children {
		if !yield(child, !p.hidden) {
			return
		}
	}
}

func (p *inputParent) StateMetadata() ui.StateMetadata         { return p.state }
func (p *inputParent) SetStateMetadata(state ui.StateMetadata) { p.state = state }

var _ = Describe("Automatic retained input", func() {
	var p *fakePlatform
	var style widget.Style

	BeforeEach(func() {
		p = &fakePlatform{size: ui.Size{Width: 200, Height: 130}, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		style = widget.DefaultStyle()
	})

	It("routes root-only pointer, keyboard, and IME through containers, a grid, tabs, and dropdown search", func() {
		state := widget.NewDropdownState()
		dropdown := widget.NewDropdown("dropdown", []string{"Apple", "Banana"}, state, style, nil, true)
		search := dropdown.SearchInput()
		tabs := widget.NewTabs("tabs", []widget.TabItem{
			{ID: "find", Label: "Find", Content: dropdown},
			{ID: "other", Label: "Other"},
		}, widget.NewTabState(), style, nil)
		root := ui.NewColumn("column", ui.NewRow("row", ui.NewGrid("grid", 1, 1,
			ui.GridCell{Element: ui.NewSpaced(tabs, ui.Edges{}, ui.Edges{})})))
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.targetEligible(dropdown.ID())).To(BeTrue(), "the default tab is visible before layout")
		Expect(w.router.Focus(search.ID())).NotTo(Succeed())

		// The fake measurer returns zero; with default padding the tab bar
		// ends at y=24, the header spans y=32..48, and search starts at y=56.
		header := ui.Point{X: 16, Y: 40}
		searchPoint := ui.Point{X: 16, Y: 60}
		p.send(
			ui.Event{Type: ui.EventPointerDown, Pointer: header},
			ui.Event{Type: ui.EventPointerUp, Pointer: header},
			ui.Event{Type: ui.EventPointerDown, Pointer: searchPoint},
			ui.Event{Type: ui.EventPointerUp, Pointer: searchPoint},
			ui.Event{Type: ui.EventTextEditing, Text: "候補"},
		)
		p.idle = []func(){func() {
			Expect(state.Open()).To(BeTrue())
			Expect(w.router.Focused()).To(Equal(search.ID()))
			Expect(p.intent).To(Equal(ui.TextInputIntent{Owner: dropdown.ID(), Mode: ui.TextInputText}))
			Expect(state.SearchText()).To(BeEmpty())
			Expect(p.commands).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("Text", "候補"))))
			p.send(
				ui.Event{Type: ui.EventTextInput, Text: "Ban"},
				ui.Event{Type: ui.EventKeyDown, Key: "Backspace"},
			)
		}, func() {
			Expect(state.SearchText()).To(Equal("Ba"))
			Expect(w.Post(func() error { state.SetOpen(false); return nil })).To(Succeed())
			p.send(ui.Event{Type: ui.EventTextInput, Text: "ignored", Target: search.ID()})
		}, func() {
			Expect(w.router.Focused()).To(BeEmpty())
			Expect(p.intent).To(BeZero())
			Expect(state.SearchText()).To(Equal("Ba"))
			p.quit()
		}}
		Expect(w.run()).To(Succeed())
	})

	It("ends a dropdown IME session before later posted work reopens the same native owner", func() {
		state := widget.NewDropdownState()
		state.SetOpen(true)
		dropdown := widget.NewDropdown("dropdown", []string{"Apple"}, state, style, nil, true)
		w, err := newWindow(p, dropdown)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(dropdown.ID())).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "stale"}})).To(Succeed())
		Expect(p.intent.Owner).To(Equal(dropdown.ID()))

		Expect(w.Post(func() error { state.SetOpen(false); return nil })).To(Succeed())
		Expect(w.Post(func() error {
			Expect(p.intent).To(BeZero())
			Expect(w.router.Focused()).To(Equal(dropdown.ID()))
			state.SetOpen(true)
			return nil
		})).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Wake: true})).To(Succeed())
		Expect(p.intent.Owner).To(Equal(dropdown.ID()))
	})

	It("clears editor focus and native ownership when a callback hides its panel, without restoring either when shown", func() {
		text := widget.NewTextState()
		editor := &observedEditor{InputBox: widget.NewInputBox("editor", text, style, nil)}
		state := widget.NewTabState()
		state.Select("unknown") // Layout and discovery must both use the first panel.
		tabs := widget.NewTabs("tabs", []widget.TabItem{
			{ID: "edit", Label: "Edit", Content: ui.NewColumn("panel", editor)},
			{ID: "other", Label: "Other"},
		}, state, style, nil)
		w, err := newWindow(p, tabs)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "old"}})).To(Succeed())
		Expect(p.intent.Owner).To(Equal(editor.ID()))

		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Target: tabs.ID(), Key: "ArrowRight"}})).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(editor.StateMetadata().Focus).To(BeFalse())
		Expect(p.intent).To(BeZero())
		Expect(w.route(ui.Event{Type: ui.EventTextInput, Target: editor.ID(), Text: "hidden"})).To(Succeed())
		state.Select("edit")
		Expect(w.route(ui.Event{Type: ui.EventTextInput, Text: "not focused"})).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(editor.received).To(Equal([]ui.EventType{ui.EventTextEditing}))
		Expect(text.Text()).To(BeEmpty())
		Expect(w.router.Focus(editor.ID())).To(Succeed())
	})

	It("uses custom provider visibility and ancestor disabled state for nested and direct dispatch", func() {
		text := widget.NewTextState()
		editor := &observedEditor{InputBox: widget.NewInputBox("editor", text, style, nil)}
		parent := &inputParent{testElement: &testElement{id: "custom"}, children: []ui.Element{ui.NewColumn("column", editor)}}
		parent.event = func(ctx *ui.EventContext, event ui.Event) bool {
			// Deliberately forward independently of visibility. The router
			// must not deliver the event through an ineligible branch.
			event.Target = editor.ID()
			return ctx.HandleEvent(editor, event)
		}
		w, err := newWindow(p, parent)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "old"}})).To(Succeed())
		Expect(p.intent.Owner).To(Equal(editor.ID()))
		parent.layout = func(_ *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
			parent.hidden = true
			return bounds.Max, nil
		}
		Expect(w.layout(p.size)).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty(), "layout clears stale focus before returning")
		Expect(w.route(ui.Event{Type: ui.EventTextInput, Target: parent.ID(), Text: "hidden"})).To(Succeed())
		Expect(editor.received).To(Equal([]ui.EventType{ui.EventTextEditing}))

		parent.hidden = false
		parent.layout = nil
		w.reconcileInput()
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		parent.state.Disabled = true
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextInput, Target: editor.ID(), Text: "disabled parent"}})).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(w.router.Focus(editor.ID())).NotTo(Succeed())
		Expect(editor.StateMetadata().Disabled).To(BeFalse(), "inherited suppression must not change authored metadata")
		Expect(p.intent).To(BeZero())
		Expect(editor.received).To(Equal([]ui.EventType{ui.EventTextEditing}))
	})

	It("inherits the router's disabled state through a parent without widget metadata", func() {
		text := widget.NewTextState()
		editor := widget.NewInputBox("editor", text, style, nil)
		root := ui.NewColumn("column", editor)
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(editor.ID())).To(Succeed())
		Expect(w.router.SetDisabled(root.ID(), true)).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventTextInput, Text: "ignored"})).To(Succeed())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(text.Text()).To(BeEmpty())
		Expect(editor.StateMetadata().Disabled).To(BeFalse())
	})

	It("cancels a press as soon as posted work hides it, even if a later post shows it before release", func() {
		var clicks int
		button := widget.NewButton("button", "Button", style, func() { clicks++ })
		state := widget.NewTabState()
		root := widget.NewTabs("tabs", []widget.TabItem{
			{ID: "button-panel", Label: "First", Content: button},
			{ID: "other", Label: "Other"},
		}, state, style, nil)
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		point := ui.Point{X: 8, Y: 28}
		Expect(w.route(ui.Event{Type: ui.EventPointerDown, Pointer: point})).To(Succeed())
		Expect(button.StateMetadata().Active).To(BeTrue())
		Expect(w.Post(func() error { state.Select("other"); return nil })).To(Succeed())
		Expect(w.Post(func() error {
			Expect(button.StateMetadata().Active).To(BeFalse())
			state.Select("button-panel")
			return nil
		})).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Wake: true})).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventPointerUp, Pointer: point})).To(Succeed())
		Expect(clicks).To(BeZero())
		Expect(w.router.Focused()).To(BeEmpty())
		Expect(w.route(ui.Event{Type: ui.EventPointerDown, Pointer: point})).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventPointerUp, Pointer: point})).To(Succeed())
		Expect(clicks).To(Equal(1))
	})

	It("routes radio options through their group without claiming their IDs", func() {
		state := widget.NewRadioGroupState()
		group := widget.NewRadioGroup("group", []widget.RadioOption{{ID: "option", Label: "Option"}}, state, style, nil)
		// An owned option ID is local to the group, even when it matches a
		// separately discovered and hidden ID.
		hidden := widget.NewRadio("option", widget.NewRadioGroupState(), "Hidden", style, nil)
		tabs := widget.NewTabs("tabs", []widget.TabItem{
			{ID: "group-panel", Label: "Group", Content: group},
			{ID: "hidden", Label: "Hidden", Content: hidden},
		}, widget.NewTabState(), style, nil)
		w, err := newWindow(p, tabs)
		Expect(err).NotTo(HaveOccurred())
		point := ui.Point{X: 18, Y: 42}
		Expect(w.route(ui.Event{Type: ui.EventPointerDown, Pointer: point})).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventPointerUp, Pointer: point})).To(Succeed())
		Expect(w.router.Focused()).To(Equal(group.ID()))
		Expect(state.Selected()).To(Equal(ui.ID("option")))
	})

	It("rejects duplicate IDs, missing IDs, nil children, cycles, and excessive nesting before layout", func() {
		first := &testElement{id: "duplicate"}
		second := &testElement{id: "duplicate"}
		tabs := widget.NewTabs("tabs", []widget.TabItem{{ID: "visible", Content: first}, {ID: "hidden", Content: second}}, widget.NewTabState(), style, nil)
		_, err := newWindow(p, tabs)
		Expect(err).To(MatchError(ContainSubstring(`duplicate element ID "duplicate"`)))
		_, err = newWindow(p, ui.NewColumn("root", &testElement{}))
		Expect(err).To(MatchError(ContainSubstring("element ID must not be empty")))
		for _, child := range []ui.Element{nil, (*testElement)(nil)} {
			_, err = newWindow(p, ui.NewColumn("root", child))
			Expect(err).To(MatchError(ContainSubstring("nil element")))
		}
		cycle := &inputParent{testElement: &testElement{id: "cycle"}}
		cycle.children = []ui.Element{ui.NewColumn("inner", cycle)}
		_, err = newWindow(p, cycle)
		Expect(err).To(MatchError(ContainSubstring("cycle or reused ID")))
		var deep ui.Element = &testElement{id: "leaf"}
		for i := range maxInputDepth {
			deep = ui.NewColumn(ui.ID(strconv.Itoa(i)), deep)
		}
		_, err = newWindow(p, deep)
		Expect(err).To(MatchError(ContainSubstring("maximum depth")))
	})
})

func TestInputRefreshDoesNotAllocate(t *testing.T) {
	p := &fakePlatform{size: testViewport}
	parents := make([]*inputParent, 40)
	var child ui.Element = &testElement{id: "leaf"}
	for i := range parents {
		parents[i] = &inputParent{testElement: &testElement{id: ui.ID(strconv.Itoa(i))}, children: []ui.Element{child}}
		child = parents[i]
	}
	w, err := newWindow(p, child)
	if err != nil {
		t.Fatal(err)
	}
	const runs = 100
	before := parents[0].visits
	if allocations := testing.AllocsPerRun(runs, w.reconcileInput); allocations != 0 {
		t.Errorf("allocations per eligibility reconciliation: %v", allocations)
	}
	for _, parent := range parents {
		if visits := parent.visits - before; visits != runs+1 { // AllocsPerRun includes a warmup.
			t.Errorf("provider %q visited %d times, want %d", parent.ID(), visits, runs+1)
		}
	}
}
