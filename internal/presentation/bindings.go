// Package presentation binds a finite set of control styles to compiled CSS
// and paint values. Callers own control behavior, selector identity and theme paths.
package presentation

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
)

// State is a combination of selector flags on a control and its parts.
type State uint8

const (
	Hovered State = 1 << iota
	Focused
	Pressed
	Checked
	Disabled
	Selected
	allStates = Hovered | Focused | Pressed | Checked | Disabled | Selected
)

// Part identifies the host or one of its built-in parts.
type Part uint8

const (
	Host Part = iota
	Top
	Highlight
	Shadow
	Glow
	Fill
	Mark
	partCount
)

var partNames = [partCount]string{
	Host: "", Top: "top", Highlight: "highlight", Shadow: "shadow", Glow: "glow", Fill: "fill", Mark: "mark",
}

// ClassSpec lists the nonzero state combinations a class can reach. The
// unadorned state (zero) is always registered.
type ClassSpec struct {
	Class  string
	States []State
}

// SubjectSpec registers one widget identity. Key identifies it to Frame.Lookup
// and is not a CSS selector. Keys must be nonempty and at most 4096 bytes.
// Keys and CSS identities must both be unique.
// State zero is implicit; States lists additional nonzero combinations and
// Parts adds distinct, nonempty named parts. Built-in part names are reserved.
type SubjectSpec struct {
	Key     string
	Type    string
	ID      string
	Classes []string
	States  []State
	Parts   []string

	// OptionalParts lists additional names registered only when targeted by
	// a rule. Only NewSparseSubjectsWithValidator accepts these capabilities.
	OptionalParts []string

	// OmitDecorations disables the default dense registration of built-in parts.
	OmitDecorations bool

	// OptionalDecorations lets CSS target top, highlight, shadow, glow, fill,
	// and mark. Only sparse registration accepts this flag, and it still
	// requires OmitDecorations. Untargeted built-ins remain unregistered.
	OptionalDecorations bool

	// activeDecorations is populated by dense registrations that need only
	// certain built-ins, or when expanding a sparse catalog for dense fallback.
	activeDecorations partMask
}

// WithSurfaceParts registers only the built-in parts used by Surface, leaving
// out fill and mark. Named Parts are unaffected. Use with dense registration.
func (s SubjectSpec) WithSurfaceParts() SubjectSpec {
	s.OmitDecorations = true
	s.activeDecorations = 1<<Top | 1<<Highlight | 1<<Shadow | 1<<Glow
	return s
}

type partMask uint8

func (s SubjectSpec) builtinMask() partMask {
	if s.OmitDecorations {
		return 1<<Host | s.activeDecorations
	}
	return 1<<partCount - 1
}

func (m partMask) count() int { return bits.OnesCount8(uint8(m)) }

const (
	maxKeyBytes         = 4096
	maxSubjectClasses   = 64
	maxSubjectNameBytes = 4096
)

type lookupKey struct {
	name  string
	state State
}

type target struct {
	first    int            // CSS index of the host; its parts immediately follow.
	builtins partMask       // Registered built-ins at the start of the row in Part order.
	parts    map[string]int // Additional named part offsets, shared across states.
}

type catalog struct {
	indices map[lookupKey]int
	hosts   []target
}

// Bindings owns the fixed registry and publishes complete prepared palettes.
// Use a constructor and do not copy it after first use.
type Bindings struct {
	registry *css.Registry
	catalog  *catalog
	sparse   *sparseCatalog
	initial  css.Theme
	validate func(Frame) error
	writers  sync.Mutex
	current  atomic.Pointer[publication]
}

// New registers each class as both the lookup key and the only CSS class.
// The first successful reload makes a frame available.
func New(specs []ClassSpec, initial css.Theme) (*Bindings, error) {
	if len(specs) > (css.MaxSubjects-1)/int(partCount) {
		return nil, subjectLimitError()
	}
	subjects := make([]SubjectSpec, len(specs))
	for i, spec := range specs {
		if spec.Class == "" {
			return nil, errors.New("presentation: empty class")
		}
		subjects[i] = SubjectSpec{Key: spec.Class, Classes: []string{spec.Class}, States: spec.States}
	}
	return NewSubjects(subjects, initial)
}

