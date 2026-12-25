package widget

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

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

	ginkgo.It("routes disclosure and selection through live resolved rows while retaining external state", func() {
		root := &TreeNode{ID: "root", Label: "Root", Children: []*TreeNode{
			{ID: "first", Label: "First"},
			{ID: "second", Label: "Second"},
			{ID: "third", Label: "Third"},
		}}
		defaults := DefaultStyle()
		defaults.FontSize, defaults.Padding = 10, 1
		state := NewTreeState()
		var selections []ui.ID
		tree := NewTree("tree", root, state, defaults, func(id ui.ID) {
			selections = append(selections, id)
		})
		var router ui.Router
		Expect(router.Register(tree)).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 120, Height: 45}}
		calls := 0
		context := &ui.LayoutContext{Measure: func(_, _ string, size float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 2 * size, Height: size}, nil
		}}
		Expect(tree.Layout(context, constraints)).To(Equal(ui.Size{Width: 38, Height: 14}))
		tree.SetInlineStyle("color: invalid")
		Expect(tree.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("invalid inline style")))

		style := defaults
		style.FontPath, style.FontSize, style.Padding = "typed", 12, 2
		style.Margin = ui.Edges{Left: 7, Top: 3}
		style.SelectionColor = ui.Color{G: 200, A: 255}
		Expect(tree.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 51, Height: 23}))
		Expect(calls).To(Equal(2))
		paint := ui.NewPaintContext(ui.Point{})
		tree.Paint(paint)
		clip := ui.Rect{X: 7, Y: 3, Width: 44, Height: 20}
		Expect(paint.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintRect, Rect: clip, Color: style.BackgroundColor, Clip: &clip},
			{Type: ui.PaintRect, Rect: ui.Rect{X: 9, Y: 7, Width: 8, Height: 8}, Color: style.SelectionColor, Clip: &clip},
			{Type: ui.PaintText, Rect: ui.Rect{X: 25, Y: 7, Width: 24, Height: 12}, Text: "Root", FontPath: "typed", FontSize: 12, Color: style.TextColor, Clip: &clip},
		}))

		down := ui.Event{Type: ui.EventPointerDown, Target: tree.ID()}
		up := ui.Event{Type: ui.EventPointerUp, Target: tree.ID(), Pointer: ui.Point{X: 10, Y: 6}}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeTrue())
		Expect(router.Focused()).To(Equal(tree.ID()))
		Expect(state.Expanded(root.ID)).To(BeTrue())
		Expect(tree.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 51, Height: 45}))
		Expect(calls).To(Equal(5))
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowDown"})).To(BeTrue())
		Expect(state.Selected()).To(Equal(root.ID))
		Expect(router.Route(ui.Event{Type: ui.EventMouseWheel, Target: tree.ID(), Wheel: ui.Point{Y: -0.5}})).To(BeTrue())
		Expect(state.Offset()).To(Equal(float32(12)))

		style.FontSize, style.Padding = 16, 3
		style.Margin.Left, style.Margin.Top = 12, 6
		Expect(tree.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 66, Height: 45}))
		Expect(calls).To(Equal(9))
		Expect(state.Offset()).To(Equal(float32(12)))
		Expect(state.Selected()).To(Equal(root.ID))

		paint = ui.NewPaintContext(ui.Point{})
		tree.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(6))
		scrolledClip := ui.Rect{X: 12, Y: 6, Width: 54, Height: 39}
		Expect(paint.Commands()[5]).To(Equal(ui.PaintCommand{
			Type: ui.PaintText, Rect: ui.Rect{X: 31, Y: 44, Width: 32, Height: 16},
			Text: "Second", FontPath: "typed", FontSize: 16, Color: style.TextColor, Clip: &scrolledClip,
		}))

		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeFalse())
		Expect(state.Expanded(root.ID)).To(BeTrue())
		up.Pointer = ui.Point{X: 30, Y: 42}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("second")))
		Expect(selections).To(Equal([]ui.ID{"root", "second"}))

		Expect(tree.InlineStyle()).To(Equal("color: invalid"))
		tree.SetInlineStyle("")
		Expect(tree.Layout(context, constraints)).To(Equal(ui.Size{Width: 38, Height: 45}))
		Expect(calls).To(Equal(13))
		Expect(state.Expanded(root.ID)).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("second")))
	})

	ginkgo.It("rejects invalid resolved styles and missing state", func() {
		style := DefaultStyle()
		tree := NewTree("tree", nil, NewTreeState(), style, nil)
		style.FontSize = 0
		Expect(tree.LayoutResolved(nil, ui.Constraints{}, style)).Error().To(MatchError(ContainSubstring("font size must be positive")))
		missing := NewTree("missing", nil, nil, DefaultStyle(), nil)
		Expect(missing.LayoutResolved(nil, ui.Constraints{}, DefaultStyle())).Error().To(MatchError(ContainSubstring("tree state is required")))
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

	ginkgo.DescribeTable("remeasures a changed label under the same node ID",
		func(resolved bool) {
			child := &TreeNode{ID: "child", Label: "C"}
			root := &TreeNode{ID: "root", Label: "R", Children: []*TreeNode{child}}
			state := NewTreeState()
			state.SetExpanded(root.ID, true)
			style := DefaultStyle()
			style.Padding = 2
			tree := NewTree("tree", root, state, style, nil)
			constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
			var measured []string
			context := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
				measured = append(measured, text)
				return ui.Size{Width: float32(4 * len(text)), Height: float32(4 + len(text))}, nil
			}}
			layout := func() (ui.Size, error) {
				if resolved {
					return tree.LayoutResolved(context, constraints, style)
				}
				return tree.Layout(context, constraints)
			}

			Expect(layout()).To(Equal(ui.Size{Width: 24, Height: 22}))
			child.Label = "Wide"
			Expect(layout()).To(Equal(ui.Size{Width: 36, Height: 25}))
			Expect(layout()).To(Equal(ui.Size{Width: 36, Height: 25}))
			Expect(measured).To(Equal([]string{"R", "C", "Wide"}))

			paint := ui.NewPaintContext(ui.Point{})
			tree.Paint(paint)
			Expect(paint.Commands()).To(HaveLen(4))
			Expect(paint.Commands()[3].Text).To(Equal("Wide"))
			Expect(paint.Commands()[3].Rect).To(Equal(ui.Rect{X: 18, Y: 13, Width: 16, Height: 8}))
		},
		ginkgo.Entry("legacy", false),
		ginkgo.Entry("typed", true),
	)

	ginkgo.It("drops measurements for removed, renamed and collapsed rows", func() {
		child := &TreeNode{ID: "child", Label: "Child"}
		root := &TreeNode{ID: "root", Label: "Root", Children: []*TreeNode{child}}
		state := NewTreeState()
		state.SetExpanded(root.ID, true)
		tree := NewTree("tree", root, state, DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		calls := 0
		context := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())

		for i := range 12 {
			previousID := child.ID
			if i%2 == 0 {
				child = &TreeNode{Label: "Child"}
				root.Children = []*TreeNode{child}
			}
			child.ID = ui.ID(fmt.Sprintf("child-%d", i))
			Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
			Expect(tree.textCache).To(HaveLen(2))
			Expect(tree.textCache).NotTo(HaveKey(previousID))
			Expect(tree.textCache).To(HaveKey(child.ID))
		}
		Expect(calls).To(Equal(14))

		state.SetExpanded(root.ID, false)
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(tree.textCache).To(HaveLen(1))
		Expect(tree.textCache).To(HaveKey(root.ID))
		Expect(tree.rows).To(HaveLen(1))
		Expect(tree.rows[:cap(tree.rows)][1].node).To(BeNil())
		state.SetExpanded(root.ID, true)
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(15))
	})

	ginkgo.It("drops discarded rows even when measurement fails", func() {
		root := &TreeNode{ID: "root", Label: "Root", Children: []*TreeNode{
			{ID: "old", Label: "Old"}, {ID: "removed", Label: "Removed"},
		}}
		state := NewTreeState()
		state.SetExpanded(root.ID, true)
		style := DefaultStyle()
		tree := NewTree("tree", root, state, style, nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		measureErr := errors.New("cannot measure")
		fail := true
		context := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			if text == "New" && fail {
				return ui.Size{}, measureErr
			}
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		Expect(tree.LayoutResolved(context, constraints, style)).Error().NotTo(HaveOccurred())
		root.Children = []*TreeNode{{ID: "old", Label: "New"}}
		Expect(tree.LayoutResolved(context, constraints, style)).Error().To(MatchError(measureErr))
		Expect(tree.rows).To(HaveLen(2))
		Expect(tree.rows[:cap(tree.rows)][2].node).To(BeNil())
		Expect(tree.textCache).To(HaveLen(1))
		Expect(tree.textCache).To(HaveKey(root.ID))

		fail = false
		Expect(tree.LayoutResolved(context, constraints, style)).Error().NotTo(HaveOccurred())
		Expect(tree.textCache).To(HaveLen(2))
		Expect(tree.textCache["old"].label).To(Equal("New"))
	})

	ginkgo.It("does not cache the backing storage of node IDs or labels", func() {
		const label = "Label"
		const id = "node"
		padding := strings.Repeat("x", 64<<10)
		wideID := (id + padding)[:len(id)]
		wideLabel := (label + padding)[:len(label)]
		root := &TreeNode{ID: ui.ID(wideID), Label: wideLabel}
		tree := NewTree("tree", root, NewTreeState(), DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		calls := 0
		context := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())

		// Use distinct large allocations with the same string values on a cache hit.
		root.ID = ui.ID(strings.Clone(id + padding)[:len(id)])
		root.Label = strings.Clone(label + padding)[:len(label)]
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(1))
		Expect(tree.textCache).To(HaveLen(1))
		for key, cached := range tree.textCache {
			Expect(unsafe.StringData(string(key))).NotTo(BeIdenticalTo(unsafe.StringData(wideID)))
			Expect(unsafe.StringData(string(key))).NotTo(BeIdenticalTo(unsafe.StringData(string(root.ID))))
			Expect(unsafe.StringData(cached.label)).NotTo(BeIdenticalTo(unsafe.StringData(wideLabel)))
			Expect(unsafe.StringData(cached.label)).NotTo(BeIdenticalTo(unsafe.StringData(root.Label)))
		}

		root.Label = ("New" + padding)[:len("New")]
		Expect(tree.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(2))
		Expect(unsafe.StringData(tree.textCache[root.ID].label)).NotTo(BeIdenticalTo(unsafe.StringData(root.Label)))
		for key := range tree.textCache {
			Expect(unsafe.StringData(string(key))).NotTo(BeIdenticalTo(unsafe.StringData(string(root.ID))))
		}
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
