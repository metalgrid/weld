package sdl3

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/fontasset"
	"github.com/metalgrid/weld/ui"
)

// A registry belongs to one window. Equal input files share one canonical
// handle so native cache keys only need a pointer, not a digest or an alias.
type fontRegistry map[string]ui.Font

func snapshotFonts(input map[string]ui.Font, budget int64) (fontRegistry, error) {
	if budget < 0 {
		return nil, errors.New("sdl3: negative font byte limit")
	}
	if len(input) == 0 {
		return nil, nil
	}
	remaining := cmp.Or(budget, 64<<20)
	out := make(fontRegistry, len(input))
	unique := make(map[[32]byte]ui.Font)
	for name, face := range input {
		if !utf8.ValidString(name) || strings.TrimSpace(name) == "" || strings.ContainsAny(name, ":/\\\x00") || newFontSource(name).embeddedData() != nil {
			return nil, fmt.Errorf("sdl3: invalid or reserved font name %q", name)
		}
		data := fontasset.Resolve(face)
		if data == nil {
			return nil, fmt.Errorf("sdl3: invalid font %q", name)
		}
		canonical, ok := unique[data.ID]
		if !ok {
			remaining -= int64(len(data.Bytes))
			if remaining < 0 {
				return nil, errors.New("sdl3: registered fonts exceed the window font byte limit")
			}
			canonical = face
			unique[data.ID] = face
		}
		out[strings.Clone(name)] = canonical
	}
	return out, nil
}

func (fonts fontRegistry) resolve(name string) (fontSource, ui.Font, bool) {
	source := newFontSource(name)
	if source.embeddedData() != nil {
		return source, ui.Font{}, true
	}
	face, ok := fonts[name]
	return "", face, ok
}

func (s fontSource) bytes(face ui.Font) []byte {
	if face != (ui.Font{}) {
		return fontasset.Resolve(face).Bytes
	}
	return s.embeddedData()
}