// NewSubjects fixes the widget registry without retaining caller-owned storage.
// The first successful reload makes a frame available.
func NewSubjects(specs []SubjectSpec, initial css.Theme) (*Bindings, error) {
	return NewSubjectsWithValidator(specs, initial, nil)
}

// NewSubjectsWithValidator checks each prepared palette on reload before either
// can be published. A nil validator skips validation. The validator runs under
// the writer lock and must not call Reload, ReloadFiles, or SwitchTheme on these
// bindings. The candidate frame is immutable, including if validation fails.
func NewSubjectsWithValidator(specs []SubjectSpec, initial css.Theme, validate func(Frame) error) (*Bindings, error) {
	if initial != css.ThemeLight && initial != css.ThemeDark {
		return nil, fmt.Errorf("presentation: invalid theme %d", initial)
	}
	count := 1 // The root is shared by every host.
	for _, spec := range specs {
		if spec.OptionalDecorations {
			return nil, errors.New("presentation: optional decorations require sparse registration")
		}
		if len(spec.OptionalParts) != 0 {
			return nil, errors.New("presentation: optional parts require sparse registration")
		}
		remaining := css.MaxSubjects - count
		builtins := spec.builtinMask().count()
		if len(spec.Parts) > remaining-builtins {
			return nil, subjectLimitError()
		}
		width := builtins + len(spec.Parts)
		if len(spec.States) >= remaining/width {
			return nil, subjectLimitError()
		}
		count += width * (1 + len(spec.States))
	}

	registry, c, err := registerDense(specs, count)
	if err != nil {
		return nil, err
	}
	return &Bindings{registry: registry, catalog: c, initial: initial, validate: validate}, nil
}

func registerDense(specs []SubjectSpec, count int) (*css.Registry, *catalog, error) {
	c := &catalog{indices: make(map[lookupKey]int)}
	subjects := make([]css.Subject, 1, count)
	subjects[0].Root = true
	for _, spec := range specs {
		var err error
		subjects, err = c.register(subjects, spec)
		if err != nil {
			return nil, nil, err
		}
	}
	registry, err := css.NewRegistry(subjects)
	if err != nil {
		return nil, nil, fmt.Errorf("presentation: %w", err)
	}
	return registry, c, nil
}

func subjectLimitError() error {
	return fmt.Errorf("presentation: registry subject limit exceeded (%d)", css.MaxSubjects)
}

func (c *catalog) register(subjects []css.Subject, spec SubjectSpec) ([]css.Subject, error) {
	if spec.Key == "" {
		return nil, errors.New("presentation: empty key")
	}
	if len(spec.Key) > maxKeyBytes {
		return nil, fmt.Errorf("presentation: key size limit exceeded (%d bytes)", maxKeyBytes)
	}
	if _, exists := c.indices[lookupKey{name: spec.Key}]; exists {
		return nil, fmt.Errorf("presentation: duplicate key %q", spec.Key)
	}
	if err := spec.checkNameSizes(); err != nil {
		return nil, err
	}
	name := strings.Clone(spec.Key)
	classes := slices.Clone(spec.Classes)
	for i, class := range classes {
		classes[i] = strings.Clone(class)
	}
	typ, id := strings.Clone(spec.Type), strings.Clone(spec.ID)
	var extra map[string]int
	var names [partCount]string
	builtins := spec.builtinMask()
	parts := names[:0]
	for part, name := range partNames {
		if builtins&(1<<part) != 0 {
			parts = append(parts, name)
		}
	}
	if len(spec.Parts) != 0 {
		extra = make(map[string]int, len(spec.Parts))
		parts = slices.Grow(parts, len(spec.Parts))
		for _, part := range spec.Parts {
			if part == "" {
				return nil, fmt.Errorf("presentation: empty part for key %q", name)
			}
			if _, exists := extra[part]; exists || slices.Contains(partNames[:], part) {
				return nil, fmt.Errorf("presentation: duplicate part %q for key %q", part, name)
			}
			part = strings.Clone(part)
			extra[part] = len(parts)
			parts = append(parts, part)
		}
	}
	for i := range 1 + len(spec.States) {
		var state State
		if i != 0 {
			state = spec.States[i-1]
		}
		if state & ^allStates != 0 {
			return nil, fmt.Errorf("presentation: invalid state %d for key %q", state, name)
		}
		k := lookupKey{name, state}
		if _, exists := c.indices[k]; exists {
			return nil, fmt.Errorf("presentation: duplicate state %d for key %q", state, name)
		}
		c.indices[k] = len(c.hosts)
		c.hosts = append(c.hosts, target{first: len(subjects), builtins: builtins, parts: extra})
		for _, part := range parts {
			subjects = append(subjects, css.Subject{
				Type: typ, ID: id, Classes: classes, Part: part,
				Hover: state&Hovered != 0, Focus: state&Focused != 0, Active: state&Pressed != 0,
				Checked: state&Checked != 0, Selected: state&Selected != 0, Disabled: state&Disabled != 0,
			})
		}
	}
	return subjects, nil
}

