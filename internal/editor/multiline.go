package editor

// Multiline marks a control whose navigation depends on current line geometry.
type Multiline struct{ cancelStale func() bool }

// BindComposition connects the document revision check to native input synchronization.
func BindComposition(m *Multiline, cancel func() bool) { m.cancelStale = cancel }

// CancelStale reports whether the application moved an active composition target.
func CancelStale(m *Multiline) bool { return m != nil && m.cancelStale != nil && m.cancelStale() }

func (m *Multiline) multiline() *Multiline { return m }

// Lines forwards the marker through transparent element wrappers.
func Lines(element any) *Multiline {
	if provider, ok := element.(interface{ multiline() *Multiline }); ok {
		return provider.multiline()
	}
	return nil
}
