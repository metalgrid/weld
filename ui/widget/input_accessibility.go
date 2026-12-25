package widget

import "github.com/metalgrid/weld/ui"

// SetAccessibleName sets the editor's accessible name. Editors are unnamed
// unless explicitly named, and an empty name leaves the editor unnamed.
func (b *textBox) SetAccessibleName(name string) {
	b.accessibleName = name
}

// Accessibility reports text-field metadata without exposing editor contents.
func (b *InputBox) Accessibility() ui.Accessibility {
	return b.accessibility(ui.RoleTextField)
}

// Accessibility reports password-field metadata without exposing editor contents.
func (b *PasswordBox) Accessibility() ui.Accessibility {
	return b.accessibility(ui.RolePasswordField)
}

func (b *textBox) accessibility(role ui.AccessibilityRole) ui.Accessibility {
	return ui.Accessibility{
		Role:      role,
		Name:      b.accessibleName,
		Focusable: b.state != nil && !b.StateMetadata().Disabled,
	}
}
