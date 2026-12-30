package sdl3

import (
	"errors"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/editor"
)

type clipboardAPI struct {
	isMainThread func() bool
	clearError   func() bool
	getError     func() *byte
	getText      func() *byte
	free         func(unsafe.Pointer)
	setText      func(string) bool
	loadErr      error
}

// Resolve the symbols at package initialization, like the pinned binding. In
// particular, do not repeat the local-first lookup after an application chdir.
var nativeClipboard = loadClipboardAPI()

func loadClipboardAPI() clipboardAPI {
	api := clipboardAPI{
		isMainThread: sdl.IsMainThread,
		clearError:   sdl.ClearError,
		free:         sdl.Free,
	}
	lookup, err := clipboardSymbols()
	if err != nil {
		api.loadErr = errors.New("sdl3: open SDL library for clipboard")
		return api
	}
	for _, binding := range []struct {
		name string
		fn   any
	}{
		// The pinned binding does not expose SetClipboardText. Its public
		// getter copies the entire SDL allocation before we can bound it.
		{"SDL_GetClipboardText", &api.getText},
		{"SDL_SetClipboardText", &api.setText},
		// Check whether the native error is empty without copying it.
		{"SDL_GetError", &api.getError},
	} {
		address, err := lookup(binding.name)
		if err != nil {
			api.loadErr = errors.New("sdl3: resolve clipboard function " + binding.name)
			return api
		}
		purego.RegisterFunc(binding.fn, address)
	}
	return api
}

// ReadClipboard returns the clipboard text, or an empty string if no text is
// available. Call on the locked SDL main thread with an open Platform.
func (p *Platform) ReadClipboard() (string, error) {
	if p.session != nil && p.session.transfer != nil {
		if err := p.checkClipboard(&nativeClipboard); err != nil {
			return "", err
		}
		return p.session.transfer.ReadClipboard()
	}
	return p.readClipboard(&nativeClipboard)
}

func (p *Platform) readClipboard(api *clipboardAPI) (string, error) {
	if err := p.checkClipboard(api); err != nil {
		return "", err
	}
	// SDL's error is sticky and thread-local. Empty text can be returned
	// with or without a new error, so clear the previous one before reading.
	api.clearError()
	text := api.getText()
	if text == nil {
		return "", errors.New("sdl3: read clipboard text failed")
	}
	defer api.free(unsafe.Pointer(text))

	// SDL guarantees NUL termination. Check byte-by-byte so we never read
	// past a shorter allocation or make an oversized Go string.
	for n := range editor.ClipboardLimit + 1 {
		if *(*byte)(unsafe.Add(unsafe.Pointer(text), n)) == 0 {
			if n == 0 {
				if nativeError := api.getError(); nativeError != nil && *nativeError != 0 {
					return "", errors.New("sdl3: read clipboard text failed")
				}
			}
			return string(unsafe.Slice(text, n)), nil
		}
	}
	return "", errors.New("sdl3: clipboard text exceeds byte limit")
}

// WriteClipboard replaces the clipboard text. Empty text clears it. Call on
// the locked SDL main thread with an open Platform.
func (p *Platform) WriteClipboard(text string) error {
	if p.session != nil && p.session.transfer != nil {
		if err := p.checkClipboard(&nativeClipboard); err != nil {
			return err
		}
		return p.session.transfer.WriteClipboard(text)
	}
	return p.writeClipboard(&nativeClipboard, text)
}

func (p *Platform) writeClipboard(api *clipboardAPI, text string) error {
	if err := p.checkClipboard(api); err != nil {
		return err
	}
	if len(text) > editor.ClipboardLimit {
		return errors.New("sdl3: clipboard text exceeds byte limit")
	}
	if strings.ContainsRune(text, '\x00') {
		return errors.New("sdl3: clipboard text contains NUL")
	}
	if !api.setText(text) {
		return errors.New("sdl3: write clipboard text failed")
	}
	return nil
}

func (p *Platform) checkClipboard(api *clipboardAPI) error {
	if !api.isMainThread() {
		return errors.New("sdl3: clipboard requires the SDL main thread")
	}
	if p.window == nil {
		return errors.New("sdl3: Platform is closed")
	}
	return api.loadErr
}
