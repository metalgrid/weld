package lineflow

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestLines(t *testing.T) { RegisterFailHandler(ginkgo.Fail); ginkgo.RunSpecs(t, "Line layout") }
func cells(s, _ string, _ float32) (ui.Size, error) {
	if len(s) > 256 || strings.ContainsAny(s, "\x00\r\n") || !utf8.ValidString(s) {
		return ui.Size{}, errors.New("invalid renderer run")
	}
	it := graphemes.FromString(s)
	var n float32
	for it.Next() {
		n++
	}
	return ui.Size{Width: n, Height: 10}, nil
}

func labels(lines []Line) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		for _, run := range line.Runs {
			out[i] += run.Text
		}
	}
	return out
}

var _ = ginkgo.Describe("Line flow", func() {
	ginkgo.DescribeTable("fits text before paint", func(s string, width float32, cap int, want []string) {
		lines, err := Layout(s, Options{Width: width, Size: 10, Wrap: true, MaxLines: cap}, cells)
		Expect(err).NotTo(HaveOccurred())
		Expect(labels(lines)).To(Equal(want))
	},
		ginkgo.Entry("explicit breaks", "\r\na\r\n\r\u0085\u2028\u2029", float32(20), 0, []string{"", "a", "", "", "", "", ""}),
		ginkgo.Entry("figure space", "x a\u2007b", float32(4), 0, []string{"x", "a\u2007b"}),
		ginkgo.Entry("overflowing space", "one two", float32(3), 0, []string{"one", "two"}),
		ginkgo.Entry("word boundary", "one two", float32(5), 0, []string{"one", "two"}),
		ginkgo.Entry("multi-codepoint graphemes", "é🇧🇬👩‍🚀", float32(1), 0, []string{"é", "🇧🇬", "👩‍🚀"}),
		ginkgo.Entry("oversized cluster", "a"+strings.Repeat("\u0301", 300)+"b", float32(2), 0, []string{"�b"}),
		ginkgo.Entry("line cap", "one two", float32(3), 1, []string{"on…"}),
		ginkgo.Entry("clipped cluster", "🇧🇬", float32(0.5), 0, []string{"🇧🇬"}),
		ginkgo.Entry("run seam", strings.Repeat("x", 255)+"🇧🇬👩‍🚀", float32(257), 0, []string{strings.Repeat("x", 255) + "🇧🇬👩‍🚀"}),
		ginkgo.Entry("word crosses run seam", strings.Repeat("x", 250)+" abcdefghijkl", float32(258), 0, []string{strings.Repeat("x", 250), "abcdefghijkl"}),
	)
	ginkgo.It("fits a longer prefix when contextual shaping reduces its width", func() {
		lines, err := Layout("abcd", Options{Width: 9, Size: 10, Wrap: true}, func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: []float32{0, 6, 12, 8, 16}[len(text)], Height: 10}, nil
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(labels(lines)).To(Equal([]string{"abc", "d"}))
	})
	ginkgo.It("refits a word when removing its following context makes it wider", func() {
		lines, err := Layout("ab cd", Options{Width: 9, Size: 10, Wrap: true}, func(text, _ string, _ float32) (ui.Size, error) {
			width := float32(len(text) * 4)
			switch text {
			case "ab cd":
				width = 16
			case "ab c":
				width = 8
			case "ab":
				width = 12
			}
			return ui.Size{Width: width, Height: 10}, nil
		})
		Expect(err).NotTo(HaveOccurred())
		for _, line := range lines {
			Expect(line.Width).To(BeNumerically("<=", 9))
		}
		Expect(strings.ReplaceAll(strings.Join(labels(lines), ""), " ", "")).To(Equal("abcd"))
	})
	ginkgo.It("does not measure the hidden document or insert a marker for clipping", func() {
		calls := 0
		lines, err := Layout(strings.Repeat("0123456789\n", 100000), Options{Width: 10, Size: 12, Wrap: true, Continue: func(line Line, more bool) bool { return calls < 3 }}, func(text, font string, size float32) (ui.Size, error) { calls++; return cells(text, font, size) })
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(3))
		Expect(labels(lines)).To(Equal([]string{"0123456789", "0123456789", "0123456789"}))
	})
})

func FuzzLayout(f *testing.F) {
	for _, s := range []string{"", "one two\n", "é 👩‍🚀🇧🇬", "ab\r\ncd", "x" + strings.Repeat("界", 512), "\x00x", "a " + strings.Repeat("\u0301", 400)} {
		f.Add(s, uint16(3), true)
	}
	f.Fuzz(func(t *testing.T, s string, width uint16, wrap bool) {
		if !utf8.ValidString(s) || len(s) > 4096 {
			return
		}
		lines, err := Layout(s, Options{Width: float32(width), Size: 12, Wrap: wrap, PreserveSpaces: true}, cells)
		if err != nil {
			t.Fatal(err)
		}
		boundaries := map[int]bool{0: true}
		iter := graphemes.FromString(s)
		for iter.Next() {
			boundaries[iter.End()] = true
		}
		prev := 0
		for _, line := range lines {
			if line.Start < prev || line.Start > len(s) || line.Start != prev && !hard(s[prev:line.Start]) {
				t.Fatal("skipped input")
			}
			prev = line.Start
			for _, r := range line.Runs {
				if r.Start != prev || r.End <= r.Start || !boundaries[r.End] {
					t.Fatalf("invalid run %+v", r)
				}
				prev = r.End
			}
			if prev != line.End {
				t.Fatal("invalid source range")
			}
		}
		if prev != len(s) {
			t.Fatal("lost input")
		}
	})
}
