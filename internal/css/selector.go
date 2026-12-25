package css

import (
	"cmp"
	"slices"
	"strings"
)

// Subject describes a style target. When Part is nonempty, every other field
// describes the host, including its classes and interaction states.
// Type, ID, Classes and Part names are case-sensitive.
type Subject struct {
	Type, ID, Part string
	Classes        []string

	Root, Hover, Focus, Active, Disabled, Checked, Selected bool
}

type specificity struct {
	ids, classes, types int
}

// compare returns -1, 0, or 1 in cascade order. Counts never carry between tiers.
func (s specificity) compare(other specificity) int {
	return cmp.Or(cmp.Compare(s.ids, other.ids), cmp.Compare(s.classes, other.classes), cmp.Compare(s.types, other.types))
}

type selectorStates uint8

const (
	selectorRoot selectorStates = 1 << iota
	selectorHover
	selectorFocus
	selectorActive
	selectorDisabled
	selectorChecked
	selectorSelected
)

type selector struct {
	typ, id, part string
	classes       []string
	states        selectorStates
	specificity   specificity
}

// lookupID is only used for dynamic subjects; static subjects already have an ID.
func (s selector) match(subject Subject, lookupID func() string) bool {
	if s.part != subject.Part || s.typ != "" && s.typ != subject.Type {
		return false
	}
	if s.id != "" {
		id := subject.ID
		if lookupID != nil {
			id = lookupID()
		}
		if s.id != id {
			return false
		}
	}
	if s.states&selectorRoot != 0 && !subject.Root ||
		s.states&selectorHover != 0 && !subject.Hover ||
		s.states&selectorFocus != 0 && !subject.Focus ||
		s.states&selectorActive != 0 && !subject.Active ||
		s.states&selectorDisabled != 0 && !subject.Disabled ||
		s.states&selectorChecked != 0 && !subject.Checked ||
		s.states&selectorSelected != 0 && !subject.Selected {
		return false
	}
	for _, class := range s.classes {
		if !slices.Contains(subject.Classes, class) {
			return false
		}
	}
	return true
}

func (s *selector) setType(name string) {
	s.typ = name
	s.specificity.types++
}

func (s *selector) setID(name string) {
	s.id = name
	s.specificity.ids++
}

func (s *selector) addClass(name string) {
	s.classes = append(s.classes, name)
	s.specificity.classes++
}

func (s *selector) addState(name string) bool {
	switch name {
	case "root":
		s.states |= selectorRoot
	case "hover":
		s.states |= selectorHover
	case "focus":
		s.states |= selectorFocus
	case "active":
		s.states |= selectorActive
	case "disabled":
		s.states |= selectorDisabled
	case "checked":
		s.states |= selectorChecked
	case "selected":
		s.states |= selectorSelected
	default:
		return false
	}
	// Repeated pseudo-classes test the same flag but each counts toward specificity.
	s.specificity.classes++
	return true
}

// Bound the number of tests a stylesheet can ask match to perform for one
// selector. Counting all tokens also bounds work scanning selector trivia.
const maxSelectorTokens = 128

