package css

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func variableTokens(t *testing.T, raw string) TokenRange {
	t.Helper()
	doc, err := Lex(raw)
	if err != nil {
		t.Fatal(err)
	}
	return TokenRange{doc.Source, doc.Tokens}
}

func requireVariableError(t *testing.T, result TokenRange, err error, message string) Span {
	t.Helper()
	d, ok := errors.AsType[*Diagnostic](err)
	if !ok || !strings.Contains(d.Message, message) {
		t.Fatalf("wanted a diagnostic containing %q, got %v", message, err)
	}
	if result.source != "" || result.tokens != nil {
		t.Fatal("failed expansion returned a partial value")
	}
	return d.Span
}

func TestExpandVariables(t *testing.T) {
	scope := map[string]TokenRange{
		"--n":   variableTokens(t, "12"),
		"--N":   variableTokens(t, "42"),
		"--ref": variableTokens(t, "var(--n)"),
		"--色":   variableTokens(t, "red"),
		"--nil": {},
	}
	for _, tc := range []struct{ input, want string }{
		{`var(--ref)px`, `12px`},
		{`f(VAR( /* name */ --n ), Var(--N), var(--色))`, `f(12, 42, red)`},
		{`var(--unknown,f(1, g(2, 3), [x,y]),"),(")`, `f(1, g(2, 3), [x,y]),"),("`},
		{`var(--unknown, var(--unknown,var(--n)))`, ` 12`},
		{`var(--n,var(bad)) var(--n,var(--missing))`, `12 12`},
		{`x var(--unknown,) y`, `x  y`},
		{`x var(--nil,fallback) y`, `x  y`},
	} {
		t.Run(tc.input, func(t *testing.T) {
			result, err := expandVariables(variableTokens(t, tc.input), scope, new(expansionBudget))
			if err != nil || result.Text() != tc.want {
				t.Fatalf("got %q, %v; want %q", result.Text(), err, tc.want)
			}
		})
	}
}

func TestExpandVariablesKeepsTokenBoundaries(t *testing.T) {
	input := variableTokens(t, `var(--n)px var(--word)(x)`)
	scope := map[string]TokenRange{"--n": variableTokens(t, `12`), "--word": variableTokens(t, `f`)}
	result, err := expandVariables(input, scope, new(expansionBudget))
	if err != nil {
		t.Fatal(err)
	}
	want := []Token{
		{Number, Span{0, 2}}, {Ident, Span{2, 4}}, {Whitespace, Span{4, 5}},
		{Ident, Span{5, 6}}, {Open, Span{6, 7}}, {Ident, Span{7, 8}}, {Close, Span{8, 9}},
	}
	if result.Text() != "12px f(x)" || !slices.Equal(result.tokens, want) {
		t.Fatalf("lost token boundaries: %q %+v", result.Text(), result.tokens)
	}
	if input.Token(0) != (Token{Function, Span{0, 4}}) || scope["--n"].Token(0) != want[0] {
		t.Fatal("expansion modified its inputs")
	}
}

func TestExpandVariablesLeavesNonReferencesInPlace(t *testing.T) {
	sheet, err := Parse("theme.css", `a { x: "var(--missing)" /* var(--missing) */ var (x) surround-var(x) }`)
	if err != nil {
		t.Fatal(err)
	}
	input := sheet.Rule(0).Declaration(0).Value()
	budget := new(expansionBudget)
	result, err := expandVariables(input, nil, budget)
	if err != nil || result.source != input.source || result.Len() != input.Len() || &result.tokens[0] != &input.tokens[0] {
		t.Fatalf("changed a value without references: %+v, %v", result, err)
	}
	if budget.bytes != 0 || budget.substitutions != 0 {
		t.Fatalf("charged expansions for plain tokens: %+v", budget)
	}
}

