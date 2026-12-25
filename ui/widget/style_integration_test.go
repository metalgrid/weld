package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Widget style integration", func() {
	ginkgo.It("applies button styles before layout and preserves defaults", func() {
		button := NewButton(ui.ID("save"), "Save", DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}
		initial, err := button.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())

		button.SetInlineStyle("padding: 20")
		styled, err := button.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(styled.Width).To(BeNumerically(">", initial.Width))

		button.SetInlineStyle("")
		sheet, err := ui.ParseStyleSheet(`button { font-size: 22; }`)
		Expect(err).NotTo(HaveOccurred())
		_, err = button.Layout(&ui.LayoutContext{StyleSheet: sheet}, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.FontSize).To(Equal(float32(22)))
	})

	ginkgo.It("applies checkbox type selectors", func() {
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", NewCheckboxState(), DefaultStyle(), nil)
		sheet, err := ui.ParseStyleSheet(`checkbox { padding: 7; font-size: 20; }`)
		Expect(err).NotTo(HaveOccurred())
		_, err = checkbox.Layout(&ui.LayoutContext{StyleSheet: sheet}, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(checkbox.style.Padding).To(Equal(float32(7)))
		Expect(checkbox.style.FontSize).To(Equal(float32(20)))
	})

	ginkgo.It("suppresses disabled button events and resolves disabled styles", func() {
		clicks := 0
		button := NewButton(ui.ID("save"), "Save", DefaultStyle(), func() { clicks++ })
		router := ui.Router{}
		Expect(router.Register(button)).To(Succeed())
		_, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: button.ID()})
		Expect(err).NotTo(HaveOccurred())
		_, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: button.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(clicks).To(Equal(1))

		Expect(router.SetDisabled(button.ID(), true)).To(Succeed())
		_, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: button.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(clicks).To(Equal(1))
		sheet, err := ui.ParseStyleSheet(`button:disabled { padding: 14; }`)
		Expect(err).NotTo(HaveOccurred())
		_, err = button.Layout(&ui.LayoutContext{StyleSheet: sheet}, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.Padding).To(Equal(float32(14)))
	})

	ginkgo.It("applies label inline declarations to layout", func() {
		label := NewLabel(ui.ID("title"), "Title", DefaultStyle())
		label.SetInlineStyle("padding: 18; font-size: 20")
		_, err := label.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(label.style.Padding).To(Equal(float32(18)))
		Expect(label.style.FontSize).To(Equal(float32(20)))
	})

	ginkgo.It("distinguishes input and password type selectors", func() {
		input := NewInputBox(ui.ID("input"), NewTextState(), DefaultStyle(), nil)
		password := NewPasswordBox(ui.ID("password"), NewTextState(), DefaultStyle(), nil)
		sheet, err := ui.ParseStyleSheet(`input { padding: 6; } password { padding: 9; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: sheet}
		_, err = input.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		_, err = password.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(input.style.Padding).To(Equal(float32(6)))
		Expect(password.style.Padding).To(Equal(float32(9)))
	})

	ginkgo.It("applies list and radio selectors", func() {
		list := NewList(ui.ID("list"), []string{"One"}, NewListState(), DefaultStyle(), nil)
		radio := NewRadio(ui.ID("radio"), NewRadioGroupState(), "One", DefaultStyle(), nil)
		sheet, err := ui.ParseStyleSheet(`list { padding: 5; item-gap: 7; } radio { indicator-size: 22; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: sheet}
		_, err = list.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		_, err = radio.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(list.style.Padding).To(Equal(float32(5)))
		Expect(list.style.ItemGap).To(Equal(float32(7)))
		Expect(radio.style.IndicatorSize).To(Equal(float32(22)))
	})

	ginkgo.It("propagates styles through radio groups and tabs", func() {
		group := NewRadioGroup(ui.ID("group"), []RadioOption{{ID: ui.ID("one"), Label: "One"}}, NewRadioGroupState(), DefaultStyle(), nil)
		label := NewLabel(ui.ID("content"), "Content", DefaultStyle())
		tabs := NewTabs(ui.ID("tabs"), []TabItem{{ID: ui.ID("panel"), Label: "Panel", Content: label}}, NewTabState(), DefaultStyle(), nil)
		sheet, err := ui.ParseStyleSheet(`radio-group { padding: 4; } radio { padding: 8; } tabs { padding: 6; } label { font-size: 21; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: sheet}
		_, err = group.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		_, err = tabs.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(group.style.Padding).To(Equal(float32(4)))
		Expect(group.radios[0].style.Padding).To(Equal(float32(8)))
		Expect(tabs.style.Padding).To(Equal(float32(6)))
		Expect(label.style.FontSize).To(Equal(float32(21)))
	})

	ginkgo.It("applies tree and typography selectors", func() {
		tree := NewTree(ui.ID("tree"), &TreeNode{ID: ui.ID("root"), Label: "Root"}, NewTreeState(), DefaultStyle(), nil)
		font := NewFontPicker(ui.ID("font"), []string{"regular.ttf"}, NewSelectionState(), DefaultStyle(), nil)
		size := NewFontSizePicker(ui.ID("size"), []float32{12}, NewSelectionState(), DefaultStyle(), nil)
		sheet, err := ui.ParseStyleSheet(`tree { padding: 5; item-gap: 7; } font-picker { padding: 6; } font-size-picker { padding: 9; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: sheet}
		_, err = tree.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		_, err = font.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		_, err = size.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.style.Padding).To(Equal(float32(5)))
		Expect(tree.style.ItemGap).To(Equal(float32(7)))
		Expect(font.style.Padding).To(Equal(float32(6)))
		Expect(size.style.Padding).To(Equal(float32(9)))
	})

	ginkgo.It("routes pointer state through radio group children", func() {
		group := NewRadioGroup(ui.ID("group"), []RadioOption{{ID: ui.ID("one"), Label: "One"}}, NewRadioGroupState(), DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(group)).To(Succeed())
		_, err := group.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		rect := group.rowRects[0]
		pointer := ui.Point{X: group.style.Margin.Left + rect.X + 1, Y: group.style.Margin.Top + rect.Y + 1}

		_, err = router.Route(ui.Event{Type: ui.EventPointerMove, Target: group.ID(), Pointer: pointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(group.radios[0].state.Hover).To(BeTrue())
		_, err = router.Route(ui.Event{Type: ui.EventPointerDown, Target: group.ID(), Pointer: pointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(group.radios[0].state.Active).To(BeTrue())
		_, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: group.ID(), Pointer: pointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(group.radios[0].state.Active).To(BeFalse())
	})

	ginkgo.It("does not move focus for a disabled tab panel", func() {
		panel := NewInputBox(ui.ID("panel"), NewTextState(), DefaultStyle(), nil)
		other := NewInputBox(ui.ID("other"), NewTextState(), DefaultStyle(), nil)
		tabs := NewTabs(ui.ID("tabs"), []TabItem{{ID: ui.ID("panel-tab"), Label: "Panel", Content: panel}}, NewTabState(), DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(tabs)).To(Succeed())
		Expect(router.Register(panel)).To(Succeed())
		Expect(router.Register(other)).To(Succeed())
		_, err := tabs.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(router.Focus(other.ID())).To(Succeed())
		Expect(router.SetDisabled(panel.ID(), true)).To(Succeed())
		rect := tabs.contentRect
		pointer := ui.Point{X: tabs.style.Margin.Left + rect.X + 1, Y: tabs.style.Margin.Top + rect.Y + 1}

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: pointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeFalse())
		Expect(router.Focused()).To(Equal(other.ID()))
	})

	ginkgo.It("does not move focus for a disabled radio", func() {
		group := NewRadioGroup(ui.ID("group"), []RadioOption{{ID: ui.ID("one"), Label: "One"}}, NewRadioGroupState(), DefaultStyle(), nil)
		radio := group.radios[0]
		other := NewButton(ui.ID("other"), "Other", DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(group)).To(Succeed())
		Expect(router.Register(radio)).To(Succeed())
		Expect(router.Register(other)).To(Succeed())
		_, err := group.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 300}})
		Expect(err).NotTo(HaveOccurred())
		Expect(router.Focus(other.ID())).To(Succeed())
		Expect(router.SetDisabled(radio.ID(), true)).To(Succeed())
		rect := group.rowRects[0]
		pointer := ui.Point{X: group.style.Margin.Left + rect.X + 1, Y: group.style.Margin.Top + rect.Y + 1}

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: group.ID(), Pointer: pointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeFalse())
		Expect(router.Focused()).To(Equal(other.ID()))
	})
})
