package presentation

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"

	"github.com/metalgrid/weld/internal/css"
)

// Mirror CSS's sparse registration budgets so caller data is bounded before
// copying it. CompileSparse still enforces its own limits when planning.
const (
	maxSparseParts      = 64
	maxSparseTotalParts = 32 << 10
	maxSparseNameBytes  = 4 << 20
)

type sparseCatalog struct {
	indices map[string]int
	hosts   []css.SparseHost
}

// NewSparseSubjectsWithValidator fixes the identities for sparse compilation.
// Each host must omit decorations and list every nonzero subset of its allowed
// state flags, in any order. Zero is implicit. Fixed parts count toward the
// name budget even if no selector targets them. Optional parts count only
// when a rule can match. Validator and publication guarantees are
// the same as for NewSubjectsWithValidator; use Frame.HostStates to enumerate
// the states that need validation for each key.
func NewSparseSubjectsWithValidator(specs []SubjectSpec, initial css.Theme, validate func(Frame) error) (*Bindings, error) {
	if initial != css.ThemeLight && initial != css.ThemeDark {
		return nil, fmt.Errorf("presentation: invalid theme %d", initial)
	}
	if len(specs) > css.MaxSparseHosts {
		return nil, fmt.Errorf("presentation: sparse host limit exceeded (%d)", css.MaxSparseHosts)
	}

	// Validate caller data before making the owned copy. The temporary maps
	// use the caller's key, type and ID strings, and are not retained.
	allowed := make([]State, len(specs))
	keys := make(map[string]struct{}, len(specs))
	var nameBytes, optionalBytes, totalParts int
	for i, spec := range specs {
		if spec.Key == "" {
			return nil, errors.New("presentation: empty key")
		}
		if len(spec.Key) > maxKeyBytes {
			return nil, fmt.Errorf("presentation: key size limit exceeded (%d bytes)", maxKeyBytes)
		}
		if _, ok := keys[spec.Key]; ok {
			return nil, fmt.Errorf("presentation: duplicate key %q", spec.Key)
		}
		keys[spec.Key] = struct{}{}
		if !spec.OmitDecorations {
			return nil, fmt.Errorf("presentation: sparse key %q requires OmitDecorations", spec.Key)
		}
		mask, err := spec.sparseStateMask()
		if err != nil {
			return nil, err
		}
		allowed[i] = mask
		partLimit := min(maxSparseParts, maxSparseTotalParts-totalParts)
		if len(spec.Parts) > partLimit || len(spec.OptionalParts) > partLimit-len(spec.Parts) {
			return nil, fmt.Errorf("presentation: sparse part count limit exceeded for key %q", spec.Key)
		}
		totalParts += len(spec.Parts) + len(spec.OptionalParts)
		if err := spec.checkNameSizes(); err != nil {
			return nil, err
		}
		nameBytes += len(spec.Type) + len(spec.ID)
		for _, class := range spec.Classes {
			if class == "" || strings.ContainsRune(class, 0) {
				return nil, fmt.Errorf("presentation: invalid class name for key %q", spec.Key)
			}
			nameBytes += len(class)
		}
		for j, part := range spec.Parts {
			if part == "" || strings.ContainsRune(part, 0) {
				return nil, fmt.Errorf("presentation: invalid part name for key %q", spec.Key)
			}
			if slices.Contains(partNames[:], part) || slices.Contains(spec.Parts[:j], part) {
				return nil, fmt.Errorf("presentation: duplicate or reserved part %q for key %q", part, spec.Key)
			}
			nameBytes += len(part)
		}
		for j, part := range spec.OptionalParts {
			if len(part) > maxSubjectNameBytes || len(part) > maxSparseNameBytes-optionalBytes {
				return nil, fmt.Errorf("presentation: sparse optional part name size limit exceeded for key %q", spec.Key)
			}
			if part == "" || strings.ContainsRune(part, 0) {
				return nil, fmt.Errorf("presentation: invalid part name for key %q", spec.Key)
			}
			if slices.Contains(partNames[:], part) || slices.Contains(spec.Parts, part) || slices.Contains(spec.OptionalParts[:j], part) {
				return nil, fmt.Errorf("presentation: duplicate or reserved part %q for key %q", part, spec.Key)
			}
			optionalBytes += len(part)
		}
		if nameBytes > maxSparseNameBytes {
			return nil, fmt.Errorf("presentation: sparse aggregate host name size limit exceeded (%d bytes)", maxSparseNameBytes)
		}
	}

	type identity struct{ typ, id, classes string }
	identities := make(map[identity]string, len(specs))
	for _, spec := range specs {
		// Match CSS registry identity: classes are an unordered set.
		var names [maxSubjectClasses]string
		classes := names[:len(spec.Classes)]
		copy(classes, spec.Classes)
		slices.Sort(classes)
		key := identity{spec.Type, spec.ID, strings.Join(slices.Compact(classes), "\x00")}
		if prev, ok := identities[key]; ok {
			return nil, fmt.Errorf("presentation: duplicate CSS identity for keys %q and %q", prev, spec.Key)
		}
		identities[key] = spec.Key
	}

	c := &sparseCatalog{indices: make(map[string]int, len(specs)), hosts: make([]css.SparseHost, len(specs))}
	for i, spec := range specs {
		c.indices[strings.Clone(spec.Key)] = i
		c.hosts[i] = css.SparseHost{
			Subject: css.Subject{Type: strings.Clone(spec.Type), ID: strings.Clone(spec.ID), Classes: cloneNames(spec.Classes)},
			Allowed: allowed[i].cssState(), Parts: cloneNames(spec.Parts), OptionalParts: cloneNames(spec.OptionalParts),
		}
	}
	return &Bindings{sparse: c, initial: initial, validate: validate}, nil
}