// compileSelector accepts one compound, optionally ending in ::part(name).
// A compound may contain at most one ID. A bare part uses an implicit
// universal host. Escaped identifiers and selectors involving other elements
// are outside the subset.
func compileSelector(input TokenRange) (selector, error) {
	if len(input.tokens) > maxSelectorTokens {
		return selector{}, &Diagnostic{input.tokens[maxSelectorTokens].Span, "selector token limit exceeded"}
	}
	c := selectorCompiler{input: input}
	c.skipTrivia(true)
	first := c.pos
	if first == len(input.tokens) {
		return selector{}, c.fail("empty selector")
	}

	var s selector
	var whitespace Span
	for c.pos < len(input.tokens) {
		kind, raw, span := c.current()
		switch raw {
		case ">", "+", "~", "||":
			return selector{}, c.fail("selector combinators are not supported")
		}
		if s.part != "" {
			return selector{}, c.fail("::part must be terminal")
		}
		if whitespace.End != 0 {
			return selector{}, &Diagnostic{whitespace, "descendant selector combinators are not supported"}
		}
		switch {
		case kind == Ident || kind == CustomProperty || raw == "*":
			if c.pos != first {
				return selector{}, c.fail("type or universal selector must come first")
			}
			if raw == "*" {
				c.pos++
				break
			}
			name, err := c.name("expected type name")
			if err != nil {
				return selector{}, err
			}
			s.setType(name)
		case kind == Hash:
			if s.id != "" {
				return selector{}, c.fail("multiple ID selectors are not supported")
			}
			id := raw[1:]
			if strings.Contains(id, `\`) {
				return selector{}, c.fail("escapes in selector names are not supported")
			}
			// A hash token may also contain a name that cannot start an identifier.
			if !selectorIDStart(id) {
				return selector{}, c.fail("expected identifier after '#'")
			}
			s.setID(id)
			c.pos++
		case raw == ".":
			c.pos++
			c.skipTrivia(false)
			name, err := c.name("expected class name after '.'")
			if err != nil {
				return selector{}, err
			}
			s.addClass(name)
		case kind == Colon:
			if err := c.pseudo(&s); err != nil {
				return selector{}, err
			}
		case raw == "#":
			return selector{}, c.fail("expected identifier after '#'")
		case raw == "[":
			return selector{}, c.fail("attribute selectors are not supported")
		case raw == "|":
			return selector{}, c.fail("selector namespaces are not supported")
		case kind == Comma:
			return selector{}, c.fail("expected one selector, not a selector list")
		default:
			return selector{}, &Diagnostic{span, "unsupported selector token"}
		}

		c.skipTrivia(false)
		kind, _, span = c.current()
		if kind == Whitespace {
			whitespace = span
			c.skipTrivia(true)
		}
	}
	return s, nil
}

type selectorCompiler struct {
	input TokenRange
	pos   int
}

func (c *selectorCompiler) pseudo(s *selector) error {
	c.pos++
	c.skipTrivia(false)
	kind, raw, _ := c.current()
	if kind == Colon {
		c.pos++
		c.skipTrivia(false)
		kind, raw, _ := c.current()
		if kind != Function || selectorKeyword(raw) != "part(" {
			return c.fail("expected ::part(name); other pseudo-elements are not supported")
		}
		c.pos++
		c.skipTrivia(true)
		name, err := c.name("expected one part name")
		if err != nil {
			return err
		}
		c.skipTrivia(true)
		kind, raw, _ = c.current()
		if kind != Close || raw != ")" {
			return c.fail("expected ')' after part name")
		}
		c.pos++
		s.part = name
		s.specificity.types++
		return nil
	}

	if kind == Function {
		return c.fail("functional pseudo-classes are not supported")
	}
	if kind != Ident {
		return c.fail("expected pseudo-class name after ':'")
	}
	if strings.Contains(raw, `\`) {
		return c.fail("escapes in selector names are not supported")
	}
	if !s.addState(selectorKeyword(raw)) {
		return c.fail("unsupported pseudo-class")
	}
	c.pos++
	return nil
}

func (c *selectorCompiler) name(message string) (string, error) {
	kind, raw, _ := c.current()
	if kind != Ident && kind != CustomProperty {
		return "", c.fail(message)
	}
	if strings.Contains(raw, `\`) {
		return "", c.fail("escapes in selector names are not supported")
	}
	c.pos++
	return raw, nil
}

func (c *selectorCompiler) skipTrivia(whitespace bool) {
	for c.pos < len(c.input.tokens) {
		kind := c.input.tokens[c.pos].Kind
		if kind != Comment && !(whitespace && kind == Whitespace) {
			break
		}
		c.pos++
	}
}

// current gives missing tokens a zero-width span at the end of the range.
func (c *selectorCompiler) current() (Kind, string, Span) {
	if c.pos == len(c.input.tokens) {
		end := c.input.Span().End
		return Other, "", Span{end, end}
	}
	token := c.input.tokens[c.pos]
	return token.Kind, c.input.source[token.Span.Start:token.Span.End], token.Span
}

func (c *selectorCompiler) fail(message string) *Diagnostic {
	_, _, span := c.current()
	return &Diagnostic{span, message}
}

func selectorIDStart(id string) bool {
	if rest, hyphen := strings.CutPrefix(id, "-"); hyphen {
		if strings.HasPrefix(rest, "-") {
			return true
		}
		id = rest
	}
	if id == "" {
		return false
	}
	b := id[0]
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}

func selectorKeyword(raw string) string {
	// CSS keywords fold ASCII only, unlike strings.ToLower on Unicode.
	for i := range len(raw) {
		if raw[i] >= 0x80 {
			return ""
		}
	}
	return strings.ToLower(raw)
}
