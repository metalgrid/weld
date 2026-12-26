package ui

// AccessibilityRole identifies the kind of leaf exposed by an element.
// The zero role means the element does not expose accessibility metadata.
type AccessibilityRole uint8

const (
	// RoleButton identifies a button. Value 1 is reserved for the internal group role.
	RoleButton AccessibilityRole = iota + 2
	// RoleCheckbox identifies a checkbox.
	RoleCheckbox
	// RoleSwitch identifies a switch.
	RoleSwitch
	// RoleTextField identifies an editable text field.
	RoleTextField
	// RolePasswordField identifies an editable password field.
	RolePasswordField
	// RoleLabel identifies a noninteractive label with an explicit name.
	RoleLabel
)

// Accessibility is an element's current accessibility metadata. Its zero
// value represents no metadata.
type Accessibility struct {
	Role        AccessibilityRole
	Name        string
	Checked     bool // Only meaningful for checkboxes and switches.
	Focusable   bool // The element offers focus in its current state.
	Activatable bool // The element offers activation in its current state.
}

// AccessibilityProvider optionally exposes leaf metadata without changing
// Element. Implementations report their current state, including local
// disablement. Editors must use only an explicitly assigned accessible name,
// never their contents, placeholder, preedit, masked display text, or ID.
// Labels must have an explicit name and cannot advertise focus, activation,
// or a checked state. Return zero metadata to omit a label.
type AccessibilityProvider interface {
	Accessibility() Accessibility
}

// Accessibility forwards the wrapped element's metadata without adding a leaf.
func (s *Spaced) Accessibility() Accessibility {
	if s != nil {
		if provider, ok := s.element.(AccessibilityProvider); ok {
			return provider.Accessibility()
		}
	}
	return Accessibility{}
}
