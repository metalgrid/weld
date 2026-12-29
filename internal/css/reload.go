package css

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// Theme identifies one of the two compiled stylesheet variants.
type Theme uint8

const (
	ThemeLight Theme = iota
	ThemeDark
)

func (t Theme) valid() bool { return t == ThemeLight || t == ThemeDark }

// DirtyFlags describe which work changed styles require at a registry index.
type DirtyFlags uint8

const (
	DirtyMeasure DirtyFlags = 1 << iota
	DirtyPaint
	DirtySemanticBounds
	DirtyAll = DirtyMeasure | DirtyPaint | DirtySemanticBounds
)

// Snapshot is an immutable view of one successful publication. It can be held
// across reloads and theme switches. Its read methods do not allocate. The
// zero Snapshot has no publication and must not be used.
type Snapshot struct{ data *snapshotData }

type snapshotData struct {
	styles     [2]*Styles
	active     Theme
	generation uint64
	dirty      []DirtyFlags
}

// ActiveTheme returns the selected variant at publication.
func (s Snapshot) ActiveTheme() Theme { return s.data.active }

// Generation returns the publication number, starting at one.
func (s Snapshot) Generation() uint64 { return s.data.generation }

// Len returns the number of registered subjects in either variant.
func (s Snapshot) Len() int { return len(s.data.dirty) }

// Style returns the precompiled style for a variant and registry index. An
// invalid theme or index returns false; an empty in-range style returns true.
func (s Snapshot) Style(theme Theme, index int) (Style, bool) {
	if !theme.valid() {
		return Style{}, false
	}
	return s.data.styles[theme].Style(index)
}

// Dirty returns the flags for a registry index, or zero for an invalid index.
// Flags compare the active style with the active style in the immediately
// preceding publication. Apply them only when advancing one generation. If a
// consumer skips a generation or has no applied baseline, it must treat all
// indices as DirtyAll.
func (s Snapshot) Dirty(index int) DirtyFlags {
	if index < 0 || index >= s.Len() {
		return 0
	}
	return s.data.dirty[index]
}

// Reloader serializes stylesheet reloads and theme selections for one fixed
// registry. Readers acquire the published snapshot without taking a lock.
// Construct a Reloader with NewReloader and do not copy it after first use.
type Reloader struct {
	registry *Registry
	initial  Theme
	writers  sync.Mutex
	current  atomic.Pointer[snapshotData]
}

// NewReloader fixes the registry and the initial theme. No snapshot exists
// until the first successful reload.
func NewReloader(registry *Registry, initial Theme) (*Reloader, error) {
	if registry == nil || len(registry.order) == 0 {
		return nil, errors.New("css: reload requires a valid registry")
	}
	if !initial.valid() {
		return nil, fmt.Errorf("css: invalid theme %d", initial)
	}
	return &Reloader{registry: registry, initial: initial}, nil
}

// Snapshot reads both variants, selection, generation and dirty flags from
// the same publication. If it returns false, there is no usable snapshot yet.
func (r *Reloader) Snapshot() (Snapshot, bool) {
	data := r.current.Load()
	return Snapshot{data: data}, data != nil
}

// Reload compiles base followed by each variant and publishes them together
// only if both succeed. It preserves the selection and advances the generation
// even if no active values changed. Callers must not modify the source slices
// during the call; Reload does not retain them.
func (r *Reloader) Reload(base, light, dark []Source) error {
	r.writers.Lock()
	defer r.writers.Unlock()
	return r.reloadLocked(base, light, dark)
}

// reloadLocked requires the writer lock.
func (r *Reloader) reloadLocked(base, light, dark []Source) error {
	lightStyles, err := Compile(r.registry, base, light)
	if err != nil {
		return fmt.Errorf("css: reload light: %w", err)
	}
	darkStyles, err := Compile(r.registry, base, dark)
	if err != nil {
		return fmt.Errorf("css: reload dark: %w", err)
	}
	prev := r.current.Load()
	active := r.initial
	if prev != nil {
		active = prev.active
	}
	return r.publish(prev, [2]*Styles{lightStyles, darkStyles}, active)
}

// SwitchTheme selects an already compiled variant without parsing sources. It
// requires a successful reload and does nothing if the theme is already active.
func (r *Reloader) SwitchTheme(theme Theme) error {
	r.writers.Lock()
	defer r.writers.Unlock()

	if !theme.valid() {
		return fmt.Errorf("css: invalid theme %d", theme)
	}
	prev := r.current.Load()
	if prev == nil {
		return errors.New("css: cannot switch theme before successful reload")
	}
	if prev.active == theme {
		return nil
	}
	return r.publish(prev, prev.styles, theme)
}

// publish requires the writer lock. Nothing reachable from a snapshot may
// change after publication, so switching themes can share the compiled styles.
func (r *Reloader) publish(prev *snapshotData, styles [2]*Styles, active Theme) error {
	next := styles[active].styles
	generation := uint64(1)
	if prev != nil {
		generation = prev.generation + 1
		if generation == 0 {
			return errors.New("css: reload generation exhausted")
		}
	}
	dirty := make([]DirtyFlags, len(next))
	if prev == nil {
		for i := range dirty {
			dirty[i] = DirtyAll
		}
	} else {
		before := prev.styles[prev.active].styles
		for i, style := range next {
			dirty[i] = style.dirtySince(before[i])
		}
	}
	r.current.Store(&snapshotData{styles: styles, active: active, generation: generation, dirty: dirty})
	return nil
}

func (s Style) dirtySince(before Style) DirtyFlags {
	var flags DirtyFlags
	// A cursor change doesn't require layout, repainting, or new semantic bounds.
	for slot, old := range before.values {
		if slot != cursorSlot && s.values[slot] != old {
			if slot.affectsGeometry() {
				return DirtyAll
			}
			flags = DirtyPaint
		}
	}
	for slot := range s.values {
		if _, present := before.values[slot]; slot != cursorSlot && !present {
			if slot.affectsGeometry() {
				return DirtyAll
			}
			flags = DirtyPaint
		}
	}
	return flags
}