func TestExpandVariablesDiagnosesOriginalReferences(t *testing.T) {
	scope := map[string]TokenRange{
		"--a":      variableTokens(t, "nested(var(--b))"),
		"--b":      variableTokens(t, "var(--a,not-a-rescue)"),
		"--self":   variableTokens(t, "var(--self)"),
		"--broken": variableTokens(t, "var(--absent)"),
	}
	for _, tc := range []struct{ input, offending, message string }{
		{`before var(--none) after`, `var(--none)`, `undefined variable "--none"`},
		{`before var(--a) after`, `var(--a)`, `variable cycle`},
		{`before var(--self) after`, `var(--self)`, `variable cycle`},
		{`before var(--broken,rescue)`, `var(--broken,rescue)`, `undefined variable "--absent"`},
		{`before var(--none,f(var(--nope)))`, `var(--nope)`, `undefined variable "--nope"`},
		{`before var(foo)`, `var(foo)`, `malformed var()`},
		{`before var(--,fallback)`, `var(--,fallback)`, `malformed var()`},
		{`before var(--a --b)`, `var(--a --b)`, `malformed var()`},
		{`before var(f(--a, --b),green)`, `var(f(--a, --b),green)`, `malformed var()`},
		{`before var(--a f(x),green)`, `var(--a f(x),green)`, `malformed var()`},
		{`before var(,green)`, `var(,green)`, `malformed var()`},
		{`before var()`, `var()`, `malformed var()`},
	} {
		t.Run(tc.input, func(t *testing.T) {
			const prefix = "a { prop: "
			sheet, err := Parse("theme.css", prefix+tc.input+" }")
			if err != nil {
				t.Fatal(err)
			}
			result, err := expandVariables(sheet.Rule(0).Declaration(0).Value(), scope, new(expansionBudget))
			start := len(prefix) + strings.Index(tc.input, tc.offending)
			want := Span{start, start + len(tc.offending)}
			if span := requireVariableError(t, result, err, tc.message); span != want {
				t.Fatalf("diagnostic span %+v; want %+v", span, want)
			}
		})
	}

	t.Run("truncated token range", func(t *testing.T) {
		input := variableTokens(t, `before var(--a)`)
		input.tokens = input.tokens[:input.Len()-1]
		result, err := expandVariables(input, scope, new(expansionBudget))
		if span := requireVariableError(t, result, err, "unterminated var()"); span != (Span{7, 14}) {
			t.Fatalf("unexpected diagnostic span %+v", span)
		}
	})
}

func TestExpandVariablesDepthLimit(t *testing.T) {
	scope := make(map[string]TokenRange)
	for i := 1; i < maxVariableDepth; i++ {
		scope[fmt.Sprintf("--v%d", i)] = variableTokens(t, fmt.Sprintf("var(--v%d)", i+1))
	}
	input := variableTokens(t, "var(--v1)")
	last := fmt.Sprintf("--v%d", maxVariableDepth)
	scope[last] = variableTokens(t, "ok")
	result, err := expandVariables(input, scope, new(expansionBudget))
	if err != nil || result.Text() != "ok" {
		t.Fatalf("rejected the depth boundary: %q, %v", result.Text(), err)
	}
	scope[last] = variableTokens(t, "var(--missing,ok)")
	result, err = expandVariables(input, scope, new(expansionBudget))
	if span := requireVariableError(t, result, err, "depth limit"); span != input.Span() {
		t.Fatalf("depth error outside the original reference: %+v", span)
	}
}

func TestExpandVariablesSharedByteLimit(t *testing.T) {
	const chunkSize = maxExpandedBytes / 8
	chunk := strings.Repeat("é", chunkSize/2)
	scope := map[string]TokenRange{
		"--chunk": variableTokens(t, chunk),
		"--alias": variableTokens(t, "var(--chunk)"),
	}
	input := variableTokens(t, "var(--alias)")
	budget := new(expansionBudget)
	for i := range maxExpandedBytes / chunkSize {
		result, err := expandVariables(input, scope, budget)
		if err != nil || result.Text() != chunk || budget.bytes != (i+1)*chunkSize {
			t.Fatalf("chunk %d: emitted %d bytes, charged %d, error %v", i, len(result.Text()), budget.bytes, err)
		}
	}
	result, err := expandVariables(input, scope, budget)
	if span := requireVariableError(t, result, err, "byte limit"); span != input.Span() {
		t.Fatalf("byte error outside the original reference: %+v", span)
	}

	// The surviving literal is part of the output even though it was not substituted.
	input = variableTokens(t, strings.Repeat("var(--chunk)", maxExpandedBytes/chunkSize)+"!")
	result, err = expandVariables(input, scope, new(expansionBudget))
	if span := requireVariableError(t, result, err, "byte limit"); span != input.Token(input.Len()-1).Span {
		t.Fatalf("byte error did not locate the overflowing literal: %+v", span)
	}
}

