package widget

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Tree", func() {
	ginkgo.It("expands a node through pointer input", func() {
		state := NewTreeState()
		root := &TreeNode{
			ID:    ui.ID("root"),
			Label: "Root",
			Children: []*TreeNode{
				{ID: ui.ID("child"), Label: "Child"},
			},
		}
		tree := NewTree(ui.ID("tree"), root, state, DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(tree)).To(Succeed())
		_, err := tree.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 200}})
		Expect(err).NotTo(HaveOccurred())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: tree.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{
			Type:    ui.EventPointerUp,
			Target:  tree.ID(),
			Pointer: ui.Point{X: 10, Y: 10},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Expanded(root.ID)).To(BeTrue())
	})

	ginkgo.It("selects a leaf and paints the tree", func() {
		state := NewTreeState()
		root := &TreeNode{ID: ui.ID("root"), Label: "Root"}
		tree := NewTree(ui.ID("tree"), root, state, DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(tree)).To(Succeed())
		_, err := tree.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		tree.Paint(context)
		Expect(context.Commands()).NotTo(BeEmpty())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: tree.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{
			Type:    ui.EventPointerUp,
			Target:  tree.ID(),
			Pointer: ui.Point{X: 30, Y: 10},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Selected()).To(Equal(root.ID))
	})

	ginkgo.It("collapses branches and caches measurements", func() {
		root := &TreeNode{ID: ui.ID("root"), Label: "Root"}
		for i := range 20 {
			root.Children = append(root.Children, &TreeNode{
				ID:    ui.ID(fmt.Sprintf("child-%d", i)),
				Label: "Child",
			})
		}
		state := NewTreeState()
		state.SetExpanded(root.ID, true)
		style := DefaultStyle()
		style.Padding = 0
		calls := 0
		context := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		tree := NewTree(ui.ID("tree"), root, state, style, nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 25}}
		_, err := tree.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(21))
		Expect(len(tree.visible)).To(BeNumerically("<", len(tree.rows)))

		tree.toggleNode(0)
		Expect(state.Expanded(root.ID)).To(BeFalse())
		_, err = tree.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(len(tree.rows)).To(Equal(1))
		Expect(calls).To(Equal(21))
	})

	ginkgo.It("scrolls and collapses through input events", func() {
		root := &TreeNode{ID: ui.ID("root"), Label: "Root"}
		for i := range 20 {
			root.Children = append(root.Children, &TreeNode{
				ID:    ui.ID(fmt.Sprintf("child-%d", i)),
				Label: "Child",
			})
		}
		state := NewTreeState()
		state.SetExpanded(root.ID, true)
		tree := NewTree(ui.ID("tree"), root, state, DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(tree)).To(Succeed())
		_, err := tree.Layout(nil, ui.Constraints{Max: ui.Size{Width: 200, Height: 60}})
		Expect(err).NotTo(HaveOccurred())

		handled, err := router.Route(ui.Event{Type: ui.EventMouseWheel, Target: tree.ID(), Wheel: ui.Point{Y: -1}})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Offset()).To(BeNumerically(">", 0))

		state.SetOffset(0)
		_, err = tree.Layout(nil, ui.Constraints{Max: ui.Size{Width: 200, Height: 60}})
		Expect(err).NotTo(HaveOccurred())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerDown, Target: tree.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{
			Type:    ui.EventPointerUp,
			Target:  tree.ID(),
			Pointer: ui.Point{X: 10, Y: 10},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Expanded(root.ID)).To(BeFalse())
	})
})
