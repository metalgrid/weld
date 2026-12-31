package presentation

import (
	"image/color"
	"time"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/internal/surface"
)

// Only in-flight parts need a sampled style. Binding remains comparable.
type partSamples map[string]css.Sample

type motionFlags struct {
	isSwitch  bool
	enabled   bool
	iconColor bool
}

// Check both palettes and all states once. An idle sibling without motion
// rules needs neither history nor a per-frame scan of its parts.
func (p *palettes) prepareMotion() {
	if p.sparse == nil {
		return
	}
	var found bool
	for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
		frame := Frame{&publication{palettes: p, active: theme}}
		for slots := range frame.CompiledSlots {
			if slots.style.HasMotion() {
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
	p.motion = make([]motionFlags, count)
	for key, id := range p.sparse.indices {
		host := p.sparse.hosts[id]
		flags := motionFlags{isSwitch: host.Subject.Type == "switch"}
		for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
			frame := Frame{&publication{palettes: p, active: theme}}
			for state := State(0); state <= allStates; state++ {
				b, ok := frame.Lookup(key, state)
				if !ok {
					continue
				}
				base := b.Slots(Host).style
				flags.enabled = flags.enabled || base.HasMotion()
				for _, parts := range [][]string{host.Parts, host.OptionalParts} {
					for _, name := range parts {
						if flags.enabled {
							break
						}
						part, _ := b.PartSlots(name)
						flags.enabled = part.style.HasMotion()
					}
				}
				if host.Subject.Type == "button" && !flags.iconColor {
					icon, _ := b.PartSlots("icon")
					_, explicit := icon.Color("color")
					flags.iconColor = icon.style.AnimatesColor() || (!explicit && base.AnimatesColor())
				}
				if flags.enabled && (host.Subject.Type != "button" || flags.iconColor) {
					break
				}
			}
		}
		if p.plan != nil {
			p.motion[id] = flags
			continue
		}
		for state := State(0); state <= allStates; state++ {
			if i, ok := p.catalog.indices[lookupKey{key, state}]; ok {
				p.motion[i] = flags
			}
		}
	}
}

func (b Binding) motionFlags() motionFlags {
	if b.data == nil || b.data.palettes.motion == nil {
		return motionFlags{}
	}
	return b.data.palettes.motion[b.host]
}

func (b Binding) HasMotion() bool { return b.motionFlags().enabled }

// Unsampled returns the selector's normal style, without transient paint.
func (b Binding) Unsampled() Binding {
	b.samples = nil
	return b
}

// ReserveIcon keeps the icon advance stable through the transparent endpoint.
func (b Binding) ReserveIcon() bool { return b.motionFlags().iconColor }

// WithSamples keeps live switch and overlay paint lookups current when
// the palette or state changed between layout and paint.
func (b Binding) WithSamples(layout Binding) Binding {
	if b.data == layout.data && b.host == layout.host && b.state == layout.state {
		b.samples = layout.samples
	}
	return b
}

// HostPropertySampled reports whether a host property is actively sampled in
// this binding. A scheduled animation or transition still in delay is not active.
func (b Binding) HostPropertySampled(property string) bool {
	return b.samples != nil && (*b.samples)[partNames[Host]].ActivelySamples(property)
}

// PlainSwitchSurface keeps the caller's capsule radius when motion introduces
// layers but does not animate the radius itself.
func (b Binding) PlainSwitchSurface() surface.Style {
	layers := b.Surface()
	host := b.Slots(Host).style
	if _, ok := host.Length("border-radius"); !ok || !layers.HasLayers() || b.HostPropertySampled("border-radius") {
		return layers
	}
	return surface.NewStyle(host.WithoutBorderRadius(), surface.Parts{
		Top: b.Slots(Top).style, Highlight: b.Slots(Highlight).style,
		Shadow: b.Slots(Shadow).style, Glow: b.Slots(Glow).style,
	})
}

// partDefaults mirrors the paint sources used when a part omits a slot.
func (b Binding) partDefaults(name string, d css.PaintDefaults, plainSwitch bool) css.PaintDefaults {
	if plainSwitch {
		if name == "thumb" || name == "mark" {
			d.Background = d.Text
			if name == "thumb" {
				if c, ok := b.Slots(Mark).Color("background-color"); ok {
					d.Background = color.NRGBA(c)
				}
			}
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
	if b.motionFlags().isSwitch && b.state&css.StateChecked != 0 {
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
		if name == "thumb" && b.motionFlags().isSwitch {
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

// WithoutIcon excludes absent Button icon motion without changing style lookup.
func (b Binding) WithoutIcon() Binding {
	b.withoutIcon = true
	return b
}

// Animate records this layout's candidate. Only a presented frame becomes
// the next starting point. The key identifies a widget, not a shared CSS slot.
func (b Binding) Animate(frame *motion.Frame, key any, defaults css.PaintDefaults, plainSwitch bool) Binding {
	if frame == nil || !b.HasMotion() {
		return b
	}
	last, ok := frame.Previous(key).(Binding)
	if frame.Reduced {
		frame.Store(key, b)
		return b
	}
	if last == b {
		frame.Store(key, last)
		return b
	}
	fresh := !ok || last.data.palettes != b.data.palettes
	prev := last.Unsampled()
	var active partSamples
	var firstWake time.Duration
	sample := func(part string, current, old css.Style, d, before *css.PaintDefaults) {
		if !current.HasMotion() {
			return
		}
		partFresh := fresh || part == "icon" && last.withoutIcon
		var prior css.Sample
		if !partFresh && last.samples != nil {
			prior = (*last.samples)[part]
		}
		value, wake, activationWake := current.StageMotion(frame.Now, old, prior, d, before, partFresh)
		if !wake.IsZero() || activationWake != 0 {
			if active == nil {
				active = make(partSamples)
			}
			active[part] = value
			frame.Wake(wake)
			if activationWake != 0 && (firstWake == 0 || activationWake < firstWake) {
				firstWake = activationWake
			}
		}
	}
	sample("", b.Slots(Host).style, prev.Slots(Host).style, &defaults, &defaults)
	visit := func(name string) {
		if name == "icon" && b.withoutIcon {
			return
		}
		current, ok := b.PartSlots(name)
		if !ok || !current.style.HasMotion() {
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
	if firstWake != 0 {
		frame.StoreActivation(key, b, firstWake, func(at time.Time) {
			for part, sample := range active {
				active[part] = sample.PresentAnimation(at)
			}
		})
	} else {
		frame.Store(key, b)
	}
	return b
}
