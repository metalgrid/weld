package widget

import "github.com/metalgrid/weld/ui"

// SetAccessibleName overrides the visible caption as the switch's accessible
// name. An empty name explicitly leaves the switch unnamed.
func (s *Switch) SetAccessibleName(name string) {
	s.accessibleName = new(name)
}

// Accessibility reports the switch's name and current action availability.
func (s *Switch) Accessibility() ui.Accessibility {
	name := s.label
	if s.cssPaint != nil {
		name = s.cssPaint.label.caption
	}
	if s.accessibleName != nil {
		name = *s.accessibleName
	}
	enabled := s.state != nil && !s.StateMetadata().Disabled
	return ui.Accessibility{
		Role:        ui.RoleSwitch,
		Name:        name,
		Checked:     s.state.Checked(),
		Focusable:   enabled,
		Activatable: enabled,
	}
}
