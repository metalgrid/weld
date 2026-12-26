package editor_test

import (
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/editor"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestEditor(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Editor Suite")
}

var _ = Describe("Clipboard paste policy", func() {
	DescribeTable("keeps only the first line and ordinary text",
		func(input, expected string) {
			Expect(editor.PasteLine(input)).To(Equal(expected))
		},
		Entry("an empty payload", "", ""),
		Entry("ordinary spaces", "  first line  \nsecond", "  first line  "),
		Entry("a carriage return", "first\rsecond", "first"),
		Entry("a line feed", "first\nsecond", "first"),
		Entry("a next-line separator", "first\u0085second", "first"),
		Entry("a Unicode line separator", "first\u2028second", "first"),
		Entry("a Unicode paragraph separator", "first\u2029second", "first"),
		Entry("removes tabs and other C0 controls and DEL", "a\t\b\x1f\x7fb", "ab"),
		Entry("preserves non-ASCII text", "  変\u00a0text  \r\nignored", "  変\u00a0text  "),
	)

	It("rejects the entire payload when invalid UTF-8 or NUL appears after the first line", func() {
		Expect(editor.PasteLine("first\n\xff")).To(BeEmpty())
		Expect(editor.PasteLine("first\n\x00")).To(BeEmpty())
	})

	It("accepts a payload at the byte limit", func() {
		payload := strings.Repeat("a", editor.ClipboardLimit)
		Expect(editor.PasteLine(payload)).To(Equal(payload))
	})

	It("rejects an oversized payload even when its first line is short", func() {
		payload := "first\n" + strings.Repeat("a", editor.ClipboardLimit)
		Expect(editor.PasteLine(payload)).To(BeEmpty())
	})

	DescribeTable("accepts only nonempty copyable text",
		func(input string, expected bool) {
			Expect(editor.CanCopy(input)).To(Equal(expected))
		},
		Entry("an empty payload", "", false),
		Entry("ordinary text", "text", true),
		Entry("text containing a newline", "first\nsecond", true),
		Entry("text containing NUL", "a\x00b", false),
		Entry("invalid UTF-8", "a\xffb", false),
		Entry("a payload at the byte limit", strings.Repeat("a", editor.ClipboardLimit), true),
		Entry("a payload over the byte limit", strings.Repeat("a", editor.ClipboardLimit+1), false),
	)

	It("counts bytes rather than runes at the limit", func() {
		payload := strings.Repeat("あ", editor.ClipboardLimit/3)
		Expect(editor.CanCopy(payload)).To(BeTrue())
		Expect(editor.CanCopy(payload + "あ")).To(BeFalse())
	})
})
