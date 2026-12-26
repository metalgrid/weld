package widget

import (
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("TextState selection", func() {
	expectSelection := func(state *TextState, wantAnchor, wantActive int) {
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(wantAnchor), "anchor")
		Expect(active).To(Equal(wantActive), "active")
	}

	ginkgo.It("starts collapsed at zero and rejects setting a selection on a nil receiver", func() {
		var state TextState
		expectSelection(&state, 0, 0)
		Expect(state.SetSelection(0, 0)).To(Succeed())
		Expect(state.revision).To(BeZero())
		Expect(state.SetSelection(0, 1)).NotTo(Succeed())

		var missing *TextState
		expectSelection(missing, 0, 0)
		Expect(missing.SetSelection(0, 0)).To(MatchError("widget: text state is required"))
	})

	ginkgo.It("stores reversed offsets in the state shared by input and password boxes", func() {
		state := NewTextState()
		state.SetText("あe\u0301!")
		input := NewInputBox("field", state, DefaultStyle(), nil)
		password := NewPasswordBox("private", state, DefaultStyle(), nil)

		Expect(input.state.SetSelection(6, 3)).To(Succeed())
		expectSelection(password.state, 6, 3)
		Expect(password.state.SetSelection(0, 6)).To(Succeed())
		expectSelection(input.state, 0, 6)
	})

	ginkgo.DescribeTable("rejects invalid endpoints without revealing them or changing state", func(anchor, active int) {
		state := NewTextState()
		state.SetText("あe\u0301!")
		Expect(state.SetSelection(6, 3)).To(Succeed())
		revision := state.revision

		Expect(state.SetSelection(anchor, active)).To(MatchError("widget: selection endpoints must be grapheme boundaries"))
		expectSelection(state, 6, 3)
		Expect(state.Text()).To(Equal("あe\u0301!"))
		Expect(state.revision).To(Equal(revision))
	},
		ginkgo.Entry("negative anchor", -1, 0),
		ginkgo.Entry("past-end active offset", 0, 8),
		ginkgo.Entry("continuation byte as anchor", 1, 6),
		ginkgo.Entry("combining code point as active offset", 0, 4),
		ginkgo.Entry("same invalid endpoint twice", 4, 4),
	)

	ginkgo.It("keeps public text helpers independent of selection and resets it only on a text change", func() {
		state := NewTextState()
		state.SetText("ae\u0301")
		expectSelection(state, 4, 4)
		Expect(state.SetSelection(1, 0)).To(Succeed())
		revision := state.revision
		state.SetText(state.Text())
		state.Append("")
		expectSelection(state, 1, 0)
		Expect(state.revision).To(Equal(revision))

		state.Backspace()
		Expect(state.Text()).To(Equal("a"))
		expectSelection(state, 1, 1)
		Expect(state.revision).To(Equal(revision + 1))
		Expect(state.SetSelection(0, 0)).To(Succeed())
		state.Append("\u0301")
		Expect(state.Text()).To(Equal("a\u0301"))
		expectSelection(state, 3, 3)
		state.SetText("x")
		expectSelection(state, 1, 1)
	})

	ginkgo.It("collapses an unshifted arrow toward its direction before moving by whole graphemes", func() {
		state := NewTextState()
		state.SetText("ae\u0301👩🏽‍💻!")
		afterEmoji := len(state.Text()) - 1
		Expect(state.SetSelection(afterEmoji, 1)).To(Succeed())
		state.moveRight(false)
		expectSelection(state, afterEmoji, afterEmoji)
		state.moveLeft(false)
		expectSelection(state, 4, 4)
		state.moveLeft(false)
		expectSelection(state, 1, 1)
		Expect(state.SetSelection(4, 1)).To(Succeed())
		state.moveLeft(false)
		expectSelection(state, 1, 1)
		state.moveRight(false)
		expectSelection(state, 4, 4)
	})

	ginkgo.It("extends from the same anchor across it and supports Home, End, and select all", func() {
		state := NewTextState()
		state.SetText("a🇨🇦b")
		Expect(state.SetSelection(1, 1)).To(Succeed())
		state.moveLeft(true)
		expectSelection(state, 1, 0)
		state.moveRight(true)
		expectSelection(state, 1, 1)
		state.moveRight(true)
		expectSelection(state, 1, 9)
		state.moveHome(true)
		expectSelection(state, 1, 0)
		state.moveEnd(true)
		expectSelection(state, 1, 10)
		state.moveHome(false)
		expectSelection(state, 0, 0)
		state.selectAll()
		expectSelection(state, 0, 10)
		state.moveEnd(false)
		expectSelection(state, 10, 10)
	})

	ginkgo.It("changes the caret revision only for a changed value or active offset", func() {
		state := NewTextState()
		state.SetText("abc")
		revision := state.revision
		state.moveRight(false)
		Expect(state.deleteSelection()).To(BeFalse())
		Expect(state.SetSelection(0, 3)).To(Succeed())
		state.selectAll()
		Expect(state.revision).To(Equal(revision))

		state.moveLeft(true)
		Expect(state.revision).To(Equal(revision + 1))
		Expect(state.replaceSelection("ab")).To(BeFalse())
		expectSelection(state, 2, 2)
		Expect(state.revision).To(Equal(revision + 1))

		Expect(state.deleteSelection()).To(BeTrue())
		Expect(state.Text()).To(Equal("ab"))
		expectSelection(state, 2, 2)
		Expect(state.revision).To(Equal(revision + 2))
	})

	ginkgo.It("replaces a reversed selection, inserts at a caret, and reports text changes", func() {
		state := NewTextState()
		state.SetText("a🇨🇦b")
		Expect(state.SetSelection(9, 1)).To(Succeed())
		Expect(state.replaceSelection("é")).To(BeTrue())
		Expect(state.Text()).To(Equal("aéb"))
		expectSelection(state, 3, 3)
		Expect(state.replaceSelection("!")).To(BeTrue())
		Expect(state.Text()).To(Equal("aé!b"))
		expectSelection(state, 4, 4)
		Expect(state.replaceSelection("")).To(BeFalse())
		expectSelection(state, 4, 4)
	})

	ginkgo.DescribeTable("deletes the selection or one adjacent grapheme", func(backward bool) {
		state := NewTextState()
		state.SetText("ae\u0301👩🏽‍💻!")
		afterEmoji := len(state.Text()) - 1
		edit := state.deleteSelection
		if backward {
			edit = state.backspaceSelection
		}
		Expect(state.SetSelection(afterEmoji, 4)).To(Succeed())
		Expect(edit()).To(BeTrue())
		Expect(state.Text()).To(Equal("ae\u0301!"))
		expectSelection(state, 4, 4)
		if backward {
			Expect(edit()).To(BeTrue())
			Expect(state.Text()).To(Equal("a!"))
			expectSelection(state, 1, 1)
			state.moveHome(false)
		} else {
			Expect(state.SetSelection(1, 1)).To(Succeed())
			Expect(edit()).To(BeTrue())
			Expect(state.Text()).To(Equal("a!"))
			expectSelection(state, 1, 1)
			state.moveEnd(false)
		}
		revision := state.revision
		Expect(edit()).To(BeFalse())
		Expect(state.revision).To(Equal(revision))
	},
		ginkgo.Entry("backspace", true),
		ginkgo.Entry("forward delete", false),
	)

	ginkgo.DescribeTable("lands after a joined grapheme when the nominal caret is inside it", func(before string, anchor, active int, insert, after string, caret int) {
		state := NewTextState()
		state.SetText(before)
		Expect(state.SetSelection(anchor, active)).To(Succeed())
		Expect(state.replaceSelection(insert)).To(BeTrue())
		Expect(state.Text()).To(Equal(after))
		expectSelection(state, caret, caret)
		Expect(state.SetSelection(caret, caret)).To(Succeed())
	},
		ginkgo.Entry("combining mark from the suffix", "\u0301!", 0, 0, "a", "a\u0301!", 3),
		ginkgo.Entry("inserted joiner with a pictograph on each side", "👩💻!", 4, 4, "\u200d", "👩‍💻!", len("👩‍💻")),
		ginkgo.Entry("removed grapheme leaves a regional-indicator pair", "🇨!🇦?", 5, 4, "", "🇨🇦?", len("🇨🇦")),
		ginkgo.Entry("removed grapheme leaves CRLF", "\r!\n", 1, 2, "", "\r\n", 2),
		ginkgo.Entry("inserted byte completes a previously malformed rune", "\xa9!", 0, 0, "\xc3", "é!", len("é")),
	)

	ginkgo.It("treats each malformed byte as its own grapheme and does not rewrite it", func() {
		state := NewTextState()
		value := "a\u0301\xff\xf0\x9f\ufffd\u0301"
		state.SetText(value)
		for _, offset := range []int{6, 5, 4, 3, 0} {
			state.moveLeft(false)
			expectSelection(state, offset, offset)
		}
		Expect(state.SetSelection(7, 7)).NotTo(Succeed())
		Expect(state.SetSelection(9, 9)).NotTo(Succeed())
		Expect(state.SetSelection(4, 4)).To(Succeed())
		Expect(state.deleteSelection()).To(BeTrue())
		Expect(state.Text()).To(Equal("a\u0301\xff\x9f\ufffd\u0301"))
		expectSelection(state, 4, 4)
		Expect(state.backspaceSelection()).To(BeTrue())
		Expect(state.Text()).To(Equal("a\u0301\x9f\ufffd\u0301"))
		expectSelection(state, 3, 3)
	})
})