var errSubjectNameSize = errors.New("presentation: registry class or name size limit exceeded")

func (s SubjectSpec) checkNameSizes() error {
	// Mirror the CSS registry limits before copying names. NewRegistry still
	// validates each expanded subject, including canonical CSS identity.
	if len(s.Classes) > maxSubjectClasses {
		return errSubjectNameSize
	}
	longestPart := 0
	builtins := s.builtinMask()
	for part, name := range partNames {
		if builtins&(1<<part) != 0 {
			longestPart = max(longestPart, len(name))
		}
	}
	for _, name := range s.Parts {
		longestPart = max(longestPart, len(name))
	}
	remaining := maxSubjectNameBytes - longestPart
	for _, names := range [][]string{{s.Type, s.ID}, s.Classes} {
		for _, name := range names {
			if len(name) > remaining {
				return errSubjectNameSize
			}
			remaining -= len(name)
		}
	}
	return nil
}

// Reload compiles both variants from source and publishes their prepared paint
// values together. On failure it leaves the current frame unchanged.
func (b *Bindings) Reload(base, light, dark []css.Source) error {
	b.writers.Lock()
	defer b.writers.Unlock()
	return b.reloadLocked(base, light, dark)
}

// ReloadFiles reloads both variants from trusted local paths using the CSS
// file loader's bounded reads. It has the same publication guarantee as Reload.
func (b *Bindings) ReloadFiles(base, light, dark string) error {
	b.writers.Lock()
	defer b.writers.Unlock()
	sources, err := css.ReadThemeFiles(base, light, dark)
	if err != nil {
		return err
	}
	return b.reloadLocked(sources[:1], sources[1:2], sources[2:])
}

func (b *Bindings) reloadLocked(base, light, dark []css.Source) error {
	prev := b.current.Load()
	active, generation := b.initial, uint64(1)
	if prev != nil {
		active, generation = prev.active, prev.generation+1
		if generation == 0 {
			return errors.New("presentation: generation exhausted")
		}
	}
	var prepared *palettes
	var err error
	if b.sparse != nil {
		prepared, err = b.sparse.prepare(base, light, dark)
	} else {
		prepared, err = prepareDense(b.registry, b.catalog, base, light, dark)
	}
	if err != nil {
		return err
	}
	prepared.prepareTransitions()
	if b.validate != nil {
		var errs []error
		for theme, name := range [...]string{"light", "dark"} {
			candidate := Frame{&publication{prepared, css.Theme(theme), generation}}
			if err := b.validate(candidate); err != nil {
				errs = append(errs, fmt.Errorf("presentation: validate %s palette: %w", name, err))
			}
		}
		if err := errors.Join(errs...); err != nil {
			return err
		}
	}
	b.current.Store(&publication{prepared, active, generation})
	return nil
}

