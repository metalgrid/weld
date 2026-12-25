package css_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
)

func FuzzLex(f *testing.F) {
	for _, source := range []string{
		"", "/*/", `"text\"`, "\x00", "é\xff", `url((bad))`,
		`主::part(track) { --色: var(--color, rgb(1,2,3)); }`,
		`a{--a:var(--b,0);--b:var(--a,1)}`, // Cycles are lexical input, not evaluated here.
	} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		doc, err := css.Lex(source)
		if err != nil {
			if doc.Source != "" || doc.Tokens != nil {
				t.Fatal("lexing returned a partial document")
			}
			d, ok := errors.AsType[*css.Diagnostic](err)
			if !ok || d.Span.Start < 0 || d.Span.Start > d.Span.End || d.Span.End > len(source) {
				t.Fatalf("diagnostic outside input of %d bytes: %#v", len(source), err)
			}
			if len(source) > css.MaxSourceBytes && d.Span != (css.Span{Start: css.MaxSourceBytes, End: len(source)}) {
				t.Fatalf("byte limit was not checked first: %v", err)
			}
			return
		}
		if len(source) > css.MaxSourceBytes || !utf8.ValidString(source) || strings.ContainsRune(source, 0) || doc.Source != source {
			t.Fatal("lexing accepted invalid input or modified the source")
		}
		end := 0
		depth := 0
		for _, token := range doc.Tokens {
			span := token.Span
			if span.Start != end || span.End <= span.Start || span.End > len(source) {
				t.Fatalf("invalid span %+v after byte %d in %d bytes", span, end, len(source))
			}
			end = span.End
			switch token.Kind {
			case css.Function, css.Open:
				depth++
			case css.Close:
				depth--
			}
			if depth < 0 || depth > css.MaxNesting {
				t.Fatalf("depth %d outside limits", depth)
			}
		}
		if end != len(source) || depth != 0 {
			t.Fatalf("incomplete token stream: %d of %d bytes at depth %d", end, len(source), depth)
		}
	})
}

func FuzzLexByteLimit(f *testing.F) {
	// Use valid UTF-8 of a known byte length, then vary the boundary in bytes.
	prefix := strings.Repeat("é", (css.MaxSourceBytes-128)/2)
	for _, extra := range []uint8{127, 128, 129} {
		f.Add(extra)
	}
	f.Fuzz(func(t *testing.T, extra uint8) {
		source := prefix + strings.Repeat("a", int(extra))
		doc, err := css.Lex(source)
		if len(source) <= css.MaxSourceBytes {
			if err != nil || len(doc.Tokens) != 1 || doc.Tokens[0].Span != (css.Span{End: len(source)}) {
				t.Fatalf("failed to lex %d bytes: %v", len(source), err)
			}
			return
		}
		d, ok := errors.AsType[*css.Diagnostic](err)
		if !ok || d.Span != (css.Span{Start: css.MaxSourceBytes, End: len(source)}) || doc.Tokens != nil {
			t.Fatalf("accepted an oversized input of %d bytes or misreported overflow: %v", len(source), err)
		}
	})
}

func FuzzLexNestingLimit(f *testing.F) {
	f.Add(uint8(css.MaxNesting-1), "0123")
	f.Add(uint8(css.MaxNesting), "3210")
	f.Add(uint8(css.MaxNesting+1), "3201")
	f.Fuzz(func(t *testing.T, depth uint8, pattern string) {
		kinds := [...]struct{ open, close string }{
			{"(", ")"}, {"[", "]"}, {"{", "}"}, {"f(", ")"},
		}
		if pattern == "" {
			pattern = "f"
		}
		var source strings.Builder
		closers := make([]string, depth)
		overflow := css.Span{}
		for i := range int(depth) {
			pair := kinds[pattern[i%len(pattern)]%4]
			if i == css.MaxNesting {
				overflow = css.Span{Start: source.Len(), End: source.Len() + len(pair.open)}
			}
			source.WriteString(pair.open)
			closers[i] = pair.close
		}
		for _, closer := range slices.Backward(closers) {
			source.WriteString(closer)
		}
		doc, err := css.Lex(source.String())
		if int(depth) <= css.MaxNesting {
			if err != nil {
				t.Fatalf("rejected valid depth %d: %v", depth, err)
			}
			return
		}
		d, ok := errors.AsType[*css.Diagnostic](err)
		if !ok || d.Span != overflow || d.Message != "nesting limit exceeded" || doc.Tokens != nil {
			t.Fatalf("accepted depth %d or misreported overflow at %+v: %v", depth, overflow, err)
		}
	})
}
