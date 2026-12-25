package css_test

import (
	"errors"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/metalgrid/weld/internal/css"
)

var _ = Describe("Unsupported stylesheet syntax", func() {
	DescribeTable("rejects unsupported constructs even within otherwise valid rules",
		func(source, message, offending string) {
			sheet, err := css.Parse("theme.css", source)
			Expect(sheet).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
			d, ok := errors.AsType[*css.ParseDiagnostic](err)
			Expect(ok).To(BeTrue())
			start := strings.Index(source, offending)
			Expect(d.Span).To(Equal(css.Span{Start: start, End: start + len(offending)}))
		},
		Entry("an at-rule", `a {} @media x {}`, "unsupported rule", "@media"),
		Entry("an escaped at-rule name", `@\69 mport "x";`, "unsupported rule", `@\69 mport`),
		Entry("an at sign separated from a name by comments", `@/**/media x {}`, "at-rules", "@"),
		Entry("an important declaration", `a { color: red!important; }`, "!important", "!important"),
		Entry("important split by whitespace and comments", "a { color: red! /* gap */\r\n ImPoRtAnT }", "!important", "! /* gap */\r\n ImPoRtAnT"),
		Entry("an escaped important keyword", `a { color: red!\69 mportant }`, "escapes in names", `\69 mportant`),
		Entry("important inside a nested value", `a { color: f(0 !/**/important) }`, "!important", "!/**/important"),
		Entry("a URL token", `a { image: url(test.png) }`, "URL tokens", "url(test.png)"),
		Entry("a mixed-case quoted URL token", `a { image: uRl("test.png") }`, "URL tokens", `uRl("test.png")`),
		Entry("a URL with a hex escape", `a { image: f(\75 rl("test.png")) }`, "escapes in names", `\75 rl(`),
		Entry("a URL with several hex escapes", `a { image: \000075\000072\00006c("test.png") }`, "escapes in names", `\000075\000072\00006c(`),
		Entry("a URL with a simple escape", `a { image: u\rl("test.png") }`, "URL", `u\rl("test.png")`),
		Entry("a URL separated from parentheses by comment trivia", `a { image: URL/**/ ("test.png") }`, "URL functions", `URL/**/ (`),
		Entry("an escaped declaration name", `a { c\6f lor: red }`, "escapes in names", `c\6f lor`),
		Entry("an escaped custom property name", `a { --\78: red }`, "escapes in names", `--\78`),
	)

	It("does not mistake quoted strings, comments, or unrelated names for unsupported syntax", func() {
		const source = `.important, .url { --name: url; x: "@media !important \75rl()"; y: curl(0) /* @import url() !important */ }`
		sheet, err := css.Parse("theme.css", source)
		Expect(err).NotTo(HaveOccurred())
		Expect(sheet.Rule(0).Declaration(0).Value().Text()).To(Equal("url"))
		Expect(sheet.Rule(0).Declaration(1).Value().Text()).To(Equal(`"@media !important \75rl()"`))
		Expect(sheet.Rule(0).Declaration(2).Value().Text()).To(Equal("curl(0)"))
	})
})