func TestExpandVariablesSharedSubstitutionLimit(t *testing.T) {
	input := variableTokens(t, "var(--empty,)")
	budget := new(expansionBudget)
	for i := range maxVariableSubstitutions {
		result, err := expandVariables(input, nil, budget)
		if err != nil || result.Len() != 0 {
			t.Fatalf("substitution %d failed with %v", i+1, err)
		}
	}
	result, err := expandVariables(input, nil, budget)
	if span := requireVariableError(t, result, err, "substitution limit"); span != input.Span() {
		t.Fatalf("substitution error outside the original reference: %+v", span)
	}
}

func TestExpandVariablesBoundsRepeatedScansOfUnusedFallbacks(t *testing.T) {
	value := variableTokens(t, "var(--empty,"+strings.Repeat("x,", (MaxSourceBytes-16)/2)+")")
	scope := map[string]TokenRange{"--slow": value, "--empty": {}}
	const ref = "var(--slow)"
	input := variableTokens(t, strings.Repeat(ref, maxVariableScanBytes/len(value.Text())+1))
	budget := new(expansionBudget)
	result, err := expandVariables(input, scope, budget)
	span := requireVariableError(t, result, err, "scan limit")
	if span.Start <= 0 || span.End > len(input.Text()) || input.source[span.Start:span.End] != ref || budget.bytes != 0 {
		t.Fatalf("repeated scan failure was not tied to an original reference: %+v, budget %+v", span, budget)
	}
}

func FuzzExpandVariables(f *testing.F) {
	for _, seed := range [][3]string{
		{`var(--x)px`, `12`, `unused`},
		{`var(--x)`, `var(--y,f(2,3))`, `var(--x)`},
		{`"var(--x)" /* var(--y) */`, ``, ``},
		{`var(--z, var(--x,f([1, 2], ")")))`, `var(--z,red)`, `blue`},
		{`before var(--x f(1,2),green) after`, `red`, `blue`},
	} {
		f.Add(seed[0], seed[1], seed[2])
	}
	f.Fuzz(func(t *testing.T, value, x, y string) {
		var inputs [3]TokenRange
		for i, text := range [3]string{value, x, y} {
			doc, err := Lex(text)
			if err != nil {
				return
			}
			inputs[i] = TokenRange{doc.Source, doc.Tokens}
		}
		budget := new(expansionBudget)
		result, err := expandVariables(inputs[0], map[string]TokenRange{"--x": inputs[1], "--y": inputs[2]}, budget)
		if budget.bytes > maxExpandedBytes || budget.substitutions > maxVariableSubstitutions || budget.scannedBytes > maxVariableScanBytes {
			t.Fatalf("exceeded the expansion budget: %+v", budget)
		}
		if err != nil {
			span := requireVariableError(t, result, err, "")
			if span.Start < 0 || span.Start > span.End || span.End > len(value) {
				t.Fatalf("diagnostic outside original input: %v", err)
			}
			return
		}
		end, depth := result.Span().Start, 0
		for _, token := range result.tokens {
			span := token.Span
			if span.Start != end || span.End <= span.Start || span.End > len(result.source) {
				t.Fatalf("invalid token span %+v after %d in %d bytes", span, end, len(result.source))
			}
			end = span.End
			switch token.Kind {
			case Function, Open:
				depth++
			case Close:
				depth--
			}
			if depth < 0 {
				t.Fatal("unmatched closing token")
			}
		}
		if depth != 0 || end != result.Span().End || end-result.Span().Start > maxExpandedBytes {
			t.Fatalf("invalid result size or nesting: %d bytes, depth %d", len(result.Text()), depth)
		}
		if budget.substitutions != 0 && budget.bytes != len(result.Text()) {
			t.Fatalf("counted %d expanded bytes for %d output bytes", budget.bytes, len(result.Text()))
		}
	})
}