func prepareDense(registry *css.Registry, c *catalog, base, light, dark []css.Source) (*palettes, error) {
	prepared := &palettes{catalog: c}
	for theme, variant := range [...][]css.Source{light, dark} {
		styles, err := css.Compile(registry, base, variant)
		if err != nil {
			return nil, fmt.Errorf("css: reload %s: %w", [...]string{"light", "dark"}[theme], err)
		}
		prepared.styles[theme] = styles
	}
	for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
		paints := make([]paint, len(c.hosts))
		for host, target := range c.hosts {
			part := func(p Part) css.Style {
				style, _ := prepared.builtinStyle(theme, target, p)
				return style
			}
			paints[host] = paint{
				surface: surface.NewStyle(part(Host), surface.Parts{
					Top: part(Top), Highlight: part(Highlight), Shadow: part(Shadow), Glow: part(Glow),
				}),
				fill: surface.NewFill(part(Fill)),
			}
		}
		prepared.paint[theme] = paints
	}
	return prepared, nil
}

// SwitchTheme selects an already prepared variant without visiting any styles.
// Selecting the current variant is a no-op.
func (b *Bindings) SwitchTheme(theme css.Theme) error {
	if theme != css.ThemeLight && theme != css.ThemeDark {
		return fmt.Errorf("presentation: invalid theme %d", theme)
	}
	b.writers.Lock()
	defer b.writers.Unlock()

	prev := b.current.Load()
	if prev == nil {
		return errors.New("presentation: cannot switch theme before successful reload")
	}
	if prev.active == theme {
		return nil
	}
	if prev.generation+1 == 0 {
		return errors.New("presentation: generation exhausted")
	}
	b.current.Store(&publication{prev.palettes, theme, prev.generation + 1})
	return nil
}

type paint struct {
	surface surface.Style
	fill    surface.Fill
}

type palettes struct {
	transitions []transitionFlags
	sparse      *sparseCatalog
	plan        *css.SparsePlan
	catalog     *catalog
	styles      [2]*css.Styles
	paint       [2][]paint
}

func (p *palettes) style(theme css.Theme, index int) css.Style {
	style, _ := p.styles[theme].Style(index)
	return style
}

func (p *palettes) builtinStyle(theme css.Theme, target target, part Part) (css.Style, bool) {
	bit := partMask(1) << part
	if target.builtins&bit == 0 {
		return css.Style{}, false
	}
	offset := (target.builtins & (bit - 1)).count()
	return p.style(theme, target.first+offset), true
}

type publication struct {
	palettes   *palettes
	active     css.Theme
	generation uint64
}

// Frame is an immutable view of one publication and its selected palette. It
// stays valid across reloads and theme switches. The zero Frame is not usable.
type Frame struct{ data *publication }

// Snapshot acquires a frame without locking. It returns false before the
// first successful reload.
func (b *Bindings) Snapshot() (Frame, bool) {
	data := b.current.Load()
	return Frame{data}, data != nil
}

// ActiveTheme returns the variant selected when the frame was acquired.
func (f Frame) ActiveTheme() css.Theme { return f.data.active }

// Generation identifies the publication, starting at one for each Bindings.
func (f Frame) Generation() uint64 { return f.data.generation }

// Lookup returns the exact compiled key and state, without falling back to
// another state or matching a CSS selector. A miss returns an empty binding and false.
func (f Frame) Lookup(key string, state State) (Binding, bool) {
	if len(key) > maxKeyBytes || state&^allStates != 0 {
		return Binding{}, false
	}
	p := f.data.palettes
	if p.plan != nil {
		host, ok := p.sparse.indices[key]
		if !ok {
			return Binding{}, false
		}
		mapped := state.cssState()
		if mapped&^p.sparse.hosts[host].Allowed != 0 {
			return Binding{}, false
		}
		return Binding{data: f.data, host: host, state: mapped}, true
	}
	host, ok := p.catalog.indices[lookupKey{key, state}]
	if !ok {
		return Binding{}, false
	}
	return Binding{data: f.data, host: host, state: state.cssState()}, true
}

