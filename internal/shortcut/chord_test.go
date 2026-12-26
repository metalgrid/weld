package shortcut_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestShortcut(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Shortcut Suite")
}

var _ = Describe("Shortcut chords", func() {
	DescribeTable("canonicalizes and round-trips valid syntax", func(input, canonical string) {
		chord, err := shortcut.Parse(input)
		Expect(err).NotTo(HaveOccurred())
		Expect(chord.String()).To(Equal(canonical))
		Expect(shortcut.Parse(canonical)).To(Equal(chord))
	},
		Entry("names and modifiers without regard to case or order", "sUPeR+shIFT+cTrL+alt+arrowRIGHT", "Ctrl+Alt+Shift+Super+ArrowRight"),
		Entry("an unmodified named key", "eScApE", "Escape"),
		Entry("an ASCII letter", "ctrl+s", "Ctrl+S"),
		Entry("a digit", "super+0", "Super+0"),
		Entry("a letter with an accent", "alt+é", "Alt+É"),
		Entry("a letter outside the basic multilingual plane", "alt+𐐨", "Alt+𐐀"),
		Entry("final sigma", "shift+ς", "Shift+Σ"),
		Entry("iota without folding to a combining mark", "shift+ι", "Shift+Ι"),
		Entry("a caseless letter", "界", "界"),
		Entry("a tab chord before dispatcher policy", "shift+tab", "Shift+Tab"),
		Entry("a space chord before dispatcher policy", "space", "Space"),
	)

	It("accepts all supported navigation, editing, and function keys", func() {
		keys := []string{"Enter", "Escape", "Tab", "Space", "Backspace", "Delete", "Insert", "Home", "End",
			"PageUp", "PageDown", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"}
		for i := range 24 {
			keys = append(keys, "F"+strconv.Itoa(i+1))
		}
		for _, key := range keys {
			chord, err := shortcut.Parse("alt+" + strings.ToLower(key))
			Expect(err).NotTo(HaveOccurred(), key)
			Expect(chord.String()).To(Equal("Alt+" + key))
			Expect(shortcut.FromKey(ui.Key(key), shortcut.Alt)).To(Equal(chord))
		}
	})

	DescribeTable("rejects invalid syntax without returning a usable chord", func(input, reason string) {
		chord, err := shortcut.Parse(input)
		Expect(err).To(MatchError(ContainSubstring(reason)))
		Expect(chord).To(BeZero())
	},
		Entry("an empty chord", "", "empty token"),
		Entry("a leading separator", "+A", "empty token"),
		Entry("a trailing separator", "Ctrl+", "empty token"),
		Entry("a doubled separator", "Ctrl++A", "empty token"),
		Entry("whitespace around a token", "Ctrl + A", "whitespace"),
		Entry("Unicode whitespace", "Ctrl+\u00a0A", "whitespace"),
		Entry("a control character", "Ctrl+\x00", "control character"),
		Entry("invalid UTF-8", "Ctrl+\xff", "invalid UTF-8"),
		Entry("an oversized specification", strings.Repeat("A", 4096), "too long"),
		Entry("a duplicate modifier in a different case", "Ctrl+cTrL+A", "duplicate modifier"),
		Entry("only modifiers", "Ctrl+Alt", "missing base key"),
		Entry("multiple base keys", "Ctrl+A+B", "base key must be last"),
		Entry("a modifier after the base key", "A+Ctrl", "base key must be last"),
		Entry("an unrecognized modifier spelling", "Control+A", "unknown key or modifier"),
		Entry("an unrecognized base key", "Escpae", "unknown key or modifier"),
		Entry("a backend key name", "Return", "unknown key or modifier"),
		Entry("an out-of-range function key", "F25", "unknown key or modifier"),
		Entry("a zero-padded function key", "F01", "unknown key or modifier"),
		Entry("a punctuation key", "Ctrl+?", "unknown key or modifier"),
		Entry("a non-ASCII digit", "Alt+٣", "unknown key or modifier"),
		Entry("a decomposed grapheme", "Alt+e\u0301", "unknown key or modifier"),
		Entry("a combining mark that folds with a letter", "Alt+\u0345", "unknown key or modifier"),
		Entry("a Unicode lookalike in a named token", "ſhift+A", "unknown key or modifier"),
	)

	It("matches only the exact logical key and modifier mask", func() {
		chord, err := shortcut.Parse("ctrl+shift+s")
		Expect(err).NotTo(HaveOccurred())
		bindings := map[shortcut.Chord]string{chord: "save"}
		Expect(bindings[shortcut.FromKey("S", shortcut.Ctrl|shortcut.Shift)]).To(Equal("save"))
		Expect(bindings[shortcut.FromKey("s", shortcut.Ctrl|shortcut.Shift)]).To(Equal("save"))
		Expect(bindings[shortcut.FromKey("ſ", shortcut.Ctrl|shortcut.Shift)]).To(Equal("save"))
		Expect(bindings[shortcut.FromKey("S", shortcut.Ctrl)]).To(BeEmpty())
		Expect(bindings[shortcut.FromKey("S", shortcut.Ctrl|shortcut.Shift|shortcut.Alt)]).To(BeEmpty())
		Expect(bindings[shortcut.FromKey("T", shortcut.Ctrl|shortcut.Shift)]).To(BeEmpty())
	})

	It("does not conflate distinct Unicode letters that uppercase alike", func() {
		chord, err := shortcut.Parse("Ctrl+ı")
		Expect(err).NotTo(HaveOccurred())
		Expect(chord).To(Equal(shortcut.FromKey("ı", shortcut.Ctrl)))
		Expect(chord).NotTo(Equal(shortcut.FromKey("I", shortcut.Ctrl)))
	})

	It("refuses unsupported logical keys and modifier bits", func() {
		for _, key := range []ui.Key{"", "Return", "enter", "LeftTab", "Left Ctrl", "A+B", "\xff"} {
			Expect(shortcut.FromKey(key, shortcut.Ctrl)).To(BeZero(), string(key))
		}
		Expect(shortcut.FromKey("A", shortcut.Ctrl|1<<7)).To(BeZero())
		Expect((shortcut.Chord{}).String()).To(BeEmpty())
	})

	It("does not allocate when converting common key events for lookup", func() {
		chord, err := shortcut.Parse("Ctrl+S")
		Expect(err).NotTo(HaveOccurred())
		bindings := map[shortcut.Chord]bool{chord: true}
		var matched bool
		allocations := testing.AllocsPerRun(100, func() {
			matched = bindings[shortcut.FromKey("s", shortcut.Ctrl)] &&
				!bindings[shortcut.FromKey("ArrowUp", shortcut.Shift)]
		})
		Expect(matched).To(BeTrue())
		Expect(allocations).To(BeZero())
	})
})
