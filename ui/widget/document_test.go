package widget

import (
	"strings"
	"unicode/utf8"
	"unsafe"

	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("DocumentState", func() {
	expectSelection := func(state *DocumentState, wantAnchor, wantActive int) {
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(wantAnchor), "anchor")
		Expect(active).To(Equal(wantActive), "active")
	}

	ginkgo.It("starts empty and validates grapheme boundaries after normalization", func() {
		var state DocumentState
		Expect(state.Text()).To(BeEmpty())
		expectSelection(&state, 0, 0)
		Expect(state.SetSelection(0, 0)).To(Succeed())
		Expect(state.Undo()).To(BeFalse())
		Expect(state.Redo()).To(BeFalse())

		state.SetText("a\r\ne\u0301👩🏽‍💻")
		expectSelection(&state, len(state.Text()), len(state.Text()))
		Expect(state.SetSelection(5, 2)).To(Succeed())
		for _, offset := range []int{-1, 3, 4, 9, len(state.Text()) + 1} {
			Expect(state.SetSelection(offset, 2)).To(MatchError("widget: selection endpoints must be grapheme boundaries"))
			Expect(state.SetSelection(5, offset)).To(MatchError("widget: selection endpoints must be grapheme boundaries"))
			expectSelection(&state, 5, 2)
		}
	})

	ginkgo.It("normalizes all supported newlines and replaces each malformed byte and NUL", func() {
		var state DocumentState
		var changes []string
		state.onChange = func(text string) { changes = append(changes, text) }
		const raw = "x\r\n\r\r\n\n\u0085\u2028\u2029\x00\xff\xfe\xe2\x82Z\ufffd"
		const normalized = "x\n\n\n\n\n\n\n\ufffd\ufffd\ufffd\ufffd\ufffdZ\ufffd"
		state.SetText(raw)
		Expect(state.Text()).To(Equal(normalized))
		Expect(utf8.ValidString(state.Text())).To(BeTrue())
		Expect(changes).To(BeEmpty())
		Expect(state.replace(0, len(normalized), raw)).To(BeFalse())
		Expect(state.replace(0, len(normalized), "\r\n\xff")).To(BeTrue())
		Expect(changes).To(Equal([]string{"\n\ufffd"}))
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Redo()).To(BeTrue())
		Expect(changes).To(Equal([]string{"\n\ufffd", normalized, "\n\ufffd"}))
	})

	ginkgo.It("restores the exact directional selection even when the splice joins clusters", func() {
		var state DocumentState
		state.SetText("header\na\n\u0301z")
		Expect(state.SetSelection(9, 8)).To(Succeed())
		Expect(state.replace(8, 9, "")).To(BeTrue())
		Expect(state.Text()).To(Equal("header\na\u0301z"))
		expectSelection(&state, 10, 10)
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Text()).To(Equal("header\na\n\u0301z"))
		expectSelection(&state, 9, 8)
		Expect(state.SetSelection(7, 11)).To(Succeed())
		Expect(state.Redo()).To(BeTrue())
		Expect(state.Text()).To(Equal("header\na\u0301z"))
		expectSelection(&state, 10, 10)

		state.SetText("a👩💻b")
		Expect(state.SetSelection(9, 1)).To(Succeed())
		Expect(state.replace(5, 5, "\u200d")).To(BeTrue())
		Expect(state.Text()).To(Equal("a👩‍💻b"))
		expectSelection(&state, 12, 12)
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Text()).To(Equal("a👩💻b"))
		expectSelection(&state, 9, 1)
		Expect(state.Redo()).To(BeTrue())
		expectSelection(&state, 12, 12)
	})

	ginkgo.It("keeps redo after a no-op but clears it on a new edit or a silent reset", func() {
		var state DocumentState
		var changes []string
		state.onChange = func(text string) { changes = append(changes, text) }
		state.SetText("start")
		Expect(state.replace(5, 5, "?")).To(BeTrue())
		Expect(state.Undo()).To(BeTrue())
		Expect(state.SetSelection(5, 0)).To(Succeed())
		Expect(state.replace(0, 5, "start")).To(BeFalse())
		expectSelection(&state, 5, 5)
		Expect(state.CanRedo()).To(BeTrue())
		Expect(state.replace(5, 5, "!")).To(BeTrue())
		Expect(state.CanRedo()).To(BeFalse())
		Expect(state.CanUndo()).To(BeTrue())
		Expect(state.SetSelection(2, 0)).To(Succeed())
		state.SetText("start!")
		Expect(state.CanUndo()).To(BeFalse())
		Expect(state.CanRedo()).To(BeFalse())
		expectSelection(&state, 6, 6)
		Expect(state.replace(6, 6, "!")).To(BeTrue())
		Expect(state.Undo()).To(BeTrue())
		Expect(state.CanRedo()).To(BeTrue())
		state.SetText("start!")
		Expect(state.CanRedo()).To(BeFalse())
		Expect(changes).To(Equal([]string{"start?", "start", "start!", "start!!", "start!"}))
	})

	ginkgo.It("commits the cursor and selection before calling reentrant change handlers", func() {
		var state DocumentState
		var changes []string
		state.onChange = func(text string) {
			Expect(state.Text()).To(Equal(text))
			changes = append(changes, text)
			switch len(changes) {
			case 1:
				Expect(state.CanUndo()).To(BeTrue())
				expectSelection(&state, 1, 1)
				Expect(state.Undo()).To(BeTrue())
			case 2:
				Expect(state.CanRedo()).To(BeTrue())
				expectSelection(&state, 0, 0)
				Expect(state.Redo()).To(BeTrue())
			case 3:
				Expect(state.CanRedo()).To(BeFalse())
				expectSelection(&state, 1, 1)
				state.SetText("reset")
			}
		}
		Expect(state.replace(0, 0, "x")).To(BeTrue())
		Expect(changes).To(Equal([]string{"x", "", "x"}))
		Expect(state.Text()).To(Equal("reset"))
		Expect(state.CanUndo()).To(BeFalse())
		Expect(state.CanRedo()).To(BeFalse())
	})

	ginkgo.It("keeps at most 100 edits across undo and redo", func() {
		var state DocumentState
		for i := range 105 {
			Expect(state.replace(i, i, "x")).To(BeTrue())
		}
		for range 100 {
			Expect(state.Undo()).To(BeTrue())
		}
		Expect(state.Undo()).To(BeFalse())
		Expect(state.Text()).To(Equal("xxxxx"))
		for range 100 {
			Expect(state.Redo()).To(BeTrue())
		}
		Expect(state.Redo()).To(BeFalse())
		Expect(state.Text()).To(HaveLen(105))
	})

	ginkgo.It("caps the combined byte cost of removed and inserted data across undo and redo", func() {
		const chunkSize = 2 << 20
		original := strings.Repeat("a", chunkSize)
		var state DocumentState
		state.SetText(original)
		for _, letter := range []string{"b", "c", "d"} {
			Expect(state.replace(0, chunkSize, strings.Repeat(letter, chunkSize))).To(BeTrue())
		}
		Expect(state.historyBytes).To(Equal(8 << 20))
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Undo()).To(BeFalse())
		Expect(state.Text()[0]).To(Equal(byte('b')))
		Expect(state.historyBytes).To(Equal(8 << 20))
		Expect(state.replace(0, chunkSize, "e")).To(BeTrue())
		Expect(state.CanRedo()).To(BeFalse())
		Expect(state.historyBytes).To(Equal(chunkSize + 1))
		Expect(state.history[:cap(state.history)][1]).To(Equal(documentEdit{}))
	})

	ginkgo.It("commits an oversized edit without retaining history that cannot be replayed", func() {
		var state DocumentState
		var notifications int
		state.onChange = func(text string) { notifications++ }
		Expect(state.replace(0, 0, "x")).To(BeTrue())
		Expect(state.replace(1, 1, "y")).To(BeTrue())
		Expect(state.Undo()).To(BeTrue())
		const oversized = 8<<20 + 1
		Expect(state.replace(0, 1, strings.Repeat("z", oversized))).To(BeTrue())
		Expect(state.Text()).To(HaveLen(oversized))
		Expect(notifications).To(Equal(4))
		Expect(state.CanUndo()).To(BeFalse())
		Expect(state.CanRedo()).To(BeFalse())
		Expect(state.history).To(BeNil())
		Expect(state.historyBytes).To(BeZero())
		Expect(state.replace(oversized, oversized, "!")).To(BeTrue())
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Text()).To(HaveLen(oversized))
	})

	ginkgo.It("copies small splice payloads and surviving text out of large backing strings", func() {
		var state DocumentState
		large := strings.Repeat("a", 1<<20)
		state.SetText(large[:2])
		Expect(unsafe.StringData(state.Text()) == unsafe.StringData(large)).To(BeFalse())

		state.SetText(large)
		before := state.Text()
		Expect(state.replace(0, 1, "x")).To(BeTrue())
		Expect(unsafe.StringData(state.history[0].removed) == unsafe.StringData(before)).To(BeFalse())
		Expect(state.replace(0, len(state.Text()), large[:1])).To(BeTrue())
		Expect(unsafe.StringData(state.Text()) == unsafe.StringData(large)).To(BeFalse())
		Expect(unsafe.StringData(state.history[1].added) == unsafe.StringData(large)).To(BeFalse())

		state.SetText(large)
		before = state.Text()
		Expect(state.replace(1, len(before), "")).To(BeTrue())
		Expect(unsafe.StringData(state.Text()) == unsafe.StringData(before)).To(BeFalse())
	})
})
