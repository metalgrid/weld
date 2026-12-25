package widget

import (
	"math"
	"strings"
	"unicode/utf8"

	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Editable text display window", func() {
	ginkgo.DescribeTable("keeps the append-only end within 256 display bytes", func(leading string) {
		tail := strings.Repeat("a", 255) + "z"
		window := makeInputWindow(leading+tail, preedit{}, false)
		Expect(window).To(Equal(inputWindow{text: tail, preeditStart: 256, caret: 256, selectionEnd: 256}))
	},
		ginkgo.Entry("256 ASCII bytes", ""),
		ginkgo.Entry("257 ASCII bytes", "x"),
	)

	ginkgo.DescribeTable("uses only whole bullets and never includes preedit in a password", func(count int) {
		state := NewTextState()
		secret := strings.Repeat("e\u0301", count)
		state.SetText(secret)
		edit := preedit{text: "secret composition", start: 5, length: 1}
		window := makeInputWindow(state.Text(), edit, true)
		Expect(window).To(Equal(inputWindow{text: strings.Repeat("•", 85), preeditStart: 255, caret: 255, selectionEnd: 255}))
		Expect(state.Text()).To(Equal(secret))
	},
		ginkgo.Entry("85 graphemes", 85),
		ginkgo.Entry("86 graphemes", 86),
	)

	ginkgo.It("trims the prefix without splitting a combining grapheme or a ZWJ emoji", func() {
		tail := strings.Repeat("x", 245) + "🧑‍💻"
		window := makeInputWindow("e\u0301"+tail, preedit{}, false)
		Expect(window.text).To(Equal(tail))
		Expect(makeInputWindow("x"+"🧑‍💻"+strings.Repeat("y", 250), preedit{}, false).text).To(Equal(strings.Repeat("y", 250)))
	})

	ginkgo.It("keeps joined committed and composing characters together and underlines the whole cluster", func() {
		state := NewTextState()
		committed := strings.Repeat("c", 255) + "e"
		state.SetText(committed)
		edit := preedit{text: "\u0301🚀", start: 0, length: 1}
		window := makeInputWindow(state.Text(), edit, false)
		Expect(window).To(Equal(inputWindow{
			text: strings.Repeat("c", 253) + "e\u0301", preeditStart: 253, caret: 253, selectionEnd: 256,
		}))
		Expect(state.Text()).To(Equal(committed))
		Expect(edit).To(Equal(preedit{text: "\u0301🚀", start: 0, length: 1}))

		window = makeInputWindow("a🧑‍", preedit{text: "💻z", start: 0, length: 1}, false)
		Expect(window).To(Equal(inputWindow{text: "a🧑‍💻z", preeditStart: 1, caret: 1, selectionEnd: 12}))
	})

	ginkgo.It("keeps a middle preedit cursor visible and clips a long selection at the window edge", func() {
		edit := preedit{text: strings.Repeat("b", 300) + "🧑‍💻" + strings.Repeat("t", 300), start: 300, length: math.MaxInt32}
		window := makeInputWindow(strings.Repeat("c", 300), edit, false)
		Expect(window).To(Equal(inputWindow{text: strings.Repeat("b", 245) + "🧑‍💻", preeditStart: 0, caret: 245, selectionEnd: 256}))
	})

	ginkgo.DescribeTable("projects character offsets onto display byte offsets", func(start, length int32, caret, end int) {
		window := makeInputWindow("a", preedit{text: "日e\u0301!", start: start, length: length}, false)
		Expect(window).To(Equal(inputWindow{text: "a日e\u0301!", preeditStart: 1, caret: caret, selectionEnd: end}))
	},
		ginkgo.Entry("known cursor with unknown length", int32(1), int32(-1), 4, 4),
		ginkgo.Entry("collapsed caret within a cluster", int32(2), int32(0), 4, 4),
		ginkgo.Entry("selection starting within a cluster", int32(2), int32(1), 4, 7),
		ginkgo.Entry("selection ending within a cluster", int32(1), int32(1), 4, 7),
		ginkgo.Entry("unknown start", int32(-1), int32(2), 8, 8),
		ginkgo.Entry("stale start and length", int32(math.MaxInt32), int32(math.MaxInt32), 8, 8),
	)

	ginkgo.It("substitutes one visible character for a grapheme that cannot fit", func() {
		fits := "é" + strings.Repeat("\u0301", 127)
		Expect(makeInputWindow(fits, preedit{}, false).text).To(Equal(fits))

		oversize := "e" + strings.Repeat("\u0301", 128)
		Expect(makeInputWindow(oversize, preedit{}, false)).To(Equal(inputWindow{text: "�", preeditStart: 3, caret: 3, selectionEnd: 3}))
		Expect(makeInputWindow(oversize, preedit{}, true)).To(Equal(inputWindow{text: "•", preeditStart: 3, caret: 3, selectionEnd: 3}))
		Expect(makeInputWindow("ae", preedit{text: oversize[1:] + "z", start: 1, length: 2}, false)).To(Equal(inputWindow{
			text: "a�z", preeditStart: 1, caret: 1, selectionEnd: 4,
		}))
	})

	ginkgo.It("displays invalid bytes and controls safely without changing the source", func() {
		committed := "a\x00\r\n\x7f\xc3"
		edit := preedit{text: "\xa9\u2028\u202e!", start: 1, length: 2}
		window := makeInputWindow(committed, edit, false)
		Expect(utf8.ValidString(window.text)).To(BeTrue())
		Expect(window).To(Equal(inputWindow{text: "a�������!", preeditStart: 13, caret: 16, selectionEnd: 22}))
		Expect(makeInputWindow("", preedit{text: "\xff"}, false).text).To(Equal("�"))
		Expect(makeInputWindow(committed, edit, true).text).To(Equal(strings.Repeat("•", 5)))
		Expect(makeInputWindow("", preedit{}, false)).To(Equal(inputWindow{}))
	})
})
