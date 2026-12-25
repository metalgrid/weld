package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File themes on Tree rows", func() {
	ginkgo.It("keeps the last committed row colors when either layout mode fails", func() {
		tree := NewTree("tree", &TreeNode{ID: "root", Label: "Root"}, NewTreeState(), DefaultStyle(), nil)
		expectPartColorLayoutCommit(tree, func() []partColors { return []partColors{tree.rowColors} })
	})

	ginkgo.It("makes row fills transparent without clearing the host gradient or disclosure", func() {
		state := NewTreeState()
		state.SetExpanded("root", true)
		state.Select("child")
		tree := NewTree("tree", &TreeNode{ID: "root", Label: "Root", Children: []*TreeNode{
			{ID: "child", Label: "Child"},
		}}, state, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			tree { gradient: linear-gradient(to bottom, #123, #234); }
			tree::part(row) { color: transparent; }
			tree:focus::part(row) { background-color: transparent; }
		`, "", "")
		Expect(paths.load(tree)).Error().NotTo(HaveOccurred())
		constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 150}}
		size, err := tree.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		before := hostPaintCommands(tree)
		gradients := func(commands []ui.PaintCommand) []ui.PaintCommand {
			var fills []ui.PaintCommand
			for _, command := range commands {
				if command.Type == ui.PaintGradient {
					fills = append(fills, command)
				}
			}
			return fills
		}
		// With only color set, the host, disclosure and selected row all keep their gradients.
		Expect(gradients(before)).To(HaveLen(3))
		tree.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(tree.Layout(nil, constraints)).To(Equal(size))
		after := hostPaintCommands(tree)
		Expect(gradients(after)).To(Equal(gradients(before)[:2]))
		Expect(after).To(ContainElements(
			And(HaveField("Type", ui.PaintText), HaveField("Text", "Root"), HaveField("Color", ui.Color{})),
			And(HaveField("Type", ui.PaintText), HaveField("Text", "Child"), HaveField("Color", ui.Color{})),
			And(HaveField("Type", ui.PaintRect), HaveField("Rect", gradients(before)[2].Rect), HaveField("Color", ui.Color{})),
		))
		Expect(state.Selected()).To(Equal(ui.ID("child")))
	})
})
