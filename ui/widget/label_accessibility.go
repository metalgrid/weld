package widget

import "github.com/metalgrid/weld/ui"

// SetAccessibleName opts the label into accessibility with an explicit name.
// An empty name omits the label. SetText never changes the accessible name.
func (l *Label) SetAccessibleName(name string) {
	l.accessibleName = name
}

// Accessibility reports only an explicitly named, noninteractive label.
func (l *Label) Accessibility() ui.Accessibility {
	if l.accessibleName == "" {
		return ui.Accessibility{}
	}
	return ui.Accessibility{Role: ui.RoleLabel, Name: l.accessibleName}
}

func (l *Label) reportAccessibilityBounds(context *ui.PaintContext) {
	insets := l.style.layoutInsets()
	context.ReportAccessibilityBounds(l.id, ui.Rect{
		Width:  l.size.Width - insets.Horizontal(),
		Height: l.size.Height - insets.Vertical(),
	})
}
