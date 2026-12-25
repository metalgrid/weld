package window

import (
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type customTabStop struct {
	*testElement
	acceptTab bool
}

func (c *customTabStop) TabStop() bool { return c.acceptTab }

var _ = Describe("Retained Tab navigation", func() {
	var p *fakePlatform
	var style widget.Style
	BeforeEach(func() {
		p = &fakePlatform{size: ui.Size{Width: 320, Height: 240}, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		style = widget.DefaultStyle()
	})

	pressTab := func(w *window, reverse bool, want ui.ID) {
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"}, Shift: reverse})).To(Succeed())
		Expect(w.router.Focused()).To(Equal(want))
	}

	It("wraps both ways in preorder through nested visible and enabled stops", func() {
		label := widget.NewLabel("label", "Label", style)
		first := widget.NewButton("first", "First", style, nil)
		checked := widget.NewCheckbox("checked", "Disabled", widget.NewCheckboxState(), style, nil)
		disabledBranch := ui.NewColumn("disabled-branch", widget.NewButton("disabled-child", "Disabled ancestor", style, nil))
		state := widget.NewDropdownState()
		dropdown := widget.NewDropdown("dropdown", []string{"Apple"}, state, style, nil, true)
		search := dropdown.SearchInput()
		hidden := widget.NewButton("other-button", "Other", style, nil)
		tabState := widget.NewTabState()
		tabs := widget.NewTabs("tabs", []widget.TabItem{
			{ID: "find", Label: "Find", Content: ui.NewColumn("panel", dropdown)},
			{ID: "other", Label: "Other", Content: hidden},
		}, tabState, style, nil)
		last := &customTabStop{testElement: &testElement{id: "last"}, acceptTab: true}
		root := ui.NewColumn("root", label, ui.NewRow("row", first, checked, disabledBranch),
			ui.NewGrid("grid", 1, 1, ui.GridCell{Element: tabs}), ui.NewSpaced(last, ui.Edges{}, ui.Edges{}))
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		checked.SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(w.router.SetDisabled(disabledBranch.ID(), true)).To(Succeed())

		pressTab(w, true, last.ID()) // No focus starts from the end in reverse.
		for _, id := range []ui.ID{first.ID(), tabs.ID(), dropdown.ID(), last.ID(), first.ID()} {
			pressTab(w, false, id)
		}
		for _, id := range []ui.ID{last.ID(), dropdown.ID(), tabs.ID(), first.ID(), last.ID()} {
			pressTab(w, true, id)
		}

		state.SetOpen(true)
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "LeftTab"}})).To(Succeed())
		Expect(w.router.Focused()).To(Equal(search.ID()))
		Expect(p.intent).To(Equal(ui.TextInputIntent{Owner: dropdown.ID(), Mode: ui.TextInputText}))
		pressTab(w, true, dropdown.ID())
		Expect(p.intent.Owner).To(Equal(dropdown.ID()))
		pressTab(w, false, search.ID())
		state.SetOpen(false)
		pressTab(w, false, first.ID()) // Closed search lost eligibility before choosing a stop.
		Expect(p.intent).To(BeZero())

		tabState.Select("other")
		last.acceptTab = false
		for _, id := range []ui.ID{tabs.ID(), hidden.ID(), first.ID()} {
			pressTab(w, false, id)
		}
	})

	It("relayouts after focus changes, synchronizes native input, and clears old preedit on blur", func() {
		text := widget.NewTextState()
		editor := widget.NewInputBox("editor", text, style, nil)
		button := widget.NewButton("button", "Button", style, nil)
		w, err := newWindow(p, ui.NewColumn("root", ui.NewSpaced(editor, ui.Edges{}, ui.Edges{}), button))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.layout(p.size)).To(Succeed())
		w.dirty = false
		pressTab(w, false, editor.ID())
		Expect(w.dirty && w.layoutDirty).To(BeTrue())
		Expect(p.intent).To(Equal(ui.TextInputIntent{Owner: editor.ID(), Mode: ui.TextInputText}))

		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventTextEditing, Text: "候補"}})).To(Succeed())
		preedit := And(HaveField("Type", ui.PaintText), HaveField("Text", "候補"))
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).To(ContainElement(preedit))

		pressTab(w, false, button.ID())
		Expect(p.intent).To(BeZero())
		Expect(editor.StateMetadata().Focus).To(BeFalse())
		pressTab(w, true, editor.ID())
		Expect(p.intent.Owner).To(Equal(editor.ID()))
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(p.commands).NotTo(ContainElement(preedit))
		Expect(text.Text()).To(BeEmpty())
	})

	It("does not traverse or dispatch suppressed native keyboard events", func() {
		var received []ui.EventType
		first := &customTabStop{testElement: &testElement{id: "first"}, acceptTab: true}
		first.event = func(_ *ui.EventContext, event ui.Event) bool {
			received = append(received, event.Type)
			return true
		}
		second := widget.NewButton("second", "Second", style, nil)
		w, err := newWindow(p, ui.NewColumn("root", first, second))
		Expect(err).NotTo(HaveOccurred())
		pressTab(w, false, first.ID())
		w.dirty, w.layoutDirty = false, false

		for _, result := range []sdl3.EventResult{
			{Event: ui.Event{Type: ui.EventKeyDown, Key: "Tab"}, SuppressKeyboard: true},
			{Event: ui.Event{Type: ui.EventKeyDown, Key: "LeftTab"}, Shift: true, SuppressKeyboard: true},
			{Event: ui.Event{Type: ui.EventKeyDown, Key: "Enter"}, SuppressKeyboard: true},
			{Event: ui.Event{Type: ui.EventKeyUp, Key: "Tab"}, SuppressKeyboard: true},
		} {
			Expect(w.routeNative(result)).To(Succeed())
			Expect(w.router.Focused()).To(Equal(first.ID()))
		}
		Expect(received).To(BeEmpty())
		Expect(w.dirty || w.layoutDirty).To(BeFalse())

		for _, kind := range []ui.EventType{ui.EventKeyDown, ui.EventKeyUp} {
			Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: kind, Key: "Enter"}})).To(Succeed())
		}
		Expect(received).To(Equal([]ui.EventType{ui.EventKeyDown, ui.EventKeyUp}))
		pressTab(w, false, second.ID())
	})

	It("consumes Tab without changing focus or dirtiness when no control opts in", func() {
		plain := &testElement{id: "plain", event: func(_ *ui.EventContext, _ ui.Event) bool {
			Fail("native Tab must not be dispatched as an ordinary key")
			return false
		}}
		w, err := newWindow(p, ui.NewColumn("root", widget.NewLabel("label", "Label", style), plain))
		Expect(err).NotTo(HaveOccurred())
		w.dirty, w.layoutDirty = false, false
		pressTab(w, true, "")
		Expect(w.router.Focus(plain.ID())).To(Succeed())
		pressTab(w, false, plain.ID())
		Expect(w.dirty || w.layoutDirty).To(BeFalse())
		Expect(p.intent).To(BeZero())
	})
})
