package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Tabs and tree visual paint paths", func() {
	ginkgo.It("uses themed commands for tab and tree rectangles", func() {
		style := DefaultStyle()
		style.BorderRadius = 8
		tabs := NewTabs(ui.ID("tabs"), []TabItem{{ID: ui.ID("one"), Label: "One"}}, NewTabState(), style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(tabs), ui.PaintRoundedRect)).To(Equal(2))

		root := &TreeNode{ID: ui.ID("root"), Label: "Root", Children: []*TreeNode{{ID: ui.ID("child"), Label: "Child"}}}
		state := NewTreeState()
		state.SetExpanded(root.ID, true)
		state.Select(root.ID)
		tree := NewTree(ui.ID("tree"), root, state, style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(tree), ui.PaintRoundedRect)).To(Equal(3))
	})

	ginkgo.It("invalidates cached tree measurements when the file palette changes the font size", func() {
		style := DefaultStyle()
		style.Padding = 0
		calls := 0
		context := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		root := &TreeNode{ID: ui.ID("root"), Label: "Root"}
		tree := NewTree(ui.ID("tree"), root, NewTreeState(), style, nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}
		_, err := tree.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		firstCalls := calls
		_, err = tree.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls))

		paths := newFileThemePaths("", "", `tree { font-size: 30px; }`)
		theme, err := paths.load(tree)
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls))

		Expect(theme.SetDark(true)).To(Succeed())
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls + 1))
		Expect(tree.style.FontSize).To(Equal(float32(30)))
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls + 1))
	})
})
