package css

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

// MaxSparseHosts is the maximum number of host identities accepted by CompileSparse.
const MaxSparseHosts = 4096

const (
	maxSparseParts      = 64 // Per host.
	maxSparseTotalParts = 32 << 10
	maxSparseNameBytes  = 4 << 20  // Across host identities and charged parts.
	maxSparseSelectors  = 16 << 10 // Across base and both variants.
	maxSparseMatchWork  = 32 << 20
)

// ErrSparseLimit identifies planner-specific resource limits via errors.Is.
// It does not identify invalid input or limits shared with dense compilation.
var ErrSparseLimit = errors.New("css: sparse planner limit exceeded")

type sparseLimitError struct{ error }

func (e sparseLimitError) Is(target error) bool { return target == ErrSparseLimit }
func (e sparseLimitError) Unwrap() error        { return e.error }

// State is the exact set of active interaction flags for a sparse host or part.
type State uint8

const (
	StateHover      = State(selectorHover >> 1)
	StateFocus      = State(selectorFocus >> 1)
	StateActive     = State(selectorActive >> 1)
	StateDisabled   = State(selectorDisabled >> 1)
	StateChecked    = State(selectorChecked >> 1)
	StateSelected   = State(selectorSelected >> 1)
	allSparseStates = StateHover | StateFocus | StateActive | StateDisabled | StateChecked | StateSelected
)

func (s State) apply(subject Subject) Subject {
	subject.Hover = s&StateHover != 0
	subject.Focus = s&StateFocus != 0
	subject.Active = s&StateActive != 0
	subject.Disabled = s&StateDisabled != 0
	subject.Checked = s&StateChecked != 0
	subject.Selected = s&StateSelected != 0
	return subject
}

// SparseHost is a presentation host's identity and capabilities. Subject must
// not specify a part, root or interaction state. Every subset of Allowed is
// permitted, including zero. Parts lists the fixed part names. OptionalParts
// adds names that only consume the subject and aggregate name budgets when a
// nonempty rule can match the part in some allowed state. All part names must
// be distinct and nonempty. Host indices are positions in the input slice.
type SparseHost struct {
	Subject       Subject
	Allowed       State
	Parts         []string
	OptionalParts []string
}

// SparsePlan holds an immutable lookup and the two compiled palettes. Its
// representative indices are local to this plan: use the same plan for both
// lookup and style access, and resolve again after replacing the plan.
// Presentation defaults are not stored here and must be applied using the
// original host and exact state, not the representative.
type SparsePlan struct {
	hosts  []sparseBinding
	styles [2]*Styles
}

type sparseBinding struct {
	family  *sparseFamily
	parts   map[string]int // Legal parts; zero means no CSS target.
	allowed State
}

type sparseFamily struct {
	rows    [allSparseStates + 1]uint8 // Exact state to projected state row.
	stride  int
	indices []int // Host first, then targeted parts in each row.
}

// Lookup returns the registry index for a host (part == "") or its named part.
// A fixed part with no possible CSS match in either palette returns (-1, true):
// it has no CSS overrides, not an alias for the host. An untargeted optional
// part or an invalid host index, state or part returns (-1, false).
// The lookup does not allocate.
func (p *SparsePlan) Lookup(host int, state State, part string) (int, bool) {
	if host < 0 || host >= len(p.hosts) {
		return -1, false
	}
	binding := &p.hosts[host]
	if state&^binding.allowed != 0 {
		return -1, false
	}
	offset := 0
	if part != "" {
		if len(part) > maxSubjectNameBytes {
			return -1, false
		}
		var legal bool
		offset, legal = binding.parts[part]
		if offset == 0 {
			return -1, legal
		}
	}
	f := binding.family
	return f.indices[int(f.rows[state])*f.stride+offset], true
}

// Styles returns the compiled palette, or nil for an invalid theme. Index zero
// is always the stylesheet root; other indices come from Lookup.
func (p *SparsePlan) Styles(theme Theme) *Styles {
	if !theme.valid() {
		return nil
	}
	return p.styles[theme]
}

