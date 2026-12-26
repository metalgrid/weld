package widget

import (
	"strings"

	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Selection display window", func() {
	ginkgo.It("keeps the active edge far from the tail and maps at most 257 visible edges", func() {
		committed := strings.Repeat("a", 300) + strings.Repeat("b", 500)
		window, edges := makeSelectionWindow(committed, 700, 300, false)
		Expect(window).To(Equal(inputWindow{
			text: strings.Repeat("a", 255) + "b", preeditStart: 256, caret: 255, selectionEnd: 256,
		}))
		Expect(edges).To(HaveLen(257))
		for i, edge := range edges {
			Expect(edge).To(Equal(inputBoundary{source: 45 + i, display: i}))
		}

		window, edges = makeSelectionWindow(committed, 0, 300, false)
		Expect(window.caret).To(Equal(255))
		Expect(window.selectionEnd).To(BeZero())
		Expect(edges[0]).To(Equal(inputBoundary{source: 45, display: 0}))
	})

	ginkgo.It("returns the single origin edge for empty text", func() {
		window, edges := makeSelectionWindow("", 0, 0, false)
		Expect(window).To(Equal(inputWindow{}))
		Expect(edges).To(Equal([]inputBoundary{{}}))
	})

	ginkgo.It("maps whole original graphemes through display substitutions and masking", func() {
		oversize := "e" + strings.Repeat("\u0301", 128)
		committed := "ae\u0301\xff\r\n" + oversize + "z"
		window, edges := makeSelectionWindow(committed, 4, 7+len(oversize), false)
		Expect(window).To(Equal(inputWindow{text: "ae\u0301���z", preeditStart: 14, caret: 13, selectionEnd: 4}))
		Expect(edges).To(Equal([]inputBoundary{{0, 0}, {1, 1}, {4, 4}, {5, 7}, {7, 10}, {264, 13}, {265, 14}}))

		window, edges = makeSelectionWindow(committed, 7+len(oversize), 4, true)
		Expect(window).To(Equal(inputWindow{text: "••••••", preeditStart: 18, caret: 6, selectionEnd: 15}))
		Expect(edges).To(Equal([]inputBoundary{{0, 0}, {1, 3}, {4, 6}, {5, 9}, {7, 12}, {264, 15}, {265, 18}}))
	})

	ginkgo.It("trims a masked window by bullet bytes without splitting source graphemes", func() {
		committed := strings.Repeat("e\u0301", 200)
		window, edges := makeSelectionWindow(committed, 0, 300, true)
		Expect(window).To(Equal(inputWindow{text: strings.Repeat("•", 85), preeditStart: 255, caret: 252}))
		Expect(edges).To(HaveLen(86))
		Expect(edges[0]).To(Equal(inputBoundary{source: 48, display: 0}))
		Expect(edges[85]).To(Equal(inputBoundary{source: 303, display: 255}))
	})
})

var _ = ginkgo.Describe("Composition replacement display window", func() {
	ginkgo.It("replaces a reversed range without including the suffix in the underline", func() {
		window, underlineEnd := makeCompositionWindow("a旧b!", 4, 1, preedit{text: "日e\u0301", start: 1, length: 1})
		Expect(window).To(Equal(inputWindow{text: "a日e\u0301b!", preeditStart: 1, caret: 4, selectionEnd: 7}))
		Expect(underlineEnd).To(Equal(7))
	})

	ginkgo.It("snaps both underline edges outward when one grapheme crosses both joins", func() {
		window, underlineEnd := makeCompositionWindow("a🧑‍X🔬z", 8, 9, preedit{text: "💻‍", start: 0, length: 1})
		Expect(window).To(Equal(inputWindow{text: "a🧑‍💻‍🔬z", preeditStart: 1, caret: 1, selectionEnd: 19}))
		Expect(underlineEnd).To(Equal(19))
	})

	ginkgo.It("keeps malformed bytes separate at both joins and places an unknown caret at preedit end", func() {
		window, underlineEnd := makeCompositionWindow("a\xc3X\xa9z", 2, 3, preedit{text: "\xa9\xc3", start: -1})
		Expect(window).To(Equal(inputWindow{text: "a����z", preeditStart: 4, caret: 10, selectionEnd: 10}))
		Expect(underlineEnd).To(Equal(10))
	})

	ginkgo.It("does not give an empty preedit an underline or repair malformed bytes across it", func() {
		window, underlineEnd := makeCompositionWindow("\xc3X\xa9", 1, 2, preedit{})
		Expect(window).To(Equal(inputWindow{text: "��", preeditStart: 3, caret: 3, selectionEnd: 3}))
		Expect(underlineEnd).To(Equal(3))
	})

	ginkgo.It("clips long prefix and suffix around a middle composition caret", func() {
		committed := strings.Repeat("a", 600) + "X" + strings.Repeat("b", 600)
		window, underlineEnd := makeCompositionWindow(committed, 600, 601, preedit{text: "日!", start: 0})
		Expect(window).To(Equal(inputWindow{text: strings.Repeat("a", 253) + "日", preeditStart: 253, caret: 253, selectionEnd: 253}))
		Expect(underlineEnd).To(Equal(256))
	})
})
