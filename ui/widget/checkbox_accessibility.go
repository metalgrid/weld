package widget

import "github.com/metalgrid/weld/ui"

// SetAccessibleName overrides the visible caption as the checkbox's accessible
// name. An empty name explicitly leaves the checkbox unnamed.
func (c *Checkbox) SetAccessibleName(name string) {
	c.accessibleName = new(name)
}

// Accessibility reports the checkbox's name and current action availability.
func (c *Checkbox) Accessibility() ui.Accessibility {
	name := c.label
	if c.cssPaint != nil {
		name = c.cssPaint.label.caption
	}
	if c.accessibleName != nil {
		name = *c.accessibleName
	}
	enabled := c.state != nil && !c.StateMetadata().Disabled
	return ui.Accessibility{
		Role:        ui.RoleCheckbox,
		Name:        name,
		Checked:     c.state.Checked(),
		Focusable:   enabled,
		Activatable: enabled,
	}
}
