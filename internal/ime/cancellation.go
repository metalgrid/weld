// Package ime reports local composition cancellation during event dispatch.
package ime

// Cancellation records only the owner ID, never the composition text.
// The router and event context embed it through a private alias.
type Cancellation struct{ owner string }

func (c *Cancellation) cancellation() *Cancellation { return c }

type reporter interface{ cancellation() *Cancellation }

// Cancel records that an editor actually discarded a composition.
func Cancel(context reporter, owner string) {
	context.cancellation().owner = owner
}

// Canceled checks the result of the most recent routed event.
func Canceled(router reporter, owner string) bool {
	return owner != "" && router.cancellation().owner == owner
}
