package main

import (
	"slices"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("The public example", func() {
	var b *board
	BeforeEach(func() {
		b = &board{model: newBoardModel()}
		for where := range b.views {
			b.views[where] = &laneView{board: b, lane: lane(where)}
		}
	})

	It("builds both themed trees with stable, unique card IDs and an append slot", func() {
		for where, v := range b.views {
			tree, err := v.buildTree("Ready.")
			Expect(err).NotTo(HaveOccurred())
			_, err = tree.root.Layout(nil, ui.Constraints{Max: ui.Size{Width: 456, Height: 536}})
			Expect(err).NotTo(HaveOccurred())
			ids := make(map[ui.ID]bool)
			var visit func(ui.Element)
			visit = func(element ui.Element) {
				id := element.ID()
				Expect(id).NotTo(BeEmpty())
				Expect(ids[id]).To(BeFalse(), "duplicate ID %q", id)
				ids[id] = true
				if parent, ok := element.(ui.InputChildrenProvider); ok {
					parent.InputChildren(func(child ui.Element, visible bool) bool {
						if visible {
							visit(child)
						}
						return true
					})
				}
			}
			visit(tree.root)
			for _, row := range b.model.rows[where] {
				Expect(ids).To(HaveKey(focusID(row.id)))
			}
			Expect(ids).To(HaveKey(v.id("append")))
			Expect(ids).To(HaveKey(v.id("scroll")))
			Expect(tree.scroll.TabStop()).To(BeTrue(), "both initial lists must overflow")
		}
	})

	It("builds an append target even when the lane is empty", func() {
		v := b.views[review]
		b.model.rows[review] = nil
		tree, err := v.buildTree("Ready.")
		Expect(err).NotTo(HaveOccurred())
		var ids []ui.ID
		tree.scroll.InputChildren(func(doc ui.Element, _ bool) bool {
			doc.(ui.InputChildrenProvider).InputChildren(func(row ui.Element, _ bool) bool {
				ids = append(ids, row.ID())
				return true
			})
			return true
		})
		Expect(ids).To(Equal([]ui.ID{v.id("append")}))
	})

	It("exposes row-specific Up, Down and Transfer commands that respect the current model", func() {
		v := b.views[inbox]
		source := cardRef{inbox, b.model.rows[inbox][0].id}
		commands := v.commands(source)
		Expect(commands).To(HaveLen(3))
		up, down, send := commands[0], commands[1], commands[2]
		Expect(up.Shortcut).To(Equal("Ctrl+ArrowUp"))
		Expect(down.Shortcut).To(Equal("Ctrl+ArrowDown"))
		Expect(send.Shortcut).To(Equal("Ctrl+T"))
		Expect(up.Enabled()).To(BeFalse())
		Expect(down.Enabled()).To(BeTrue())
		Expect(send.Enabled()).To(BeTrue())

		b.drag = &gesture{source: source}
		Expect(down.Enabled()).To(BeFalse())
		Expect(send.Enabled()).To(BeFalse())
		b.drag = nil

		b.views[review].pending = &refresh{}
		Expect(down.Enabled()).To(BeTrue())
		Expect(send.Enabled()).To(BeFalse())
		b.views[review].pending = nil

		Expect(b.model.move(source, insertion{lane: review})).To(BeTrue())
		Expect(send.Enabled()).To(BeFalse())
	})

	It("leaves both lanes untouched if the other window has closed", func() {
		b.views[review].window = new(weld.Window) // The public zero handle is closed.
		inboxBefore := slices.Clone(b.model.rows[inbox])
		reviewBefore := slices.Clone(b.model.rows[review])
		source := cardRef{inbox, inboxBefore[0].id}
		target, ok := b.views[inbox].keyboardTarget(source, transfer)
		Expect(ok).To(BeTrue())
		Expect(b.commit(source, target)).To(MatchError(weld.ErrWindowClosed))
		Expect(b.model.rows[inbox]).To(Equal(inboxBefore))
		Expect(b.model.rows[review]).To(Equal(reviewBefore))
	})
})
