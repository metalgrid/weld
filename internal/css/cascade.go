package css

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	MaxSources  = 32
	MaxSubjects = 1024

	maxCascadeSourceBytes = 1 << 20
	maxSubjectClasses     = 64
	maxSubjectNameBytes   = 4096 // Total type, ID, part and class bytes per subject.
	maxCascadeWork        = 4 << 20
)

// Source is a named stylesheet. Name is used in diagnostics.
type Source struct{ Name, Text string }

func (s Source) diagnostic(span Span, message string) *ParseDiagnostic {
	p := parser{name: s.Name, input: TokenRange{source: s.Text}}
	return p.diagnostic(span, message)
}

func (s Source) locate(err error, original *Span) error {
	d, ok := errors.AsType[*Diagnostic](err)
	if !ok {
		return err
	}
	span := d.Span
	if original != nil {
		span = *original
	}
	located := s.diagnostic(span, d.Message)
	if original == nil {
		located.cause = err
	} else {
		// The synthetic byte offsets must not leak via Unwrap either.
		located.cause = &Diagnostic{span, d.Message}
	}
	return located
}

// Registry is an immutable list of the exact targets a stylesheet can style.
// A part uses its host's identity, classes and state as well as its own name.
type Registry struct {
	targets []registeredSubject
	order   []int            // Parents precede children; indices still refer to caller order.
	parts   map[string][]int // The empty name indexes hosts and the root.
}

type registeredSubject struct {
	Subject
	parent     int
	classBytes int
}

type subjectKey struct {
	typ, id, part, classes                                  string
	root, hover, focus, active, disabled, checked, selected bool
}

// NewRegistry assigns stable indices in subjects order. Include one root and
// one host for every distinct state in which a named part is registered. Class
// order and duplicates do not distinguish otherwise identical subjects.
func NewRegistry(subjects []Subject) (*Registry, error) {
	if len(subjects) > MaxSubjects {
		return nil, fmt.Errorf("css: registry subject limit exceeded (%d)", MaxSubjects)
	}
	r := &Registry{
		targets: make([]registeredSubject, len(subjects)), order: make([]int, 0, len(subjects)),
		parts: make(map[string][]int),
	}
	indices := make(map[subjectKey]int, len(subjects))
	keys := make([]subjectKey, len(subjects))
	root := -1
	for i, s := range subjects {
		if s.Root {
			if root != -1 || s.Part != "" || s.Hover || s.Focus || s.Active || s.Disabled || s.Checked || s.Selected {
				return nil, fmt.Errorf("css: subject %d: registry requires exactly one root without a part or interaction state", i)
			}
			root = i
		}
		if len(s.Classes) > maxSubjectClasses || max(len(s.Type), len(s.ID), len(s.Part)) > maxSubjectNameBytes {
			return nil, fmt.Errorf("css: subject %d: registry class or name size limit exceeded", i)
		}
		nameBytes := len(s.Type) + len(s.ID) + len(s.Part)
		for _, class := range s.Classes {
			if len(class) > maxSubjectNameBytes-nameBytes {
				return nil, fmt.Errorf("css: subject %d: registry name size limit exceeded", i)
			}
			if class == "" || strings.ContainsRune(class, 0) {
				return nil, fmt.Errorf("css: subject %d: invalid registry class name", i)
			}
			nameBytes += len(class)
		}
		if nameBytes > maxSubjectNameBytes {
			return nil, fmt.Errorf("css: subject %d: registry name size limit exceeded", i)
		}
		s.Classes = slices.Clone(s.Classes)
		slices.Sort(s.Classes)
		s.Classes = slices.Compact(s.Classes)
		key := subjectKey{s.Type, s.ID, s.Part, strings.Join(s.Classes, "\x00"),
			s.Root, s.Hover, s.Focus, s.Active, s.Disabled, s.Checked, s.Selected}
		if prev, found := indices[key]; found {
			return nil, fmt.Errorf("css: subject %d duplicates registry subject %d", i, prev)
		}
		indices[key], keys[i] = i, key
		r.targets[i] = registeredSubject{Subject: s, parent: -1, classBytes: len(key.classes)}
		r.parts[s.Part] = append(r.parts[s.Part], i)
	}
	if root == -1 {
		return nil, errors.New("css: registry requires a root subject")
	}
	r.order = append(r.order, root)
	for i, key := range keys {
		if i != root && key.part == "" {
			r.targets[i].parent = root
			r.order = append(r.order, i)
		}
	}
	for i, key := range keys {
		if key.part == "" {
			continue
		}
		key.part = ""
		host, ok := indices[key]
		if !ok {
			return nil, fmt.Errorf("css: subject %d: no registered host with identical identity, classes and state", i)
		}
		r.targets[i].parent = host
		r.order = append(r.order, i)
	}
	return r, nil
}

