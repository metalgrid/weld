package css

import (
	"errors"
	"strings"
	"testing"

	"github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Compiled selectors", func() {
	ginkgo.DescribeTable("match only the requested target and host properties",
		func(raw string, subject Subject, match bool) {
			compiled := mustCompileSelector(raw)
			Expect(compiled.match(subject, nil)).To(Equal(match))
		},
		ginkgo.Entry("universal widget", "*", Subject{}, true),
		ginkgo.Entry("universal is not a part wildcard", "*", Subject{Part: "thumb"}, false),
		ginkgo.Entry("type", "button", Subject{Type: "button"}, true),
		ginkgo.Entry("type is case-sensitive", "button", Subject{Type: "Button"}, false),
		ginkgo.Entry("classes are case-sensitive", ".Button", Subject{Classes: []string{"button"}}, false),
		ginkgo.Entry("IDs are case-sensitive", "#Main", Subject{ID: "main"}, false),
		ginkgo.Entry("root", ":ROOT", Subject{Root: true}, true),
		ginkgo.Entry("non-root", ":root", Subject{}, false),
		ginkgo.Entry("root selector is not a part selector", ":root", Subject{Root: true, Part: "thumb"}, false),
		ginkgo.Entry("compound", "button#save.primary.dense:hover:focus",
			Subject{Type: "button", ID: "save", Classes: []string{"dense", "other", "primary"}, Hover: true, Focus: true}, true),
		ginkgo.Entry("missing class", "button.primary.dense", Subject{Type: "button", Classes: []string{"primary"}}, false),
		ginkgo.Entry("missing ID", "button#save.primary", Subject{Type: "button", Classes: []string{"primary"}}, false),
		ginkgo.Entry("hover", ":hover", Subject{Hover: true}, true),
		ginkgo.Entry("missing hover", ":hover", Subject{Focus: true}, false),
		ginkgo.Entry("focus", ":focus", Subject{Focus: true}, true),
		ginkgo.Entry("missing focus", ":focus", Subject{Active: true}, false),
		ginkgo.Entry("active", ":active", Subject{Active: true}, true),
		ginkgo.Entry("missing active", ":active", Subject{Hover: true}, false),
		ginkgo.Entry("disabled", ":disabled", Subject{Disabled: true}, true),
		ginkgo.Entry("missing disabled", ":disabled", Subject{Checked: true}, false),
		ginkgo.Entry("checked", ":checked", Subject{Checked: true}, true),
		ginkgo.Entry("missing checked", ":checked", Subject{Selected: true}, false),
		ginkgo.Entry("selected", ":selected", Subject{Selected: true}, true),
		ginkgo.Entry("missing selected", ":selected", Subject{Checked: true}, false),
		ginkgo.Entry("named part with host state", "switch#main.toggle:checked::PART( /* name */ thumb )",
			Subject{Type: "switch", ID: "main", Part: "thumb", Classes: []string{"toggle"}, Checked: true}, true),
		ginkgo.Entry("named part with wrong host type", "switch::part(thumb)", Subject{Type: "slider", Part: "thumb"}, false),
		ginkgo.Entry("named part with wrong host state", "switch:checked::part(thumb)", Subject{Type: "switch", Part: "thumb"}, false),
		ginkgo.Entry("named part does not match the host", "switch:checked::part(thumb)", Subject{Type: "switch", Checked: true}, false),
		ginkgo.Entry("wrong named part", "switch::part(thumb)", Subject{Type: "switch", Part: "track"}, false),
		ginkgo.Entry("part name is case-sensitive", "switch::part(thumb)", Subject{Type: "switch", Part: "Thumb"}, false),
		ginkgo.Entry("implicit universal host", "::part(thumb)", Subject{Type: "switch", Part: "thumb"}, true),
		ginkgo.Entry("explicit universal host", "*::part(thumb)", Subject{Type: "switch", Part: "thumb"}, true),
		ginkgo.Entry("host compound does not match a part", "switch.toggle:checked",
			Subject{Type: "switch", Classes: []string{"toggle"}, Checked: true, Part: "thumb"}, false),
		ginkgo.Entry("UTF-8 names", "按钮#保存.主要::part(指示)",
			Subject{Type: "按钮", ID: "保存", Classes: []string{"主要"}, Part: "指示"}, true),
		ginkgo.Entry("comments alone are not descendant combinators", "button/**/.primary:/**/hover",
			Subject{Type: "button", Classes: []string{"primary"}, Hover: true}, true),
		ginkgo.Entry("hyphenated identifier names", "my-widget#--main.-small::part(--fill)",
			Subject{Type: "my-widget", ID: "--main", Classes: []string{"-small"}, Part: "--fill"}, true),
	)

	ginkgo.DescribeTable("report the original byte span of unsupported syntax",
		func(raw, offending, message string) {
			// Use a nonzero offset and multibyte text ahead of this exact token view.
			const prefix = "/* 界 */ a {}\n"
			doc, err := Lex(prefix + raw)
			Expect(err).NotTo(HaveOccurred())
			start := 0
			for doc.Tokens[start].Span.Start < len(prefix) {
				start++
			}
			compiled, err := compileSelector(TokenRange{doc.Source, doc.Tokens[start:]})
			Expect(compiled).To(Equal(selector{}))
			diagnostic, ok := errors.AsType[*Diagnostic](err)
			Expect(ok).To(BeTrue(), "compile error: %v", err)
			offset := len(prefix) + strings.LastIndex(raw, offending)
			Expect(diagnostic.Span).To(Equal(Span{offset, offset + len(offending)}))
			Expect(diagnostic.Message).To(ContainSubstring(message))
		},
		ginkgo.Entry("child combinator", "a > b", ">", "combinator"),
		ginkgo.Entry("next sibling combinator", "a+b", "+", "combinator"),
		ginkgo.Entry("subsequent sibling combinator", "a ~ b", "~", "combinator"),
		ginkgo.Entry("column combinator", "a||b", "||", "combinator"),
		ginkgo.Entry("descendant combinator", "按钮/**/\t.label", "\t", "descendant"),
		ginkgo.Entry("invalid second type", "a/**/b", "b", "must come first"),
		ginkgo.Entry("invalid second universal", "a*", "*", "must come first"),
		ginkgo.Entry("multiple IDs", "a#first#second", "#second", "multiple ID"),
		ginkgo.Entry("numeric ID", "#42", "#42", "expected identifier"),
		ginkgo.Entry("ID missing its name", "a#", "#", "expected identifier"),
		ginkgo.Entry("class missing its name", "a.", "", "expected class name"),
		ginkgo.Entry("class separated from its name", ". label", " ", "expected class name"),
		ginkgo.Entry("pseudo-class missing its name", "a:", "", "expected pseudo-class name"),
		ginkgo.Entry("unknown pseudo-class", ":visited", "visited", "unsupported pseudo-class"),
		ginkgo.Entry("Unicode is not folded into keywords", ":checKed", "checKed", "unsupported pseudo-class"),
		ginkgo.Entry("functional pseudo-class", ":not(.x)", "not(", "functional pseudo-classes"),
		ginkgo.Entry("attribute selector", "a[x]", "[", "attribute selectors"),
		ginkgo.Entry("namespace", "ns|a", "|", "namespaces"),
		ginkgo.Entry("selector list", "a,b", ",", "one selector"),
		ginkgo.Entry("unrecognized pseudo-element", "a::before", "before", "other pseudo-elements"),
		ginkgo.Entry("part missing parentheses", "a::part", "part", "expected ::part(name)"),
		ginkgo.Entry("part with a single colon", "a:part(thumb)", "part(", "functional pseudo-classes"),
		ginkgo.Entry("part missing its name", "a::part()", ")", "expected one part name"),
		ginkgo.Entry("quoted part", `a::part("thumb")`, `"thumb"`, "expected one part name"),
		ginkgo.Entry("extra part argument", "a::part(thumb track)", "track", "expected ')'"),
		ginkgo.Entry("part list", "a::part(thumb,track)", ",", "expected ')'"),
		ginkgo.Entry("nested function in part", "a::part(thumb())", "thumb(", "expected one part name"),
		ginkgo.Entry("state after part", "a::part(thumb):hover", ":", "must be terminal"),
		ginkgo.Entry("class after part", "a::part(thumb).primary", ".", "must be terminal"),
		ginkgo.Entry("escaped type", `b\75 tton`, `b\75 tton`, "escapes"),
		ginkgo.Entry("escaped ID", `#s\61 ve`, `#s\61 ve`, "escapes"),
		ginkgo.Entry("escaped class", `.pr\69 mary`, `pr\69 mary`, "escapes"),
		ginkgo.Entry("escaped part", `a::part(th\75 mb)`, `th\75 mb`, "escapes"),
	)

	ginkgo.It("refuses a second part at its opening colon", func() {
		const raw = "a::part(thumb) ::part(track)"
		doc, err := Lex(raw)
		Expect(err).NotTo(HaveOccurred())
		compiled, err := compileSelector(TokenRange{doc.Source, doc.Tokens})
		Expect(compiled).To(Equal(selector{}))
		start := strings.LastIndex(raw, "::")
		Expect(err).To(MatchError(&Diagnostic{Span{start, start + 1}, "::part must be terminal"}))
	})

	ginkgo.It("refuses an empty selector instead of compiling it as universal", func() {
		compiled, err := compileSelector(TokenRange{})
		Expect(compiled).To(Equal(selector{}))
		Expect(err).To(MatchError(&Diagnostic{Span{}, "empty selector"}))
	})

	ginkgo.It("enforces the selector work limit at the first excess token", func() {
		raw := strings.Repeat(".x", maxSelectorTokens/2)
		Expect(mustCompileSelector(raw).specificity.classes).To(Equal(maxSelectorTokens / 2))
		doc, err := Lex(raw + ".y")
		Expect(err).NotTo(HaveOccurred())
		compiled, err := compileSelector(TokenRange{doc.Source, doc.Tokens})
		Expect(compiled).To(Equal(selector{}))
		Expect(err).To(MatchError(&Diagnostic{Span{len(raw), len(raw) + 1}, "selector token limit exceeded"}))
	})

	ginkgo.It("compares lexicographic specificity without carrying between tiers", func() {
		Expect(mustCompileSelector("button#save.primary.dense:hover:focus::part(label)").specificity).To(Equal(specificity{1, 4, 2}))
		Expect(mustCompileSelector(":root").specificity).To(Equal(specificity{0, 1, 0}))
		Expect(mustCompileSelector("*").specificity).To(Equal(specificity{}))
		Expect(mustCompileSelector("*::part(label)").specificity).To(Equal(specificity{0, 0, 1}))

		for _, pair := range [][2]string{
			{"#id", "button" + strings.Repeat(".class", 20) + "::part(label)"},
			{".class", "button::part(label)"},
			{"button::part(label)", "button"},
			{"button", "*"},
		} {
			high, low := mustCompileSelector(pair[0]).specificity, mustCompileSelector(pair[1]).specificity
			Expect(high.compare(low)).To(Equal(1))
			Expect(low.compare(high)).To(Equal(-1))
		}
		Expect(mustCompileSelector("button:hover").specificity.compare(mustCompileSelector("switch.primary").specificity)).To(BeZero())
		Expect(mustCompileSelector(".x.x:hover:hover").specificity).To(Equal(specificity{0, 4, 0}))
	})

	ginkgo.It("matches rendered subjects without allocations", func() {
		compiled := mustCompileSelector("switch#main.toggle.dense:checked:hover::part(thumb)")
		subject := Subject{Type: "switch", ID: "main", Part: "thumb", Classes: []string{"dense", "other", "toggle"}, Checked: true, Hover: true}
		Expect(testing.AllocsPerRun(100, func() {
			if !compiled.match(subject, nil) {
				panic("part did not match")
			}
		})).To(BeZero())
	})
})