// CompileSparse plans against all three source lists, then compiles base plus
// each palette with the dense cascade. Both palettes must succeed. It validates
// even selectors and declarations that do not match any host. Do not modify the
// input slices during the call; the plan does not retain them.
//
// At most MaxSparseHosts are accepted. The projected family slots, including
// the root, must fit in MaxSubjects before coincident targets are deduplicated.
// Dense source and compile limits still apply to each palette.
//
// If errors.Is(err, ErrSparseLimit), a caller may retry using its existing
// full dense registry only if that registry fits the dense limits. The retry
// must use the same captured source bytes in the same order and complete full
// validation of both palettes before publishing. A sparse limit error can
// occur before validation finishes; it does not establish that the CSS is valid.
func CompileSparse(hosts []SparseHost, base, light, dark []Source) (*SparsePlan, error) {
	if len(hosts) > MaxSparseHosts {
		return nil, sparseLimitError{fmt.Errorf("css: sparse host limit exceeded (%d)", MaxSparseHosts)}
	}
	planner := sparsePlanner{remaining: maxSparseMatchWork, slots: 1}
	if err := visitThemeSelectors(base, light, dark, true, func(sel selector) error {
		planner.selectors = append(planner.selectors, sel)
		planner.selectorParts += int64(len(sel.part))
		planner.selectorClasses += int64(len(sel.classes))
		return nil
	}); err != nil {
		return nil, err
	}
	plan := &SparsePlan{hosts: make([]sparseBinding, len(hosts))}
	if err := planner.bind(plan, hosts); err != nil {
		return nil, err
	}
	registry, err := planner.registry()
	if err != nil {
		return nil, err
	}
	for theme, variant := range [2][]Source{light, dark} {
		styles, err := Compile(registry, base, variant)
		if err != nil {
			return nil, fmt.Errorf("css: reload %s: %w", [...]string{"light", "dark"}[theme], err)
		}
		plan.styles[theme] = styles
	}
	return plan, nil
}

type sparsePlanner struct {
	selectors       []selector
	selectorParts   int64
	selectorClasses int64
	remaining       int64
	names, parts    int
	capabilityBytes int
	optionalBytes   int
	slots           int
	families        []*sparseSeed
}

type sparseSeed struct {
	identity Subject
	mask     State
	parts    map[string]int
	family   *sparseFamily
}

// visitThemeSelectors walks compiled selectors with declarations. Empty rules
// still validate their selector syntax and count toward the sparse limit.
func visitThemeSelectors(base, light, dark []Source, sparseLimits bool, visit func(selector) error) error {
	// Apply the dense source count and text caps before parsing. These are
	// shared limits, so errors from those checks do not allow a dense retry.
	// Dense reload compiles base with light first. Use the source's role,
	// not its filename, to give diagnostics the same palette context.
	groups := [...]struct {
		sources []Source
		palette string
	}{{base, "light"}, {light, "light"}, {dark, "dark"}}
	baseBytes := 0
	for i, group := range groups {
		count, total := 0, 0
		if i != 0 {
			count, total = len(base), baseBytes
		}
		if len(group.sources) > MaxSources-count {
			return fmt.Errorf("css: reload %s: css: cascade source count limit exceeded (%d)", group.palette, MaxSources)
		}
		for _, source := range group.sources {
			if sparseLimits && len(source.Name) > maxSubjectNameBytes {
				return sparseLimitError{errors.New("css: sparse source name size limit exceeded")}
			}
			if limit := min(MaxSourceBytes, maxCascadeSourceBytes-total); len(source.Text) > limit {
				message := "cascade aggregate source byte limit exceeded"
				if limit == MaxSourceBytes {
					message = "source byte limit exceeded"
				}
				return fmt.Errorf("css: reload %s: %w", group.palette, source.diagnostic(Span{limit, len(source.Text)}, message))
			}
			total += len(source.Text)
		}
		if i == 0 {
			baseBytes = total
		}
	}
	count := 0
	for _, group := range groups {
		for _, source := range group.sources {
			sheet, err := Parse(source.Name, source.Text)
			if err != nil {
				return fmt.Errorf("css: reload %s: %w", group.palette, err)
			}
			for _, rule := range sheet.rules {
				count += len(rule.selectors)
				if sparseLimits && count > maxSparseSelectors {
					return sparseLimitError{source.diagnostic(rule.Span(), "sparse selector count limit exceeded")}
				}
				for _, tokens := range rule.selectors {
					sel, err := compileSelector(tokens)
					if err != nil {
						return fmt.Errorf("css: reload %s: %w", group.palette, source.locate(err, nil))
					}
					if len(rule.declarations) != 0 {
						if err := visit(sel); err != nil {
							return fmt.Errorf("css: reload %s: %w", group.palette, source.diagnostic(tokens.Span(), err.Error()))
						}
					}
				}
			}
		}
	}
	return nil
}