// Style holds only the cascaded typed longhand values. Missing slots are not
// defaulted. Its backing map is private and is never mutated after compilation.
type Style struct {
	values map[propertySlot]propertyValue
}

// Styles is the immutable result of a successful compilation, safe to share
// between readers. It does not retain the registry or stylesheet sources.
type Styles struct{ styles []Style }

// Len returns the number of registered subjects that were compiled.
func (s *Styles) Len() int { return len(s.styles) }

// Style returns the precompiled style at a registry index. An in-range style
// may have no declarations; false means the index is outside the registry.
func (s *Styles) Style(index int) (Style, bool) {
	if index < 0 || index >= len(s.styles) {
		return Style{}, false
	}
	return s.styles[index], true
}

// Compile cascades base sources followed by theme sources, in slice order.
// Specificity takes precedence over source order. Only custom properties
// inherit. A variable-dependent ordinary property is an error if its rule
// matches no registered subject, since there is no scope to validate its value.
// A failed compile returns no styles.
func Compile(registry *Registry, base, theme []Source) (*Styles, error) {
	return compile(registry, base, theme, nil)
}

// CompilePalettes prepares both variants before either can be published.
func CompilePalettes(registry *Registry, base, light, dark []Source) ([2]*Styles, error) {
	var palettes [2]*Styles
	shared := make(map[string]*keyframes)
	for theme, variant := range [...][]Source{light, dark} {
		styles, err := compile(registry, base, variant, shared)
		if err != nil {
			return [2]*Styles{}, fmt.Errorf("css: reload %s: %w", [...]string{"light", "dark"}[theme], err)
		}
		palettes[theme] = styles
	}
	return palettes, nil
}

