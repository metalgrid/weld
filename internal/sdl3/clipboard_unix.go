//go:build !windows

package sdl3

import (
	"runtime"

	"github.com/ebitengine/purego"
)

func clipboardSymbols() (func(string) (uintptr, error), error) {
	name := "libSDL3.so.0"
	if runtime.GOOS == "darwin" {
		name = "libSDL3.dylib"
	}
	// Use the pinned binding's local-first lookup. Keep the handle for the
	// lifetime of the process, just as the binding does for its functions.
	library, err := purego.Dlopen("./"+name, purego.RTLD_LAZY)
	if err != nil {
		library, err = purego.Dlopen(name, purego.RTLD_LAZY)
		if err != nil {
			return nil, err
		}
	}
	return func(symbol string) (uintptr, error) {
		return purego.Dlsym(library, symbol)
	}, nil
}
