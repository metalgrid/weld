package editor

// Multiline marks a control whose navigation depends on current line geometry.
type Multiline struct{}

func (m *Multiline) multiline() *Multiline { return m }

// Lines forwards the marker through transparent element wrappers.
func Lines(element any) *Multiline {
	if provider, ok := element.(interface{ multiline() *Multiline }); ok {
		return provider.multiline()
	}
	return nil
}
