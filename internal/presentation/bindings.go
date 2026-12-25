// Package presentation binds a finite set of control styles to compiled CSS
// and paint values. Callers own control behavior, class names and theme paths.
package presentation

import (
	"errors"
	"fmt"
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

// Part identifies the host or a named part of the host.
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

type key struct {
	class string
	state State
}

// Bindings owns the fixed registry and publishes complete prepared palettes.
// Use New to construct it and do not copy it after first use.
type Bindings struct {
	registry *css.Registry
	indices  map[key]int
	initial  css.Theme
	writers  sync.Mutex
	current  atomic.Pointer[publication]
}

// New fixes the class and state registry without retaining the caller's specs.
// The first successful reload makes a frame available.
func New(specs []ClassSpec, initial css.Theme) (*Bindings, error) {
	if initial != css.ThemeLight && initial != css.ThemeDark {
		return nil, fmt.Errorf("presentation: invalid theme %d", initial)
	}
	b := &Bindings{indices: make(map[key]int), initial: initial}
	subjects := []css.Subject{{Root: true}}
	for _, spec := range specs {
		if spec.Class == "" {
			return nil, errors.New("presentation: empty class")
		}
		for i := range len(spec.States) + 1 {
			var state State
			if i > 0 {
				state = spec.States[i-1]
			}
			if state & ^allStates != 0 {
				return nil, fmt.Errorf("presentation: invalid state %d for class %q", state, spec.Class)
			}
			k := key{spec.Class, state}
			if _, ok := b.indices[k]; ok {
				return nil, fmt.Errorf("presentation: duplicate class %q state %d", spec.Class, state)
			}
			b.indices[k] = len(b.indices)
			classes := []string{spec.Class}
			for _, name := range partNames {
				subjects = append(subjects, css.Subject{
					Classes: classes, Part: name,
					Hover: state&Hovered != 0, Focus: state&Focused != 0, Active: state&Pressed != 0,
					Checked: state&Checked != 0, Selected: state&Selected != 0, Disabled: state&Disabled != 0,
				})
			}
		}
	}
	registry, err := css.NewRegistry(subjects)
	if err != nil {
		return nil, fmt.Errorf("presentation: %w", err)
	}
	b.registry = registry
	return b, nil
}

// Reload compiles both variants from source and publishes their prepared paint
// values together. On failure it leaves the current frame unchanged.
func (b *Bindings) Reload(base, light, dark []css.Source) error {
	return b.reload(func(r *css.Reloader) error { return r.Reload(base, light, dark) })
}

// ReloadFiles reloads both variants from trusted local paths using the CSS
// file loader's bounded reads. It has the same publication guarantee as Reload.
func (b *Bindings) ReloadFiles(base, light, dark string) error {
	return b.reload(func(r *css.Reloader) error { return r.ReloadFiles(base, light, dark) })
}

func (b *Bindings) reload(load func(*css.Reloader) error) error {
	b.writers.Lock()
	defer b.writers.Unlock()

	prev := b.current.Load()
	active, generation := b.initial, uint64(1)
	if prev != nil {
		active, generation = prev.active, prev.generation+1
		if generation == 0 {
			return errors.New("presentation: generation exhausted")
		}
	}
	// Use the CSS reloader as a private staging area. No caller can see the
	// compiled values until their surface caches are also ready.
	staging, err := css.NewReloader(b.registry, active)
	if err != nil {
		return err
	}
	if err := load(staging); err != nil {
		return err
	}
	styles, _ := staging.Snapshot() // A successful load always produces a CSS snapshot.
	prepared := &palettes{indices: b.indices, styles: styles}
	for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
		paints := make([]paint, len(b.indices))
		for host := range paints {
			part := func(p Part) css.Style { return prepared.style(theme, host, p) }
			paints[host] = paint{
				surface: surface.NewStyle(part(Host), surface.Parts{
					Top: part(Top), Highlight: part(Highlight), Shadow: part(Shadow), Glow: part(Glow),
				}),
				fill: surface.NewFill(part(Fill)),
			}
		}
		prepared.paint[theme] = paints
	}
	b.current.Store(&publication{prepared, active, generation})
	return nil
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
	indices map[key]int
	styles  css.Snapshot
	paint   [2][]paint
}

func (p *palettes) style(theme css.Theme, host int, part Part) css.Style {
	// CSS index zero belongs to the root. The remaining subjects are groups
	// of one host and its parts; paint caches have only one entry per group.
	style, _ := p.styles.Style(theme, 1+host*int(partCount)+int(part))
	return style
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

// Lookup returns the exact compiled class and state, without falling back to
// another state or class. A miss returns an empty binding and false.
func (f Frame) Lookup(class string, state State) (Binding, bool) {
	host, ok := f.data.palettes.indices[key{class, state}]
	if !ok {
		return Binding{}, false
	}
	return Binding{f.data, host}, true
}

// Binding is the resolved paint and style of one control in one frame.
// Its zero value has no paint or slots.
type Binding struct {
	data *publication
	host int
}

func (b Binding) Surface() surface.Style {
	if b.data == nil {
		return surface.Style{}
	}
	return b.data.palettes.paint[b.data.active][b.host].surface
}

func (b Binding) Fill() surface.Fill {
	if b.data == nil {
		return surface.Fill{}
	}
	return b.data.palettes.paint[b.data.active][b.host].fill
}

// Slots returns the compiled slot values for the host or a named part.
func (b Binding) Slots(part Part) Slots {
	if b.data == nil || part >= partCount {
		return Slots{}
	}
	return Slots{b.data.palettes.style(b.data.active, b.host, part)}
}

// Slots is an immutable view of typed CSS values, with no default values
// applied. Use Color or Length to distinguish absent values from explicit zeroes.
type Slots struct{ style css.Style }

func (s Slots) Color(slot string) (ui.Color, bool) {
	v, ok := s.style.Color(slot)
	return ui.Color(v), ok
}

func (s Slots) Length(slot string) (css.Length, bool) { return s.style.Length(slot) }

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
