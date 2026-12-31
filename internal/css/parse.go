package css

import (
	"cmp"
	"errors"
	"fmt"
	"unicode/utf8"
)

const (
	MaxRules            = 4096
	MaxDeclarations     = 16384 // Across the entire stylesheet.
	MaxSelectorsPerRule = 64
)

// Stylesheet retains source, selector rules and keyframe definitions without exposing mutable storage.
type Stylesheet struct {
	input     TokenRange
	rules     []Rule
	keyframes []keyframeRule
}

func (s *Stylesheet) Source() string     { return s.input.source }
func (s *Stylesheet) Tokens() TokenRange { return s.input }
func (s *Stylesheet) RuleCount() int     { return len(s.rules) }
func (s *Stylesheet) Rule(i int) Rule    { return s.rules[i] }

// Rule contains a flat block and the ordered members of its selector group.
type Rule struct {
	span         Span
	selectors    []TokenRange
	declarations []Declaration
}

func (r Rule) Span() Span                    { return r.span }
func (r Rule) SelectorCount() int            { return len(r.selectors) }
func (r Rule) Selector(i int) TokenRange     { return r.selectors[i] }
func (r Rule) DeclarationCount() int         { return len(r.declarations) }
func (r Rule) Declaration(i int) Declaration { return r.declarations[i] }

// Declaration preserves a property name and value without interpreting either.
// Its span runs from the name through the value, excluding the semicolon.
type Declaration struct {
	name  TokenRange
	value TokenRange
}

func (d Declaration) Span() Span        { return Span{d.name.Span().Start, d.value.Span().End} }
func (d Declaration) Name() TokenRange  { return d.name }
func (d Declaration) Value() TokenRange { return d.value }

// TokenRange is a read-only view over contiguous original tokens. Selector,
// name, and value views omit edge trivia but preserve all interior trivia.
type TokenRange struct {
	source string
	tokens []Token
}

func (r TokenRange) Len() int          { return len(r.tokens) }
func (r TokenRange) Token(i int) Token { return r.tokens[i] }

// Span returns the original half-open byte range, or the zero span for an empty view.
func (r TokenRange) Span() Span {
	if len(r.tokens) == 0 {
		return Span{}
	}
	return Span{r.tokens[0].Span.Start, r.tokens[len(r.tokens)-1].Span.End}
}

func (r TokenRange) Text() string {
	span := r.Span()
	return r.source[span.Start:span.End]
}

// ParseDiagnostic reports the first error, with the original byte span and
// one-based line and rune column at the start of that span.
type ParseDiagnostic struct {
	Name    string
	Line    int
	Column  int
	Span    Span
	Message string
	cause   error
}

func (d *ParseDiagnostic) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", cmp.Or(d.Name, "<input>"), d.Line, d.Column, d.Message)
}

func (d *ParseDiagnostic) Unwrap() error { return d.cause }

// Parse reads selector rules and top-level keyframe definitions. It does not interpret
// selector semantics, property values, or variable references. Errors never
// return a partial stylesheet.
func Parse(name, source string) (*Stylesheet, error) {
	doc, err := Lex(source)
	p := parser{name: name, input: TokenRange{source, doc.Tokens}}
	if err != nil {
		lex, ok := errors.AsType[*Diagnostic](err)
		if !ok {
			return nil, fmt.Errorf("%s: %w", cmp.Or(name, "<input>"), err)
		}
		d := p.diagnostic(lex.Span, lex.Message)
		d.cause = err
		return nil, d
	}
	if err := p.rejectUnsupported(); err != nil {
		return nil, err
	}

	sheet := &Stylesheet{input: p.input}
	for p.skipTrivia(); p.pos < p.input.Len(); p.skipTrivia() {
		if err := p.countRule(); err != nil {
			return nil, err
		}
		if p.kind() == atKeyframes {
			rule, err := p.keyframeRule()
			if err != nil {
				return nil, err
			}
			sheet.keyframes = append(sheet.keyframes, rule)
			continue
		}
		rule, err := p.rule()
		if err != nil {
			return nil, err
		}
		sheet.rules = append(sheet.rules, rule)
	}
	return sheet, nil
}

type parser struct {
	name         string
	input        TokenRange
	pos          int
	rules        int
	declarations int
}

func (p *parser) countRule() error {
	if p.rules == MaxRules {
		return p.fail("rule limit exceeded")
	}
	p.rules++
	return nil
}