func cloneNames(names []string) []string {
	owned := slices.Clone(names)
	for i, name := range owned {
		owned[i] = strings.Clone(name)
	}
	return owned
}

func (s SubjectSpec) sparseStateMask() (State, error) {
	if len(s.States) > int(allStates) {
		return 0, fmt.Errorf("presentation: sparse state count limit exceeded for key %q", s.Key)
	}
	var mask State
	seen := uint64(1) // Zero is implicit.
	for _, state := range s.States {
		if state&^allStates != 0 {
			return 0, fmt.Errorf("presentation: invalid state %d for key %q", state, s.Key)
		}
		bit := uint64(1) << state
		if seen&bit != 0 {
			return 0, fmt.Errorf("presentation: duplicate state %d for key %q", state, s.Key)
		}
		seen |= bit
		mask |= state
	}
	if len(s.States)+1 != 1<<bits.OnesCount8(uint8(mask)) {
		return 0, fmt.Errorf("presentation: sparse key %q states must form the full power set of declared flags (zero implicit)", s.Key)
	}
	return mask, nil
}

func (s State) cssState() css.State {
	// Presentation places Checked before Disabled; CSS does the reverse.
	var mapped css.State
	for i, flag := range [...]css.State{css.StateHover, css.StateFocus, css.StateActive, css.StateChecked, css.StateDisabled, css.StateSelected} {
		if s&(1<<i) != 0 {
			mapped |= flag
		}
	}
	return mapped
}

func (c *sparseCatalog) prepare(base, light, dark []css.Source) (*palettes, error) {
	plan, err := css.CompileSparse(c.hosts, base, light, dark)
	if err == nil {
		return &palettes{sparse: c, plan: plan}, nil
	}
	if !errors.Is(err, css.ErrSparseLimit) {
		return nil, err
	}
	prepared, fallbackErr := c.prepareDense(base, light, dark)
	if fallbackErr != nil {
		return nil, errors.Join(err, fmt.Errorf("presentation: dense fallback: %w", fallbackErr))
	}
	return prepared, nil
}

func (c *sparseCatalog) prepareDense(base, light, dark []css.Source) (*palettes, error) {
	count := 1 // Root.
	hasOptional := false
	for _, host := range c.hosts {
		count += (1 + len(host.Parts)) * (1 << bits.OnesCount8(uint8(host.Allowed)))
		if count > css.MaxSubjects {
			return nil, subjectLimitError()
		}
		hasOptional = hasOptional || len(host.OptionalParts) != 0
	}

	var activeParts [][]string
	if hasOptional {
		var err error
		activeParts, err = css.DenseFallbackParts(c.hosts, base, light, dark)
		if err != nil {
			return nil, err
		}
		for i, parts := range activeParts {
			count += len(parts) * (1 << bits.OnesCount8(uint8(c.hosts[i].Allowed)))
			if count > css.MaxSubjects {
				return nil, subjectLimitError()
			}
		}
	}

	// Only expand a registry that fits, and never cache it on the sparse path.
	specs := make([]SubjectSpec, len(c.hosts))
	for key, i := range c.indices {
		host := c.hosts[i]
		var states []State
		for state := State(1); state <= allStates; state++ {
			if state.cssState()&^host.Allowed == 0 {
				states = append(states, state)
			}
		}
		parts := host.Parts
		if hasOptional && len(activeParts[i]) != 0 {
			parts = slices.Concat(parts, activeParts[i])
		}
		specs[i] = SubjectSpec{Key: key, Type: host.Subject.Type, ID: host.Subject.ID, Classes: host.Subject.Classes,
			States: states, Parts: parts, OmitDecorations: true}
	}
	registry, catalog, err := registerDense(specs, count)
	if err != nil {
		return nil, err
	}
	return prepareDense(registry, catalog, base, light, dark)
}