// LookupPart distinguishes an unknown part from a declared part with no rules.
func (f Frame) LookupPart(key, name string, state State) (Slots, bool) {
	b, ok := f.Lookup(key, state)
	if !ok || name == "" {
		return Slots{}, false
	}
	slots, found := b.PartSlots(name)
	p := f.data.palettes
	if !found && p.sparse != nil {
		host := p.sparse.indices[key]
		found = slices.Contains(p.sparse.hosts[host].OptionalParts, name)
	}
	return slots, found
}

// HostStates returns the states to validate for a registered key. Bit n is
// set for presentation State(n). Dense frames include every registered state;
// sparse frames include the lowest reachable state for each distinct compiled
// host representative for this key. Other reachable states still work with
// Lookup. A validator whose defaults depend on the exact state must validate
// all its reachable states instead. An unknown key returns zero and false.
func (f Frame) HostStates(key string) (uint64, bool) {
	if len(key) > maxKeyBytes {
		return 0, false
	}
	p := f.data.palettes
	var states uint64
	if p.plan == nil {
		if _, ok := p.catalog.indices[lookupKey{name: key}]; !ok {
			return 0, false
		}
		for state := State(0); state <= allStates; state++ {
			if _, ok := p.catalog.indices[lookupKey{key, state}]; ok {
				states |= uint64(1) << state
			}
		}
		return states, true
	}
	host, ok := p.sparse.indices[key]
	if !ok {
		return 0, false
	}
	var seen [(css.MaxSubjects + 63) / 64]uint64
	for state := State(0); state <= allStates; state++ {
		index, ok := p.plan.Lookup(host, state.cssState(), "")
		if !ok {
			continue
		}
		bit := uint64(1) << (index % 64)
		if seen[index/64]&bit == 0 {
			seen[index/64] |= bit
			states |= uint64(1) << state
		}
	}
	return states, true
}

// Binding is the resolved paint and style of one control in one frame.
// Its zero value has no paint or slots.
type Binding struct {
	data    *publication
	host    int
	state   css.State // Only used by sparse bindings.
	samples *partSamples
}

func (b Binding) Surface() surface.Style {
	if b.data == nil {
		return surface.Style{}
	}
	p := b.data.palettes
	if p.plan != nil || b.samples != nil {
		var parts surface.Parts
		if p.plan == nil || p.sparse.hasDecorations(b.host) {
			parts = surface.Parts{
				Top: b.Slots(Top).style, Highlight: b.Slots(Highlight).style,
				Shadow: b.Slots(Shadow).style, Glow: b.Slots(Glow).style,
			}
		}
		return surface.NewStyle(b.Slots(Host).style, parts)
	}
	return p.paint[b.data.active][b.host].surface
}

func (b Binding) Fill() surface.Fill {
	if b.data == nil {
		return surface.Fill{}
	}
	if b.data.palettes.plan != nil || b.samples != nil {
		return surface.NewFill(b.Slots(Fill).style)
	}
	return b.data.palettes.paint[b.data.active][b.host].fill
}

// PartSurface resolves a named surface and its flat decorative parts.
func (b Binding) PartSurface(name string) surface.Style {
	base, _ := b.PartSlots(name)
	top, _ := b.PartSlots(name + "-top")
	highlight, _ := b.PartSlots(name + "-highlight")
	shadow, _ := b.PartSlots(name + "-shadow")
	glow, _ := b.PartSlots(name + "-glow")
	return surface.NewStyle(base.style, surface.Parts{
		Top: top.style, Highlight: highlight.style, Shadow: shadow.style, Glow: glow.style,
	})
}

// PartFill resolves the gradient stops and radius of a named fill.
func (b Binding) PartFill(name string) surface.Fill {
	slots, _ := b.PartSlots(name)
	return surface.NewFill(slots.style)
}

// Slots returns the compiled slot values for the host or a built-in part.
// An unregistered part returns empty slots.
func (b Binding) Slots(part Part) Slots {
	if b.data == nil || part >= partCount {
		return Slots{}
	}
	if b.samples != nil {
		if value, ok := (*b.samples)[partNames[part]]; ok {
			return Slots{value.Style}
		}
	}
	p := b.data.palettes
	if p.plan != nil {
		if part != Host && !p.sparse.hasDecorations(b.host) {
			return Slots{}
		}
		slots, _ := b.sparseSlots(partNames[part])
		return slots
	}
	style, _ := p.builtinStyle(b.data.active, p.catalog.hosts[b.host], part)
	return Slots{style}
}

