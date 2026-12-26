package sdl3

import "syscall"

func clipboardSymbols() (func(string) (uintptr, error), error) {
	// Use the pinned binding's lookup and process-lifetime handle.
	library, err := syscall.LoadLibrary("SDL3.dll")
	if err != nil {
		return nil, err
	}
	return func(symbol string) (uintptr, error) {
		return syscall.GetProcAddress(library, symbol)
	}, nil
}
