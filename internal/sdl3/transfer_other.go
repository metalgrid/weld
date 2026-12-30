//go:build !linux || !amd64

package sdl3

func (s *Session) prepareTransfer() transferClient { return nil }