func (p *parser) rule() (Rule, error) {
	r := Rule{span: p.span()}
	for {
		p.skipTrivia()
		if len(r.selectors) == MaxSelectorsPerRule {
			return Rule{}, p.fail("selector limit exceeded")
		}
		selector, err := p.components(selectorComponents)
		if err != nil {
			return Rule{}, err
		}
		r.selectors = append(r.selectors, selector)
		comma := p.raw() == ","
		p.pos++
		if !comma {
			break
		}
	}

	declarations, end, err := p.declarationBlock()
	r.declarations, r.span.End = declarations, end
	return r, err
}

// declarationBlock reads an already open block through its closing brace.
func (p *parser) declarationBlock() ([]Declaration, int, error) {
	var declarations []Declaration
	for p.skipTrivia(); p.raw() != "}"; p.skipTrivia() {
		if p.declarations == MaxDeclarations {
			return nil, 0, p.fail("declaration limit exceeded")
		}
		d, err := p.declaration()
		if err != nil {
			return nil, 0, err
		}
		declarations = append(declarations, d)
		p.declarations++
		if p.raw() == ";" {
			p.pos++
		}
	}
	end := p.span().End
	p.pos++
	return declarations, end, nil
}

func (p *parser) declaration() (Declaration, error) {
	if p.raw() == "{" {
		return Declaration{}, p.fail("nested rules are not supported")
	}
	if p.kind() != Ident && p.kind() != CustomProperty {
		return Declaration{}, p.fail("expected a declaration name")
	}
	name := p.view(p.pos, p.pos+1)
	p.pos++
	p.skipTrivia()
	if p.raw() == "{" {
		return Declaration{}, p.fail("nested rules are not supported")
	}
	if p.kind() != Colon {
		return Declaration{}, p.fail("expected ':' after declaration name")
	}
	p.pos++
	p.skipTrivia()
	value, err := p.components(valueComponents)
	return Declaration{name: name, value: value}, err
}

type componentContext uint8

const (
	selectorComponents componentContext = iota
	valueComponents
)

// Lex has already checked delimiter pairing. Only depth-zero punctuation can
// end a range; quoted text is a single token and is never scanned for separators.
func (p *parser) components(context componentContext) (TokenRange, error) {
	start, end := p.pos, p.pos
	depth := 0
	for p.pos < p.input.Len() {
		kind := p.kind()
		raw := p.raw()
		if kind == atKeyframes {
			return TokenRange{}, p.fail("@keyframes is only supported at the top level")
		}
		if depth == 0 {
			if context == selectorComponents && (raw == "," || raw == "{") {
				if start == end {
					return TokenRange{}, p.fail("empty selector")
				}
				return p.view(start, end), nil
			}
			if context == valueComponents && (raw == ";" || raw == "}") {
				if start == end {
					return TokenRange{}, p.fail("empty declaration value")
				}
				return p.view(start, end), nil
			}
			if context == selectorComponents && kind == Semicolon {
				return TokenRange{}, p.fail("expected '{' after selector")
			}
			if context == valueComponents && kind == Colon {
				return TokenRange{}, p.fail("unexpected ':' in declaration value; expected ';' between declarations")
			}
		}
		if raw == "{" {
			return TokenRange{}, p.fail("nested blocks are not supported")
		}
		switch kind {
		case Function, Open:
			depth++
		case Close:
			depth--
		case Whitespace, Comment:
			p.pos++
			continue
		}
		p.pos++
		end = p.pos
	}
	return TokenRange{}, p.fail("expected '{' after selector")
}

func (p *parser) skipTrivia() {
	for p.kind() == Whitespace || p.kind() == Comment {
		p.pos++
	}
}

func (p *parser) kind() Kind {
	if p.pos < p.input.Len() {
		return p.input.Token(p.pos).Kind
	}
	return Other
}

func (p *parser) span() Span {
	if p.pos < p.input.Len() {
		return p.input.Token(p.pos).Span
	}
	end := len(p.input.source)
	return Span{end, end}
}

func (p *parser) raw() string {
	span := p.span()
	return p.input.source[span.Start:span.End]
}

func (p *parser) view(start, end int) TokenRange {
	return TokenRange{p.input.source, p.input.tokens[start:end]}
}

func (p *parser) fail(message string) error { return p.diagnostic(p.span(), message) }

func (p *parser) diagnostic(span Span, message string) *ParseDiagnostic {
	line, column := 1, 1
	for i := 0; i < span.Start; {
		r, size := utf8.DecodeRuneInString(p.input.source[i:])
		if i+size > span.Start {
			break // A lexer byte limit can fall inside a rune.
		}
		switch r {
		case '\r':
			line, column = line+1, 1
			if i+1 < len(p.input.source) && p.input.source[i+1] == '\n' {
				size++
			}
		case '\n':
			line, column = line+1, 1
		default:
			column++
		}
		i += size
	}
	return &ParseDiagnostic{Name: p.name, Line: line, Column: column, Span: span, Message: message}
}