func compile(registry *Registry, base, theme []Source, shared map[string]*keyframes) (*Styles, error) {
	if registry == nil || len(registry.order) == 0 {
		return nil, errors.New("css: compile requires a valid registry")
	}
	if len(base) > MaxSources || len(theme) > MaxSources-len(base) {
		return nil, fmt.Errorf("css: cascade source count limit exceeded (%d)", MaxSources)
	}
	c := cascadeCompiler{
		registry: registry, work: maxCascadeWork,
		rules: make([][]matchedRule, len(registry.targets)), ranks: make([]ruleRank, len(registry.targets)),
	}
	for _, sources := range [][]Source{base, theme} {
		for _, source := range sources {
			if err := c.addSource(source); err != nil {
				return nil, err
			}
		}
	}
	scopes := make([]variableScope, len(registry.targets))
	out := &Styles{styles: make([]Style, len(registry.targets))}
	for _, i := range registry.order {
		var scope variableScope
		parent := registry.targets[i].parent
		if parent >= 0 {
			scope = scopes[parent]
		}
		var err error
		scopes[i], err = c.resolveScope(c.rules[i], scope)
		if err != nil {
			return nil, err
		}
		if parent < 0 {
			if err := c.compileKeyframes(scopes[i], shared); err != nil {
				return nil, err
			}
		}
		out.styles[i], err = c.resolveStyle(c.rules[i], scopes[i])
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

type cascadeCompiler struct {
	registry      *Registry
	rules         [][]matchedRule
	ranks         []ruleRank // Scratch space indexed by target; only matched entries are touched.
	matched       []int
	sourceBytes   int
	work          int
	expansion     expansionBudget
	rawKeyframes  []sourcedKeyframes
	keyframes     map[string]*keyframes
	animationRefs []animationReference
}

type matchedRule struct {
	source       Source
	rank         specificity
	declarations []cascadeDeclaration
}

type cascadeDeclaration struct {
	name    string
	value   TokenRange
	custom  bool
	dynamic bool
	literal []assignment
}

type ruleRank struct {
	specificity
	matched bool
}

// consider uses only matching selectors to rank a rule's selector list.
func (r *ruleRank) consider(sel selector, subject Subject) bool {
	if !sel.match(subject) || r.matched && sel.specificity.compare(r.specificity) <= 0 {
		return false
	}
	*r = ruleRank{sel.specificity, true}
	return true
}

// wins reports whether a declaration visited in source order replaces the previous winner.
func (s specificity) wins(previous specificity, found bool) bool {
	return !found || s.compare(previous) >= 0
}

// declarationRanks tracks which declarations to keep as they arrive in source order.
type declarationRanks map[propertySlot]specificity

func (r declarationRanks) accept(key propertySlot, candidate specificity) bool {
	previous, found := r[key]
	if !candidate.wins(previous, found) {
		return false
	}
	r[key] = candidate
	return true
}

func (c *cascadeCompiler) charge(cost int, source Source, span Span) error {
	if cost > c.work {
		return source.diagnostic(span, "cascade work limit exceeded")
	}
	c.work -= cost
	return nil
}

func (c *cascadeCompiler) addSource(source Source) error {
	if limit := min(MaxSourceBytes, maxCascadeSourceBytes-c.sourceBytes); len(source.Text) > limit {
		message := "cascade aggregate source byte limit exceeded"
		if limit == MaxSourceBytes {
			message = "source byte limit exceeded"
		}
		return source.diagnostic(Span{limit, len(source.Text)}, message)
	}
	c.sourceBytes += len(source.Text)
	sheet, err := Parse(source.Name, source.Text)
	if err != nil {
		return err
	}
	for _, definition := range sheet.keyframes {
		c.rawKeyframes = append(c.rawKeyframes, sourcedKeyframes{source, definition})
	}
	for _, rule := range sheet.rules {
		if err := c.addRule(source, rule); err != nil {
			return err
		}
	}
	return nil
}

// validateReferences checks the original tokens without resolving names. Keep
// scanning inside each reference so even an unused fallback is syntax-checked.
func (c *cascadeCompiler) validateReferences(source Source, value TokenRange) (bool, error) {
	dynamic := false
	for i, token := range value.tokens {
		if token.Kind != Function || !strings.EqualFold(value.source[token.Span.Start:token.Span.End], "var(") {
			continue
		}
		ref, err := parseVariableReference(value, i)
		if err != nil {
			return false, source.locate(err, nil)
		}
		// The outer token walk is bounded by the source byte limit. Charge
		// every lookahead separately, since nested references revisit tokens.
		if err := c.charge(ref.span.End-ref.span.Start, source, ref.span); err != nil {
			return false, err
		}
		dynamic = true
	}
	return dynamic, nil
}

func (c *cascadeCompiler) addRule(source Source, rule Rule) error {
	c.matched = c.matched[:0]
	for _, tokens := range rule.selectors {
		sel, err := compileSelector(tokens)
		if err != nil {
			return source.locate(err, nil)
		}
		// Empty rules still validate their selector syntax, but need no matching.
		if len(rule.declarations) == 0 {
			continue
		}
		// Part names match exactly, so no other bucket can contain a match.
		for _, i := range c.registry.parts[sel.part] {
			target := c.registry.targets[i]
			// Charge the worst case for class searches and byte comparisons even
			// if a candidate actually short-circuits on a nonmatching field.
			cost := 1 + len(target.Type) + len(target.ID) + len(target.Part) +
				len(sel.classes)*(1+len(target.Classes)+target.classBytes)
			if err := c.charge(cost, source, tokens.Span()); err != nil {
				return err
			}
			first := !c.ranks[i].matched
			if c.ranks[i].consider(sel, target.Subject) && first {
				c.matched = append(c.matched, i)
			}
		}
	}
	if len(rule.declarations) == 0 {
		return nil
	}
	declarations := make([]cascadeDeclaration, 0, len(rule.declarations))
	// Charge the retained match and both declaration passes before queuing
	// the rule. A small stylesheet must not build an oversized match table
	// only to fail the budget check when resolution starts.
	matchWork := 16
	for _, declaration := range rule.declarations {
		name := declaration.Name().Text()
		matchWork += 2 + len(name)
		d := cascadeDeclaration{name: name, value: declaration.Value(), custom: declaration.Name().Token(0).Kind == CustomProperty}
		dynamic, err := c.validateReferences(source, d.value)
		if err != nil {
			return err
		}
		d.dynamic = dynamic
		if d.custom {
			if len(name) <= 2 {
				return source.diagnostic(declaration.Name().Span(), "expected a custom property name after '--'")
			}
		} else {
			if slot, _, _ := lookupProperty(name); slot == "" {
				return source.diagnostic(declaration.Name().Span(), fmt.Sprintf("unknown property %q", name))
			}
			if d.dynamic && len(c.matched) == 0 {
				return source.diagnostic(d.value.Span(), "variable-dependent property has no registered validation scope")
			}
			if !d.dynamic {
				d.literal, err = compileProperty(name, d.value)
				if err != nil {
					return source.locate(err, nil)
				}
				if d.literal[0].slot == animationSlot {
					c.animationRefs = append(c.animationRefs, animationReference{&d.literal[0], source, d.value.Span()})
				}
			}
		}
		declarations = append(declarations, d)
	}
	for _, i := range c.matched {
		if err := c.charge(matchWork, source, rule.Span()); err != nil {
			return err
		}
		c.rules[i] = append(c.rules[i], matchedRule{source, c.ranks[i].specificity, declarations})
		c.ranks[i] = ruleRank{}
	}
	return nil
}

type variableScope struct {
	values map[string]TokenRange
	weight int // Entries plus name bytes, for bounding inherited map copies.
}

type rankedVariable struct {
	declaration *cascadeDeclaration
	source      Source
	rank        specificity
}

func (c *cascadeCompiler) resolveScope(rules []matchedRule, parent variableScope) (variableScope, error) {
	var winners map[string]rankedVariable
	var candidates []rankedVariable
	for _, rule := range rules {
		for i := range rule.declarations {
			d := &rule.declarations[i]
			if !d.custom {
				continue
			}
			old, found := winners[d.name]
			if rule.rank.wins(old.rank, found) {
				if winners == nil {
					winners = make(map[string]rankedVariable)
				}
				winner := rankedVariable{d, rule.source, rule.rank}
				winners[d.name] = winner
				candidates = append(candidates, winner)
			}
		}
	}
	if len(winners) == 0 {
		return parent, nil
	}
	first := candidates[0]
	if err := c.charge(parent.weight, first.source, first.declaration.value.Span()); err != nil {
		return variableScope{}, err
	}
	scope := variableScope{maps.Clone(parent.values), parent.weight}
	if scope.values == nil {
		scope.values = make(map[string]TokenRange, len(winners))
	}
	for name, winner := range winners {
		if _, inherited := scope.values[name]; !inherited {
			scope.weight += 1 + len(name)
		}
		scope.values[name] = winner.declaration.value
	}

	// Resolve every local winner, including unused variables. Do not replace
	// the raw local bindings until all have resolved: depth and cycle checks
	// must not depend on which variable happens to be resolved first.
	var resolved []TokenRange
	for _, candidate := range candidates {
		d := candidate.declaration
		if winners[d.name].declaration != d {
			continue
		}
		value, err := expandVariables(d.value, scope.values, &c.expansion)
		if err != nil {
			return variableScope{}, candidate.source.locate(err, nil)
		}
		resolved = append(resolved, value)
	}
	i := 0
	for _, candidate := range candidates {
		d := candidate.declaration
		if winners[d.name].declaration == d {
			scope.values[d.name] = resolved[i]
			i++
		}
	}
	return scope, nil
}

func (c *cascadeCompiler) resolveStyle(rules []matchedRule, scope variableScope) (Style, error) {
	var style Style
	var ranks declarationRanks
	for _, rule := range rules {
		for _, d := range rule.declarations {
			if d.custom {
				continue
			}
			assignments := d.literal
			if d.dynamic {
				expanded, err := expandVariables(d.value, scope.values, &c.expansion)
				if err != nil {
					return Style{}, rule.source.locate(err, nil)
				}
				assignments, err = compileProperty(d.name, expanded)
				if err != nil {
					return Style{}, rule.source.locate(err, new(d.value.Span()))
				}
				if assignments[0].slot == animationSlot {
					if err := c.linkAnimation(&assignments[0], rule.source, d.value.Span()); err != nil {
						return Style{}, err
					}
				}
			}
			if style.values == nil {
				style.values = make(map[propertySlot]propertyValue)
				ranks = make(declarationRanks)
			}
			for _, a := range assignments {
				if ranks.accept(a.slot, rule.rank) {
					style.values[a.slot] = a.value
				}
			}
		}
	}
	return style, nil
}
