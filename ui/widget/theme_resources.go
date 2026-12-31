package widget

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/fontasset"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// The window owns the actual font data. The compiler only needs names.
// Skin values keep their immutable image views alive across palette changes.
type themeResources struct {
	fonts map[string]struct{}
	skins map[string]ui.NineSlice
}

func (o ThemeOptions) snapshotResources() (*themeResources, error) {
	const maxNames = 4096
	const maxBytes = 4 << 20
	if len(o.Fonts) > maxNames || len(o.Skins) > maxNames-len(o.Fonts) {
		return nil, fmt.Errorf("widget: theme resource limit exceeded (%d)", maxNames)
	}
	r := &themeResources{}
	remaining := maxBytes
	if len(o.Fonts) > 0 {
		r.fonts = make(map[string]struct{}, len(o.Fonts))
	}
	for name, face := range o.Fonts {
		if len(name) > 4096 || len(name) > remaining || !fontasset.ValidName(name) || face == (ui.Font{}) {
			return nil, fmt.Errorf("widget: invalid font registration or name budget exceeded: %.32q", name)
		}
		remaining -= len(name)
		r.fonts[strings.Clone(name)] = struct{}{}
	}
	if len(o.Skins) > 0 {
		r.skins = make(map[string]ui.NineSlice, len(o.Skins))
	}
	for name, skin := range o.Skins {
		if len(name) > 4096 || len(name) > remaining || !utf8.ValidString(name) || strings.TrimSpace(name) == "" || strings.ContainsAny(name, ":/\\\x00") || skin == (ui.NineSlice{}) {
			return nil, fmt.Errorf("widget: invalid skin registration or name budget exceeded: %.32q", name)
		}
		remaining -= len(name)
		r.skins[strings.Clone(name)] = skin
	}
	return r, nil
}

func (r *themeResources) validate(frame presentation.Frame, hosts compiledHosts) error {
	hasFaces := false
	for slots := range frame.CompiledSlots {
		if name, ok := slots.FontFamily(); ok {
			hasFaces = true
			if _, found := r.fonts[name]; !found && !fontasset.Builtin(name) {
				return fmt.Errorf("widget: unknown font-family %.64q", name)
			}
		}
		if name, ok := slots.SkinName(); ok && name != "" {
			if _, found := r.skins[name]; !found {
				return fmt.Errorf("widget: unknown background skin %.64q", name)
			}
		}
	}
	if !hasFaces {
		return nil
	}
	for _, host := range hosts {
		if err := host.validateFaces(frame); err != nil {
			return err
		}
	}
	return nil
}

// Parts can have more representatives than the host. Compare exact states,
// including combinations that only affect a label or icon.
func (h compiledHostSpec) validateFaces(frame presentation.Frame) error {
	faces := func(b presentation.Binding) [3]string {
		var names [3]string
		names[0], _ = b.Slots(presentation.Host).FontFamily()
		if h.subject.Type == "button" {
			label, _ := b.PartSlots("label")
			icon, _ := b.PartSlots("icon")
			names[1], _ = label.FontFamily()
			names[2], _ = icon.FontFamily()
		}
		return names
	}
	base, _ := frame.Lookup(h.subject.Key, 0)
	expected := faces(base)
	for _, state := range fileThemeStates {
		b, ok := frame.Lookup(h.subject.Key, state)
		if ok && faces(b) != expected {
			return fmt.Errorf("widget: %s %.32q changes font-family in state %#x", h.subject.Type, h.subject.Key, state)
		}
	}
	return nil
}