func mustCompileSelector(raw string) selector {
	sheet, err := Parse("test.css", "/* theme */ "+raw+" {}")
	Expect(err).NotTo(HaveOccurred())
	compiled, err := compileSelector(sheet.Rule(0).Selector(0))
	Expect(err).NotTo(HaveOccurred())
	return compiled
}

func FuzzCompileSelector(f *testing.F) {
	for _, seed := range []string{"*", "按钮#保存.主要", "a:hover::part(name)", "a::part( )", "a > b", "a, b", strings.Repeat(".x", maxSelectorTokens)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		sheet, err := Parse("fuzz.css", raw+" {}")
		if err != nil {
			return
		}
		for i := range sheet.RuleCount() {
			rule := sheet.Rule(i)
			for j := range rule.SelectorCount() {
				input := rule.Selector(j)
				compiled, err := compileSelector(input)
				if err == nil {
					if compiled.part != "" && compiled.match(Subject{}, nil) ||
						compiled.part == "" && compiled.match(Subject{Part: "thumb"}, nil) {
						t.Fatal("selector matched the wrong target kind")
					}
					continue
				}
				d, ok := errors.AsType[*Diagnostic](err)
				span := input.Span()
				if !ok || d.Span.Start < span.Start || d.Span.Start > d.Span.End || d.Span.End > span.End {
					t.Fatalf("selector %q at %v returned invalid diagnostic %v", input.Text(), span, err)
				}
			}
		}
	})
}

func BenchmarkSelectorMatch(b *testing.B) {
	sheet, err := Parse("bench.css", "switch#main.toggle.dense:checked:hover::part(thumb) {}")
	if err != nil {
		b.Fatal(err)
	}
	compiled, err := compileSelector(sheet.Rule(0).Selector(0))
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		classes []string
		match   bool
	}{
		{"hit", []string{"dense", "other", "toggle"}, true},
		{"miss", []string{"other", "toggle", "compact"}, false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			subject := Subject{Type: "switch", ID: "main", Part: "thumb", Classes: tc.classes, Checked: true, Hover: true}
			b.ReportAllocs()
			for b.Loop() {
				if compiled.match(subject, nil) != tc.match {
					b.Fatal("unexpected match result")
				}
			}
		})
	}
}
