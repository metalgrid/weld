package css_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/metalgrid/weld/internal/css"
)

var _ = Describe("Parse", func() {
	It("preserves grouped selectors, repeated names and interior trivia in source order", func() {
		const source = "/* lead */\r\n.按钮::part(键, f(x;y:z)), /* gap */ [a=\"},;\"] {\n" +
			"  --色 /* name */ : var(--色, rgb(1,2,3)); text: /* start */ \"a};:\" /* mid */ f(a;b:c);\n" +
			"  text: red /* end */ } b { /* empty */ } /* tail */"
		sheet, err := css.Parse("theme.css", source)
		Expect(err).NotTo(HaveOccurred())
		Expect(sheet.Source()).To(Equal(source))
		Expect(sheet.Tokens().Text()).To(Equal(source))
		Expect(sheet.RuleCount()).To(Equal(2))
		first := sheet.Rule(0)
		Expect(source[first.Span().Start:first.Span().End]).To(HaveSuffix("/* end */ }"))
		Expect(first.SelectorCount()).To(Equal(2))
		Expect(first.Selector(0).Text()).To(Equal(".按钮::part(键, f(x;y:z))"))
		Expect(first.Selector(1).Text()).To(Equal(`[a="},;"]`))
		Expect(first.DeclarationCount()).To(Equal(3))
		variable := first.Declaration(0)
		Expect(variable.Name().Text()).To(Equal("--色"))
		Expect(variable.Name().Token(0).Kind).To(Equal(css.CustomProperty))
		Expect(variable.Value().Text()).To(Equal("var(--色, rgb(1,2,3))"))
		Expect(source[variable.Span().Start:variable.Span().End]).To(Equal("--色 /* name */ : var(--色, rgb(1,2,3))"))
		Expect(first.Declaration(1).Name().Text()).To(Equal("text"))
		Expect(first.Declaration(1).Value().Text()).To(Equal(`"a};:" /* mid */ f(a;b:c)`))
		Expect(first.Declaration(2).Name().Text()).To(Equal("text"))
		Expect(first.Declaration(2).Value().Text()).To(Equal("red"))
		Expect(sheet.Rule(1).Selector(0).Text()).To(Equal("b"))
		Expect(sheet.Rule(1).DeclarationCount()).To(BeZero())
		copyOfToken := variable.Name().Token(0)
		copyOfToken.Kind = css.Other
		Expect(variable.Name().Token(0).Kind).To(Equal(css.CustomProperty))
	})

	It("accepts a stylesheet containing only trivia", func() {
		sheet, err := css.Parse("theme.css", " /* empty */\r\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(sheet.RuleCount()).To(BeZero())
		Expect(sheet.Tokens().Len()).To(Equal(3))
	})

	DescribeTable("rejects malformed structure without a partial result",
		func(source, message string) {
			sheet, err := css.Parse("theme.css", "ok{} "+source)
			Expect(sheet).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("a leading empty selector", `, a {}`, "empty selector"),
		Entry("a trailing trivia-only selector", `a, /* none */ {}`, "empty selector"),
		Entry("a trivia-only middle selector", `a, /* none */ , b {}`, "empty selector"),
		Entry("a trivia-only entire group", `/* none */ {}`, "empty selector"),
		Entry("a rule without a block", `a`, "expected '{' after selector"),
		Entry("a top-level semicolon", `a;`, "expected '{' after selector"),
		Entry("a missing declaration name", `a { : 0 }`, "expected a declaration name"),
		Entry("a numeric declaration name", `a { 1: 0 }`, "expected a declaration name"),
		Entry("a split declaration name", `a { some name: 0 }`, "expected ':' after declaration name"),
		Entry("a missing colon", `a { color red }`, "expected ':' after declaration name"),
		Entry("a missing semicolon between declarations", `a { color: red width: 0 }`, "expected ';' between declarations"),
		Entry("an empty declaration", `a { color: red;; }`, "expected a declaration name"),
		Entry("a trivia-only value before a semicolon", `a { color: /* none */ ; }`, "empty declaration value"),
		Entry("a trivia-only final value", `a { color: /* none */ }`, "empty declaration value"),
		Entry("a nested rule", `a { b { color: red } }`, "nested rules"),
		Entry("a nested rule with a pseudo-class", `a { b:hover { color: red } }`, "nested blocks"),
		Entry("a brace block in a nested function", `a { color: fn({}) }`, "nested blocks"),
		Entry("a stray closing delimiter", `a {]}`, "unexpected closing delimiter"),
	)

	DescribeTable("reports original byte spans and one-based rune locations",
		func(source, offending string, line, column int, lexical bool) {
			sheet, err := css.Parse("theme.css", source)
			Expect(sheet).To(BeNil())
			d, ok := errors.AsType[*css.ParseDiagnostic](err)
			Expect(ok).To(BeTrue())
			Expect(d.Name).To(Equal("theme.css"))
			Expect(d.Line).To(Equal(line))
			Expect(d.Column).To(Equal(column))
			start := strings.LastIndex(source, offending)
			Expect(d.Span).To(Equal(css.Span{Start: start, End: start + len(offending)}))
			Expect(d.Error()).To(HavePrefix(fmt.Sprintf("theme.css:%d:%d: ", line, column)))
			_, hasCause := errors.AsType[*css.Diagnostic](err)
			Expect(hasCause).To(Equal(lexical))
		},
		Entry("for a parser error after Unicode and CRLF", "\r\n.按钮{色: }", "}", 2, 8, false),
		Entry("for lone CR and lone LF", "/* a */\r/* b */\n字{色: }", "}", 3, 6, false),
		Entry("for invalid UTF-8", "é\r\n字\xff", "\xff", 2, 2, true),
		Entry("for parser EOF", "é{}\r\n字", "", 2, 2, false),
		Entry("for lexer EOF", "é{}\r\n字{", "", 2, 3, true),
	)

	DescribeTable("accepts each structural limit and rejects one more",
		func(atLimit, overLimit, message string, overflow css.Span) {
			_, err := css.Parse("theme.css", atLimit)
			Expect(err).NotTo(HaveOccurred())
			sheet, err := css.Parse("theme.css", overLimit)
			Expect(sheet).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
			d, ok := errors.AsType[*css.ParseDiagnostic](err)
			Expect(ok).To(BeTrue())
			Expect(d.Span).To(Equal(overflow))
		},
		Entry("rules", strings.Repeat("a{}", 4096), strings.Repeat("a{}", 4097), "rule limit", css.Span{Start: 4096 * 3, End: 4096*3 + 1}),
		Entry("total declarations across rules", "a{"+strings.Repeat("x:0;", 16383)+"}b{x:0}",
			"a{"+strings.Repeat("x:0;", 16383)+"}b{x:0;y:0}", "declaration limit", css.Span{Start: 9 + 16383*4, End: 10 + 16383*4}),
		Entry("selectors per rule", strings.Repeat("a,", 63)+"a{}", strings.Repeat("a,", 64)+"a{}", "selector limit", css.Span{Start: 128, End: 129}),
		Entry("source bytes", "a{}"+strings.Repeat(" ", css.MaxSourceBytes-3), "a{}"+strings.Repeat(" ", css.MaxSourceBytes-4)+"é",
			"source byte limit", css.Span{Start: css.MaxSourceBytes, End: css.MaxSourceBytes + 1}),
		Entry("delimiter depth", "a{x:"+strings.Repeat("f(", 31)+"0"+strings.Repeat(")", 31)+"}",
			"a{x:"+strings.Repeat("f(", 32)+"0"+strings.Repeat(")", 32)+"}", "nesting limit", css.Span{Start: 66, End: 68}),
	)
})

func FuzzParse(f *testing.F) {
	for _, source := range []string{
		"", "/* only trivia */", "é\r\n字{色: }", "\r\n\xff", `a,/**/ b{ x: 1; x: f(a;b:c);--x: "};" }`,
		`a{ f: var(--x, rgb(1, 2, 3)) } b::part(foo){a: b}`, `a{: y}`, `a{b{c:d}}`, `a{ y: x !/**/important }`,
	} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		const name = "fuzz.css"
		sheet, err := css.Parse(name, source)
		if err != nil {
			d, ok := errors.AsType[*css.ParseDiagnostic](err)
			if sheet != nil || !ok || d.Name != name || d.Message == "" || d.Span.Start < 0 || d.Span.Start > d.Span.End || d.Span.End > len(source) {
				t.Fatalf("bad parse failure: sheet=%v err=%#v", sheet, err)
			}
			prefix := source[:d.Span.Start]
			// The byte limit can diagnose a rune whose first byte precedes the limit.
			if len(source) > css.MaxSourceBytes && !utf8.ValidString(prefix) {
				return
			}
			prefix = strings.ReplaceAll(strings.ReplaceAll(prefix, "\r\n", "\n"), "\r", "\n")
			line := strings.Count(prefix, "\n") + 1
			column := utf8.RuneCountInString(prefix[strings.LastIndexByte(prefix, '\n')+1:]) + 1
			if d.Line != line || d.Column != column || !strings.HasPrefix(err.Error(), fmt.Sprintf("%s:%d:%d: ", name, line, column)) {
				t.Fatalf("bad location at byte %d: %v; want %d:%d", d.Span.Start, err, line, column)
			}
			return
		}
		if sheet.Source() != source || sheet.RuleCount() > 4096 || len(source) > css.MaxSourceBytes {
			t.Fatal("parse modified source or exceeded a limit")
		}
		checkView := func(view css.TokenRange, after, before int) css.Span {
			t.Helper()
			span := view.Span()
			if view.Len() == 0 || span.Start < after || span.Start >= span.End || span.End > before || view.Text() != source[span.Start:span.End] {
				t.Fatalf("invalid view %+v after %d and before %d", span, after, before)
			}
			end := span.Start
			for i := range view.Len() {
				tok := view.Token(i)
				if tok.Span.Start != end || tok.Span.End <= end || tok.Span.End > span.End {
					t.Fatalf("invalid token span %+v in view %+v", tok.Span, span)
				}
				end = tok.Span.End
			}
			if end != span.End {
				t.Fatal("tokens do not cover the view")
			}
			return span
		}
		if len(source) != 0 && checkView(sheet.Tokens(), 0, len(source)) != (css.Span{End: len(source)}) {
			t.Fatal("full token view does not cover the source")
		}

		end, declarations := 0, 0
		for i := range sheet.RuleCount() {
			rule := sheet.Rule(i)
			span := rule.Span()
			if span.Start < end || span.Start >= span.End || span.End > len(source) || source[span.End-1] != '}' || rule.SelectorCount() < 1 || rule.SelectorCount() > 64 {
				t.Fatalf("invalid rule %+v after byte %d", span, end)
			}
			pos := span.Start
			for j := range rule.SelectorCount() {
				pos = checkView(rule.Selector(j), pos, span.End-1).End
			}
			for j := range rule.DeclarationCount() {
				decl := rule.Declaration(j)
				name := checkView(decl.Name(), pos, span.End-1)
				value := checkView(decl.Value(), name.End, span.End-1)
				if decl.Name().Len() != 1 || decl.Span() != (css.Span{Start: name.Start, End: value.End}) {
					t.Fatal("invalid declaration span")
				}
				pos = value.End
				declarations++
			}
			end = span.End
		}
		if declarations > 16384 {
			t.Fatal("parse exceeded the declaration limit")
		}
	})
}
