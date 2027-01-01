package animationplay

// Marker accompanies a command through copies and clipping without adding a
// public field or method to image commands.
type Marker[T any] struct{ playback *Playback[T] }

func (m *Marker[T]) animationMarker() *Marker[T] { return m }

type command[T any] interface{ animationMarker() *Marker[T] }

// Mark associates an image command with its widget's playback.
func Mark[T any](c command[T], p *Playback[T]) { c.animationMarker().playback = p }

// Take detaches the marker on the window's final copy of a command.
func Take[T any](c command[T]) *Playback[T] {
	m := c.animationMarker()
	p := m.playback
	m.playback = nil
	return p
}
