// Package mount lets the window replace a validated router without exposing
// registration changes to applications or importing ui.
package mount

// Transfer is a method expression. It does not retain either tree.
type Transfer[R any, K ~string] func(current, next *R) []K

func (t Transfer[R, K]) transfer() Transfer[R, K] { return t }

// Replace installs the new registrations and returns the retired IDs.
func Replace[R any, K ~string, P interface {
	*R
	transfer() Transfer[R, K]
}](current P, next *R) []K {
	return current.transfer()(current, next)
}
