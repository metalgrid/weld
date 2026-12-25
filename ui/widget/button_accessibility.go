package widget

import "github.com/metalgrid/weld/ui"

// SetAccessibleName overrides the visible caption as the button's accessible
// name. An empty name explicitly leaves the button unnamed.
func (b *Button) SetAccessibleName(name string) {
	b.accessibleName = new(name)
}

// Accessibility reports the button's name and current action availability.
func (b *Button) Accessibility() ui.Accessibility {
	name := b.text
	if b.accessibleName != nil {
		name = *b.accessibleName
	}
	enabled := !b.StateMetadata().Disabled
	return ui.Accessibility{
		Role:        ui.RoleButton,
		Name:        name,
		Focusable:   enabled,
		Activatable: b.onClick != nil && enabled,
	}
}
