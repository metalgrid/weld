package editor

// FocusRevision distinguishes a continuous focus from a later return to the
// same control. The router embeds it privately to keep it out of the UI API.
type FocusRevision uint64

func (r FocusRevision) focusRevision() FocusRevision { return r }

// Revision reports the current logical focus lifetime.
func Revision(router interface{ focusRevision() FocusRevision }) FocusRevision {
	return router.focusRevision()
}