// DenseFallbackParts returns just the optional names that must be registered
// by a dense retry. First check that the fixed registry fits; after this call,
// check the expanded registry, then compile both palettes from the same bytes.
// This pass does not enforce the sparse selector count or publish styles.
func DenseFallbackParts(hosts []SparseHost, base, light, dark []Source) ([][]string, error) {
	if len(hosts) >= MaxSubjects {
		return nil, fmt.Errorf("css: dense fallback host limit exceeded (%d)", MaxSubjects-1)
	}
	p := sparsePlanner{remaining: maxSparseMatchWork}
	type candidate struct {
		index, identityBytes, classBytes int
		subject                          Subject
	}
	byPart := make(map[string][]candidate)
	for i, host := range hosts {
		_, classBytes, err := p.validate(host)
		if err != nil {
			return nil, fmt.Errorf("css: dense fallback host %d: %w", i, err)
		}
		subject := host.Allowed.apply(host.Subject)
		identityBytes := len(subject.Type) + len(subject.ID) + classBytes
		for _, part := range host.OptionalParts {
			subject.Part = part
			byPart[part] = append(byPart[part], candidate{i, identityBytes, classBytes, subject})
		}
	}
	out := make([][]string, len(hosts))
	err := visitThemeSelectors(base, light, dark, false, func(sel selector) error {
		candidates := byPart[sel.part]
		if len(candidates) == 0 {
			return nil
		}
		pending := candidates[:0]
		for _, target := range candidates {
			subject := target.subject
			// The bucket lookup already matched the name. Reuse the selector's
			// string so match does not compare the name bytes for each host.
			subject.Part = sel.part
			cost := 1 + len(subject.Type) + len(subject.ID) +
				len(sel.classes)*(1+len(subject.Classes)+target.classBytes)
			if int64(cost) > p.remaining {
				return errors.New("css: optional part matching work limit exceeded")
			}
			p.remaining -= int64(cost)
			if !sel.match(subject, nil) {
				pending = append(pending, target)
				continue
			}
			part := target.subject.Part
			if err := p.chargeOptionalPart(target.identityBytes, part); err != nil {
				return fmt.Errorf("host %d: %w", target.index, err)
			}
			out[target.index] = append(out[target.index], part)
		}
		// Once a part is active, later selectors cannot increase its cost.
		byPart[sel.part] = pending
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *sparsePlanner) bind(plan *SparsePlan, hosts []SparseHost) error {
	bySignature := make(map[string]*sparseSeed)
	// Use one bit per selector, not per rule: different branches of a list
	// can change the rule's specificity. Indices span base and both variants.
	membership := make([]byte, (len(p.selectors)+7)/8)
	for i, host := range hosts {
		legal, classBytes, err := p.validate(host)
		if err != nil {
			return fmt.Errorf("css: sparse host %d: %w", i, err)
		}
		identity := host.Subject
		// Charge the whole scan before running it: fixed visits, identity byte
		// comparisons, part hashes, class searches and signature hashing/copy.
		cost := int64(len(p.selectors))*int64(1+len(identity.Type)+len(identity.ID)) +
			p.selectorParts + p.selectorClasses*int64(1+len(identity.Classes)+classBytes)
		// New families can scan the matches again to construct part offsets.
		cost += int64(len(p.selectors)+len(membership)) + p.selectorParts
		if cost > p.remaining {
			return sparseLimitError{fmt.Errorf("css: sparse matching work limit exceeded at host %d", i)}
		}
		p.remaining -= cost
		clear(membership)
		var mask State
		available := host.Allowed.apply(identity)
		for j, sel := range p.selectors {
			if sel.part != "" {
				if _, ok := legal[sel.part]; !ok {
					continue
				}
			}
			available.Part = sel.part
			// All supported flags are on: every selector test is positive,
			// so a match here is feasible for at least one permitted state.
			if sel.match(available, nil) {
				membership[j/8] |= 1 << (j % 8)
				mask |= State(sel.states >> 1) // Drop the root flag; state bits follow it.
			}
		}
		seed := bySignature[string(membership)]
		if seed == nil {
			var targeted map[string]int
			for j, sel := range p.selectors {
				if sel.part != "" && membership[j/8]&(1<<(j%8)) != 0 {
					if targeted == nil {
						targeted = make(map[string]int)
					}
					if targeted[sel.part] == 0 {
						targeted[sel.part] = len(targeted) + 1
					}
				}
			}
			stride := 1 + len(targeted)
			// Count all family rows (even if some share dense subjects) before
			// allocating or generating any state products.
			p.slots += stride * (1 << bits.OnesCount8(uint8(mask)))
			if p.slots > MaxSubjects {
				return sparseLimitError{fmt.Errorf("css: sparse representative subject limit exceeded (%d)", MaxSubjects)}
			}
			// An actual host preserves ID matching in the dense cascade. Each
			// member has the same feasible selectors, and projection preserves
			// every flag these selectors can observe on a host or its parts.
			seed = &sparseSeed{identity: identity, mask: mask, parts: targeted, family: &sparseFamily{stride: stride}}
			p.families = append(p.families, seed)
			bySignature[string(membership)] = seed
		}
		for part, kind := range legal {
			offset := seed.parts[part]
			if kind == optionalPart {
				if offset == 0 {
					delete(legal, part)
					continue
				}
				if err := p.chargeOptionalPart(len(identity.Type)+len(identity.ID)+classBytes, part); err != nil {
					return fmt.Errorf("css: sparse host %d: %w", i, err)
				}
			}
			legal[part] = offset
		}
		plan.hosts[i] = sparseBinding{family: seed.family, parts: legal, allowed: host.Allowed}
	}
	return p.checkOptionalNameBudget()
}

const optionalPart = -1 // A legal optional name not yet assigned a family offset.

func (p *sparsePlanner) chargeOptionalPart(identityBytes int, part string) error {
	if len(part) > maxSubjectNameBytes-identityBytes {
		return errors.New("part name size limit exceeded")
	}
	p.optionalBytes += len(part)
	return p.checkOptionalNameBudget()
}

func (p *sparsePlanner) checkOptionalNameBudget() error {
	if p.optionalBytes > maxSparseNameBytes-p.names {
		return errors.New("css: aggregate host name size limit exceeded")
	}
	return nil
}

func (p *sparsePlanner) validate(host SparseHost) (map[string]int, int, error) {
	s := host.Subject
	if s.Part != "" || s.Root || s.Hover || s.Focus || s.Active || s.Disabled || s.Checked || s.Selected {
		return nil, 0, errors.New("expected a host identity without root, part or state")
	}
	if host.Allowed&^allSparseStates != 0 {
		return nil, 0, errors.New("unknown allowed state bits")
	}
	if len(s.Classes) > maxSubjectClasses || max(len(s.Type), len(s.ID)) > maxSubjectNameBytes {
		return nil, 0, errors.New("class or name size limit exceeded")
	}
	identityBytes := len(s.Type) + len(s.ID)
	classBytes := 0
	for _, class := range s.Classes {
		if len(class) > maxSubjectNameBytes-classBytes {
			return nil, 0, errors.New("class name size limit exceeded")
		}
		if class == "" || strings.ContainsRune(class, 0) {
			return nil, 0, errors.New("invalid class name")
		}
		classBytes += len(class)
	}
	identityBytes += classBytes
	if identityBytes > maxSubjectNameBytes {
		return nil, 0, errors.New("host name size limit exceeded")
	}
	partLimit := min(maxSparseParts, maxSparseTotalParts-p.parts)
	if len(host.Parts) > partLimit || len(host.OptionalParts) > partLimit-len(host.Parts) {
		return nil, 0, sparseLimitError{errors.New("supported part count limit exceeded")}
	}
	partCount := len(host.Parts) + len(host.OptionalParts)
	p.parts += partCount
	p.names += identityBytes
	var legal map[string]int
	if partCount != 0 {
		legal = make(map[string]int, partCount)
	}
	for kind, parts := range [...][]string{host.Parts, host.OptionalParts} {
		for _, part := range parts {
			if kind == 0 {
				if len(part) > maxSubjectNameBytes-identityBytes {
					return nil, 0, errors.New("part name size limit exceeded")
				}
				p.names += len(part)
				if p.names > maxSparseNameBytes {
					return nil, 0, sparseLimitError{errors.New("aggregate host name size limit exceeded")}
				}
			} else {
				// Bound the capability catalog independently of the active names.
				if len(part) > maxSubjectNameBytes || len(part) > maxSparseNameBytes-p.capabilityBytes {
					return nil, 0, errors.New("optional part name size limit exceeded")
				}
				p.capabilityBytes += len(part)
			}
			if part == "" || strings.ContainsRune(part, 0) {
				return nil, 0, errors.New("invalid part name")
			}
			if _, found := legal[part]; found {
				return nil, 0, errors.New("duplicate supported part")
			}
			offset := 0
			if kind != 0 {
				offset = optionalPart
			}
			legal[strings.Clone(part)] = offset
		}
	}
	if p.names > maxSparseNameBytes {
		return nil, 0, sparseLimitError{errors.New("aggregate host name size limit exceeded")}
	}
	return legal, classBytes, nil
}

func (p *sparsePlanner) registry() (*Registry, error) {
	// Different families can choose the same static identity with different
	// capabilities. Reuse any subject that they both need at an exact state.
	type key struct {
		typ, id, classes, part string
		state                  State
	}
	seen := make(map[key]int, p.slots-1)
	subjects := make([]Subject, 1, p.slots)
	subjects[0].Root = true
	for _, seed := range p.families {
		f := seed.family
		identity := seed.identity
		classes := slices.Clone(identity.Classes)
		slices.Sort(classes)
		identity.Classes = slices.Compact(classes)
		k := key{typ: identity.Type, id: identity.ID, classes: strings.Join(identity.Classes, "\x00")}
		parts := make([]string, f.stride)
		for name, offset := range seed.parts {
			parts[offset] = name
		}
		f.indices = make([]int, 0, f.stride*(1<<bits.OnesCount8(uint8(seed.mask))))
		// Enumerate only submasks, starting with the baseline state.
		for state := State(0); ; state = (state - seed.mask) & seed.mask {
			f.rows[state] = uint8(len(f.indices) / f.stride)
			k.state = state
			subject := state.apply(identity)
			for _, part := range parts {
				k.part = part
				index, found := seen[k]
				if !found {
					index = len(subjects)
					seen[k] = index
					subject.Part = part
					subjects = append(subjects, subject)
				}
				f.indices = append(f.indices, index)
			}
			if state == seed.mask {
				break
			}
		}
		for state := range f.rows {
			f.rows[state] = f.rows[State(state)&seed.mask]
		}
	}
	return NewRegistry(subjects)
}
