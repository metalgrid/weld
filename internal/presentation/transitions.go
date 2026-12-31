package presentation

import (
	"image/color"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/motion"
)

// Only in-flight parts need a sampled style. Binding remains comparable.
type partSamples map[string]css.Sample

type transitionFlags struct {
	isSwitch  bool
	enabled   bool
	iconColor bool
}

// Check both palettes and all states once. An idle sibling without transition
// rules needs neither history nor a per-frame scan of its parts.
func (p *palettes) prepareTransitions() {
	if p.sparse == nil {
		return
	}
	var found bool
	for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
		frame := Frame{&publication{palettes: p, active: theme}}
		for slots := range frame.CompiledSlots {
			if slots.style.HasTransitions() {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return
	}
	count := len(p.sparse.hosts)
	if p.plan == nil {
		count = len(p.catalog.hosts)
	}
	p.transitions = make([]transitionFlags, count)
	for key, id := range p.sparse.indices {
		host := p.sparse.hosts[id]
		flags := transitionFlags{isSwitch: host.Subject.Type == "switch"}
		for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
			frame := Frame{&publication{palettes: p, active: theme}}
			for state := State(0); state <= allStates; state++ {
				b, ok := frame.Lookup(key, state)
				if !ok {
					continue
				}
				base := b.Slots(Host).style
				flags.enabled = flags.enabled || base.HasTransitions()
				for _, parts := range [][]string{host.Parts, host.OptionalParts} {
					for _, name := range parts {
						if flags.enabled {
							break
						}
						part, _ := b.PartSlots(name)
						flags.enabled = part.style.HasTransitions()
					}
				}
				if host.Subject.Type == "button" && !flags.iconColor {
					icon, _ := b.PartSlots("icon")
					_, explicit := icon.Color("color")
					flags.iconColor = icon.style.TransitionsColor() || (!explicit && base.TransitionsColor())
				}
				if flags.enabled && (host.Subject.Type != "button" || flags.iconColor) {
					break
				}
			}
		}
		if p.plan != nil {
			p.transitions[id] = flags
			continue
		}
		for state := State(0); state <= allStates; state++ {
			if i, ok := p.catalog.indices[lookupKey{key, state}]; ok {
				p.transitions[i] = flags
			}
		}
	}
}

func (b Binding) transitionFlags() transitionFlags {
	if b.data == nil || b.data.palettes.transitions == nil {
		return transitionFlags{}
	}
	return b.data.palettes.transitions[b.host]
}

func (b Binding) HasTransitions() bool { return b.transitionFlags().enabled }

// ReserveIcon keeps the icon advance stable through the transparent endpoint.
func (b Binding) ReserveIcon() bool { return b.transitionFlags().iconColor }

// WithSamples keeps live switch and overlay paint lookups current when
// the palette or state changed between layout and paint.
func (b Binding) WithSamples(layout Binding) Binding {
	if b.data == layout.data && b.host == layout.host && b.state == layout.state {
		b.samples = layout.samples
	}
	return b
}

// partDefaults mirrors the paint sources used when a part omits a slot.
func (b Binding) partDefaults(name string, d css.PaintDefaults, plainSwitch bool) css.PaintDefaults {
	if plainSwitch {
		if name == "thumb" {
			d.Background = d.Text
		} else if b.state&css.StateChecked != 0 {
			d.Background = d.Selection
		}
		return d
	}
	host := b.Slots(Host)
	if c, ok := host.Color("color"); ok {
		d.Text = color.NRGBA(c)
	}
	if c, ok := host.Color("selection-color"); ok {
		d.Selection = color.NRGBA(c)
	}
	if b.transitionFlags().isSwitch && b.state&css.StateChecked != 0 {
		d.Background = d.Selection
	}
	if c, ok := host.Color("background-color"); ok {
		d.Background = color.NRGBA(c)
	}
	d.Radius = host.Pixels("border-radius", d.Radius)
	d.Gradient = css.Gradient{None: true}
	switch name {
	case "track", "search", "editor":
	case "selection", "range", "thumb":
		d.Background = d.Selection
		if name == "thumb" && b.transitionFlags().isSwitch {
			d.Background = d.Text
			if c, ok := b.Slots(Mark).Color("background-color"); ok {
				d.Background = color.NRGBA(c)
			}
		}
	case "mark":
		d.Background = d.Text
	default:
		d.Background = color.NRGBA{}
	}
	return d
}

// Animate records this layout's candidate. Only a presented frame becomes
// the next starting point. The key identifies a widget, not a shared CSS slot.
func (b Binding) Animate(frame *motion.Frame, key any, defaults css.PaintDefaults, plainSwitch bool) Binding {
	if frame == nil || !b.HasTransitions() {
		return b
	}
	last, ok := frame.Previous(key).(Binding)
	if frame.Reduced || !ok || last.data.palettes != b.data.palettes {
		frame.Store(key, b)
		return b
	}
	if last == b {
		frame.Store(key, last)
		return b
	}
	prev := last
	prev.samples = nil
	var active partSamples
	sample := func(part string, current, old css.Style, d, before *css.PaintDefaults) {
		if !current.HasTransitions() {
			return
		}
		var prior css.Sample
		if last.samples != nil {
			prior = (*last.samples)[part]
		}
		value, wake := current.SampleFrom(frame.Now, old, prior, d, before)
		if !wake.IsZero() {
			if active == nil {
				active = make(partSamples)
			}
			active[part] = value
			frame.Wake(wake)
		}
	}
	sample("", b.Slots(Host).style, prev.Slots(Host).style, &defaults, &defaults)
	visit := func(name string) {
		current, ok := b.PartSlots(name)
		if !ok || !current.style.HasTransitions() {
			return
		}
		old, _ := prev.PartSlots(name)
		to, from := b.partDefaults(name, defaults, plainSwitch), last.partDefaults(name, defaults, plainSwitch)
		sample(name, current.style, old.style, &to, &from)
	}
	p := b.data.palettes
	if p.plan != nil {
		host := p.sparse.hosts[b.host]
		for _, name := range host.Parts {
			visit(name)
		}
		for _, name := range host.OptionalParts {
			visit(name)
		}
	} else {
		for _, name := range partNames[1:] {
			visit(name)
		}
		for name := range p.catalog.hosts[b.host].parts {
			visit(name)
		}
	}
	if active != nil {
		b.samples = &active
	}
	frame.Store(key, b)
	return b
}
