package sdl3

import (
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

type appIdentity struct {
	previous   string
	overridden bool
}

// newAppIdentity requires exclusive ownership of SDL before video initialization.
func newAppIdentity(id string) (appIdentity, error) {
	if id == "" {
		return appIdentity{}, nil
	}
	previous := sdl.GetHint(sdl.HintAppID)
	if !sdl.SetHintWithPriority(sdl.HintAppID, id, sdl.HintOverride) {
		return appIdentity{}, fmt.Errorf("sdl3: set app ID hint: %s", sdl.GetError())
	}
	return appIdentity{previous: previous, overridden: true}, nil
}

// restore must run after SDL_Quit clears in-memory hints but before the
// session releases ownership. Leave an already restored environment default alone.
func (a appIdentity) restore() error {
	if a.overridden && sdl.GetHint(sdl.HintAppID) != a.previous &&
		!sdl.SetHintWithPriority(sdl.HintAppID, a.previous, sdl.HintOverride) {
		return fmt.Errorf("sdl3: restore app ID hint: %s", sdl.GetError())
	}
	return nil
}
