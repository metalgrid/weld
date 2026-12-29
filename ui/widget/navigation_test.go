package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Arrow navigation", func() {
	ginkgo.DescribeTable("starts at the correct end and wraps", func(stale bool, key ui.Key, first, second int) {
		ids := []ui.ID{"a", "b", "c"}
		ls, rs, ts := NewListState(), NewRadioGroupState(), NewTreeState()
		ts.SetExpanded("a", true)
		if stale {
			ls.Select(7)
			rs.Select("removed")
			ts.Select("removed")
		}
		var calls []ui.ID
		record := func(id ui.ID) { calls = append(calls, id) }
		list := NewList("list", []string{"a", "b", "c"}, ls, DefaultStyle(), func(i int) { record(ids[i]) })
		group := NewRadioGroup("group", []RadioOption{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "C"}}, rs, DefaultStyle(), record)
		tree := NewTree("tree", &TreeNode{ID: "a", Label: "A", Children: []*TreeNode{{ID: "b", Label: "B"}, {ID: "c", Label: "C"}}}, ts, DefaultStyle(), record)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 200}}
		_, err := list.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		_, err = tree.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		for _, i := range []int{first, second} {
			calls = nil
			event := ui.Event{Type: ui.EventKeyDown, Key: key, Target: list.ID()}
			Expect(list.HandleEvent(nil, event)).To(BeTrue())
			event.Target = group.ID()
			Expect(group.HandleEvent(nil, event)).To(BeTrue())
			event.Target = tree.ID()
			Expect(tree.HandleEvent(nil, event)).To(BeTrue())
			Expect(calls).To(Equal([]ui.ID{ids[i], ids[i], ids[i]}))
			Expect(ls.Selected()).To(Equal(i))
			Expect(rs.Selected()).To(Equal(ids[i]))
			Expect(ts.Selected()).To(Equal(ids[i]))
			if key == "ArrowUp" {
				key = "ArrowDown"
			} else {
				key = "ArrowUp"
			}
		}
	}, ginkgo.Entry("up", false, ui.Key("ArrowUp"), 2, 0), ginkgo.Entry("down", false, ui.Key("ArrowDown"), 0, 2), ginkgo.Entry("up after removal", true, ui.Key("ArrowUp"), 2, 0), ginkgo.Entry("down after removal", true, ui.Key("ArrowDown"), 0, 2))
	ginkgo.It("ignores empty collections and selects the only row", func() {
		for _, key := range []ui.Key{"ArrowUp", "ArrowDown"} {
			ls, rs, ts := NewListState(), NewRadioGroupState(), NewTreeState()
			event := ui.Event{Type: ui.EventKeyDown, Key: key, Target: "widget"}
			Expect(NewList("widget", nil, ls, DefaultStyle(), nil).HandleEvent(nil, event)).To(BeFalse())
			Expect(NewRadioGroup("widget", nil, rs, DefaultStyle(), nil).HandleEvent(nil, event)).To(BeFalse())
			tree := NewTree("widget", &TreeNode{ID: "only", Label: "Only"}, ts, DefaultStyle(), nil)
			Expect(tree.HandleEvent(nil, event)).To(BeFalse())
			constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 200}}
			list := NewList("widget", []string{"Only"}, ls, DefaultStyle(), nil)
			_, err := list.Layout(nil, constraints)
			Expect(err).NotTo(HaveOccurred())
			_, err = tree.Layout(nil, constraints)
			Expect(err).NotTo(HaveOccurred())
			Expect(list.HandleEvent(nil, event)).To(BeTrue())
			Expect(NewRadioGroup("widget", []RadioOption{{ID: "only", Label: "Only"}}, rs, DefaultStyle(), nil).HandleEvent(nil, event)).To(BeTrue())
			Expect(tree.HandleEvent(nil, event)).To(BeTrue())
			Expect(ls.Selected()).To(Equal(0))
			Expect(rs.Selected()).To(Equal(ui.ID("only")))
			Expect(ts.Selected()).To(Equal(ui.ID("only")))
		}
	})
})
