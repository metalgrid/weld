package css

// RawSelector builds the shared selector representation from names scanned by
// the compatibility parser. It does not parse CSS text.
type RawSelector struct{ selector }

// SetType sets the optional type name before adding other tests.
func (s *RawSelector) SetType(name string) { s.setType(name) }

// SetID sets the ID, or returns false if one is already present.
func (s *RawSelector) SetID(name string) bool {
	if s.id != "" {
		return false
	}
	s.setID(name)
	return true
}

// AddClass adds a class test. Repeated classes each count toward specificity.
func (s *RawSelector) AddClass(name string) { s.addClass(name) }

// AddState adds a case-sensitive legacy pseudo-class, or returns false if it
// is not in the compatibility grammar.
func (s *RawSelector) AddState(name string) bool {
	switch name {
	case "hover", "focus", "active", "disabled":
		return s.addState(name)
	default:
		return false
	}
}

// RawRule pairs a selector list with raw declarations already collapsed within
// the rule. Values are not typed, defaulted, or interpreted here.
type RawRule struct {
	Selectors    []RawSelector
	Declarations map[string]string
}

// RawCascade matches raw rules against one subject at resolution time, without
// the registry and typed compilation used for file stylesheets.
type RawCascade []RawRule

// Apply applies stylesheet winners to a writable destination map. A non-nil
// lookupID is called only when a selector reaches an ID test.
func (c RawCascade) Apply(dst map[string]string, subject Subject, lookupID func() string) {
	ranks := make(declarationRanks[string])
	for _, rule := range c {
		var rank ruleRank
		for _, sel := range rule.Selectors {
			rank.consider(sel.selector, subject, lookupID)
		}
		if !rank.matched {
			continue
		}
		for name, value := range rule.Declarations {
			if ranks.accept(name, rank.specificity) {
				dst[name] = value
			}
		}
	}
}
