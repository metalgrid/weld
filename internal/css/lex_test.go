package css_test

import (
	"errors"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/tdewolff/parse/v2"
	lexer "github.com/tdewolff/parse/v2/css"

	"github.com/metalgrid/weld/internal/css"
)

func TestCSS(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "CSS Lexer Suite")
}

var _ = Describe("Lex", func() {
	It("preserves every byte and classifies custom properties, parts, and nested functions", func() {
		type lexeme struct {
			kind css.Kind
			text string
		}
		source := "/* 文 */\r\n.按钮::part(拇指) { --色: var(--色, rgb(1,2,3)); text: \"字}\\\";�\" }"
		want := []lexeme{
			{css.Comment, "/* 文 */"}, {css.Whitespace, "\r\n"},
			{css.Other, "."}, {css.Ident, "按钮"}, {css.Colon, ":"}, {css.Colon, ":"},
			{css.Function, "part("}, {css.Ident, "拇指"}, {css.Close, ")"}, {css.Whitespace, " "},
			{css.Open, "{"}, {css.Whitespace, " "}, {css.CustomProperty, "--色"}, {css.Colon, ":"},
			{css.Whitespace, " "}, {css.Function, "var("}, {css.CustomProperty, "--色"}, {css.Comma, ","},
			{css.Whitespace, " "}, {css.Function, "rgb("}, {css.Number, "1"}, {css.Comma, ","},
			{css.Number, "2"}, {css.Comma, ","}, {css.Number, "3"}, {css.Close, ")"}, {css.Close, ")"},
			{css.Semicolon, ";"}, {css.Whitespace, " "}, {css.Ident, "text"}, {css.Colon, ":"},
			{css.Whitespace, " "}, {css.String, `"字}\";�"`}, {css.Whitespace, " "}, {css.Close, "}"},
		}
		doc, err := css.Lex(source)
		Expect(err).NotTo(HaveOccurred())
		Expect(doc.Source).To(Equal(source))
		Expect(doc.Tokens).To(HaveLen(len(want)))
		start := 0
		for i, token := range doc.Tokens {
			end := start + len(want[i].text)
			Expect(token.Kind).To(Equal(want[i].kind), "token %d", i)
			Expect(token.Span).To(Equal(css.Span{Start: start, End: end}), "token %d", i)
			Expect(doc.Source[start:end]).To(Equal(want[i].text))
			start = end
		}
		Expect(start).To(Equal(len(source)))
	})

	It("reproduces how the upstream lexer splits a hex escape terminated by CRLF", func() {
		stringLexer := lexer.NewLexer(parse.NewInputString("\"\\41\r\nB\""))
		kind, raw := stringLexer.Next()
		Expect(kind).To(Equal(lexer.BadStringToken))
		Expect(string(raw)).To(Equal("\"\\41\r\n"))

		identLexer := lexer.NewLexer(parse.NewInputString("\\41\r\nB"))
		kind, raw = identLexer.Next()
		Expect(kind).To(Equal(lexer.IdentToken))
		Expect(string(raw)).To(Equal("\\41\r"))
		kind, raw = identLexer.Next()
		Expect(kind).To(Equal(lexer.WhitespaceToken))
		Expect(string(raw)).To(Equal("\n"))
		kind, raw = identLexer.Next()
		Expect(kind).To(Equal(lexer.IdentToken))
		Expect(string(raw)).To(Equal("B"))
	})

	DescribeTable("preserves source when CRLF does not terminate a hex escape",
		func(source string, tokens []css.Token) {
			doc, err := css.Lex(source)
			Expect(err).NotTo(HaveOccurred())
			Expect(doc).To(Equal(css.Document{Source: source, Tokens: tokens}))
		},
		Entry("hex-like text inside a comment", "/* \\41\r\nB */", []css.Token{
			{Kind: css.Comment, Span: css.Span{End: 12}},
		}),
		Entry("an escaped backslash before hex-like text", "\\\\41\r\nB", []css.Token{
			{Kind: css.Ident, Span: css.Span{End: 4}},
			{Kind: css.Whitespace, Span: css.Span{Start: 4, End: 6}},
			{Kind: css.Ident, Span: css.Span{Start: 6, End: 7}},
		}),
		Entry("seven hex digits before CRLF", "\\0000041\r\nB", []css.Token{
			{Kind: css.Ident, Span: css.Span{End: 8}},
			{Kind: css.Whitespace, Span: css.Span{Start: 8, End: 10}},
			{Kind: css.Ident, Span: css.Span{Start: 10, End: 11}},
		}),
		Entry("a hex escape terminated by LF alone", "\\41\nB", []css.Token{
			{Kind: css.Ident, Span: css.Span{End: 5}},
		}),
	)

	DescribeTable("accepts a complete string ending at EOF", func(source string) {
		doc, err := css.Lex(source)
		Expect(err).NotTo(HaveOccurred())
		Expect(doc.Tokens).To(Equal([]css.Token{{Kind: css.String, Span: css.Span{End: len(source)}}}))
	},
		Entry("an empty string", `""`),
		Entry("a single-quoted Unicode string", `'日本語'`),
		Entry("an escaped backslash before the close quote", `"path\\"`),
		Entry("a CRLF continuation", "\"first\\\r\nsecond\""),
	)

	DescribeTable("rejects malformed or unsupported lexical input atomically",
		func(source, message string, start, end int) {
			doc, err := css.Lex(source)
			Expect(doc).To(Equal(css.Document{}))
			Expect(err).To(MatchError(ContainSubstring(message)))
			diagnostic, ok := errors.AsType[*css.Diagnostic](err)
			Expect(ok).To(BeTrue())
			Expect(diagnostic.Span).To(Equal(css.Span{Start: start, End: end}))
		},
		Entry("unclosed string", `xx 'abc`, "unterminated string", 3, 7),
		Entry("lone quote", `"`, "unterminated string", 0, 1),
		Entry("escaped final quote", `"a\"`, "unterminated string", 0, 4),
		Entry("trailing backslash in a string", `"a\`, "unterminated string", 0, 3),
		Entry("raw newline", "é \"a\n\"", "unescaped newline", 3, 6),
		Entry("raw CRLF after an escaped backslash", "\"\\\\41\r\nB\"", "unescaped newline", 0, 6),
		Entry("CRLF terminating a hex escape in a string", "é \"\\41\r\nB\"", "CRLF after a hex escape", 4, 9),
		Entry("CRLF terminating a hex escape in an identifier", "é.\\41\r\nB", "CRLF after a hex escape", 3, 8),
		Entry("CRLF terminating a six-digit hex escape after an escaped backslash", "#\\\\\\000041\r\nB", "CRLF after a hex escape", 3, 12),
		Entry("CRLF terminating a hex escape in a dimension unit", "3\\41\r\nB", "CRLF after a hex escape", 1, 6),
		Entry("CRLF terminating a hex escape in a custom property name", "--\\41\r\nB", "CRLF after a hex escape", 2, 7),
		Entry("unterminated comment with overlapping opener and closer", `/*/`, "unterminated comment", 0, 3),
		Entry("unclosed rule", `a {`, "unexpected EOF; expected '}'", 3, 3),
		Entry("unclosed function", `var(--name`, "unexpected EOF; expected ')'", 10, 10),
		Entry("mismatched delimiters", `a{[)`, "unexpected closing delimiter", 3, 4),
		Entry("unmatched closer", `a]`, "unexpected closing delimiter", 1, 2),
		Entry("trailing escape outside a string", `x\`, "invalid escape", 1, 2),
		Entry("NUL in a string", "'a\x00'", "NUL byte", 2, 3),
		Entry("invalid UTF-8 after a multibyte character", "é\xff", "invalid UTF-8", 2, 3),
		Entry("at-rule", `@media {}`, "unsupported rule", 0, 6),
		Entry("HTML comment opener", `<!--`, "unsupported rule", 0, 4),
		Entry("URL asset syntax", `url("test.png")`, "URL tokens are not supported", 0, 15),
		Entry("bad URL", `url((bad))`, "malformed URL", 0, 9),
	)

	It("accepts the byte limit and rejects one byte more", func() {
		atLimit := strings.Repeat("é", css.MaxSourceBytes/2)
		doc, err := css.Lex(atLimit)
		Expect(err).NotTo(HaveOccurred())
		Expect(doc.Tokens).To(Equal([]css.Token{{Kind: css.Ident, Span: css.Span{End: css.MaxSourceBytes}}}))
		doc, err = css.Lex(atLimit + "x")
		Expect(doc).To(Equal(css.Document{}))
		Expect(err).To(MatchError(&css.Diagnostic{
			Span: css.Span{Start: css.MaxSourceBytes, End: css.MaxSourceBytes + 1}, Message: "source byte limit exceeded",
		}))
	})

	It("counts every nested delimiter and does not count delimiters inside strings or comments", func() {
		opens := "button { [" + strings.Repeat("f(", css.MaxNesting-2)
		closes := strings.Repeat(")", css.MaxNesting-2) + "] }"
		middle := `"(([[{{" /* (([[{{ */`
		_, err := css.Lex(opens + middle + closes)
		Expect(err).NotTo(HaveOccurred())
		doc, err := css.Lex(opens + "g(" + middle + ")" + closes)
		Expect(doc).To(Equal(css.Document{}))
		Expect(err).To(MatchError(&css.Diagnostic{
			Span: css.Span{Start: len(opens), End: len(opens) + 2}, Message: "nesting limit exceeded",
		}))
	})
})