// PartSlots returns the slots for a registered built-in or additional part.
// An unregistered or empty name returns empty slots and false.
func (b Binding) PartSlots(name string) (Slots, bool) {
	if b.data == nil || name == "" {
		return Slots{}, false
	}
	if b.samples != nil {
		if value, ok := (*b.samples)[name]; ok {
			return Slots{value.Style}, true
		}
	}
	p := b.data.palettes
	if p.plan != nil {
		return b.sparseSlots(name)
	}
	target := p.catalog.hosts[b.host]
	if part := slices.Index(partNames[:], name); part >= 0 {
		style, ok := p.builtinStyle(b.data.active, target, Part(part))
		return Slots{style}, ok
	}
	offset, ok := target.parts[name]
	if !ok {
		return Slots{}, false
	}
	return Slots{p.style(b.data.active, target.first+offset)}, true
}

func (b Binding) sparseSlots(part string) (Slots, bool) {
	plan := b.data.palettes.plan
	index, ok := plan.Lookup(b.host, b.state, part)
	if index < 0 {
		return Slots{}, ok // A legal, untargeted part has no overrides.
	}
	style, _ := plan.Styles(b.data.active).Style(index)
	return Slots{style}, true
}

// CompiledSlots visits the active palette's distinct registry entries,
// including targeted parts. Sparse plans share entries across exact states.
func (f Frame) CompiledSlots(yield func(Slots) bool) {
	p := f.data.palettes
	styles := p.styles[f.data.active]
	if p.plan != nil {
		styles = p.plan.Styles(f.data.active)
	}
	for i := range styles.Len() {
		style, _ := styles.Style(i)
		if !yield(Slots{style}) {
			return
		}
	}
}

// Slots is an immutable view of typed CSS values, with no default values
// applied. Its getters distinguish absent values from explicit zeroes or none.
type Slots struct{ style css.Style }

func (s Slots) FontFamily() (string, bool) { return s.style.FontFamily() }
func (s Slots) SkinName() (string, bool)   { return s.style.SkinName() }

func (s Slots) Color(slot string) (ui.Color, bool) {
	v, ok := s.style.Color(slot)
	return ui.Color(v), ok
}

func (s Slots) Length(slot string) (css.Length, bool) { return s.style.Length(slot) }

// Alignment returns the canonical keyword only when the alignment or cursor slot is set.
func (s Slots) Alignment(slot string) (string, bool) { return s.style.Alignment(slot) }

// Gradient returns a fresh paint payload, or nil for explicit none. The
// boolean reports whether the slot was present.
func (s Slots) Gradient() (*ui.Gradient, bool) {
	v, ok := s.style.Gradient()
	if !ok || v.None {
		return nil, ok
	}
	direction := ui.GradientToBottom
	if v.Direction == css.GradientToRight {
		direction = ui.GradientToRight
	}
	return &ui.Gradient{Direction: direction, From: ui.Color(v.From), To: ui.Color(v.To)}, true
}

// Shadow returns fresh shadow geometry, or nil for explicit none. The boolean
// reports whether the slot was present. Read its color from shadow-color.
func (s Slots) Shadow() (*ui.Shadow, bool) {
	v, ok := s.style.Shadow()
	if !ok || v.None {
		return nil, ok
	}
	return &ui.Shadow{Offset: ui.Point{X: v.X, Y: v.Y}, Blur: v.Blur, Spread: v.Spread}, true
}

// RGBA returns a transparent color for an absent color slot.
func (s Slots) RGBA(slot string) ui.Color {
	v, _ := s.Color(slot)
	return v
}

// Pixels returns fallback for an absent or automatic length.
func (s Slots) Pixels(slot string, fallback float32) float32 {
	if v, ok := s.Length(slot); ok && !v.Auto {
		return v.PX
	}
	return fallback
}
