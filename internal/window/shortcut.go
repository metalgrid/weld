package window

import (
	"unicode/utf8"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
)

type shortcutKey struct {
	chord     shortcut.Chord
	repeat    bool
	printable bool
}

func nativeShortcut(result sdl3.EventResult) shortcutKey {
	if result.Event.Type != ui.EventKeyDown || result.SuppressKeyboard {
		return shortcutKey{}
	}
	const known = sdl.KeymodCtrl | sdl.KeymodAlt | sdl.KeymodShift | sdl.KeymodGui | sdl.KeymodCaps | sdl.KeymodNum | sdl.KeymodScroll
	modifiers := result.Modifiers
	if modifiers & ^known != 0 {
		// AltGr and level five select another character, not a command.
		return shortcutKey{}
	}
	var mods shortcut.Modifiers
	if modifiers&sdl.KeymodCtrl != 0 {
		mods |= shortcut.Ctrl
	}
	if modifiers&sdl.KeymodAlt != 0 {
		mods |= shortcut.Alt
	}
	if modifiers&sdl.KeymodShift != 0 {
		mods |= shortcut.Shift
	}
	if modifiers&sdl.KeymodGui != 0 {
		mods |= shortcut.Super
	}
	key := result.Event.Key
	return shortcutKey{
		chord:  shortcut.FromKey(key, mods),
		repeat: result.Repeat,
		// Shift and Alt can produce text on some layouts. Ctrl and Super
		// are command modifiers here; layout selectors were rejected above.
		printable: mods&(shortcut.Ctrl|shortcut.Super) == 0 && (key == "Space" || utf8.RuneCountInString(string(key)) == 1),
	}
}

func (w *window) suppressShortcutRepeat(key shortcutKey, name ui.Key) bool {
	if !key.repeat || w.preeditOwner != "" || (name != "Enter" && name != "Escape") {
		return false
	}
	// Controls still receive their first press, but a bound activation
	// key must not keep clicking buttons or opening menus on repeat.
	_, bound := w.commands.Lookup(key.chord)
	return bound
}

func (w *window) shortcutFallback(key shortcutKey) shortcut.Chord {
	if key.repeat || key.chord == (shortcut.Chord{}) || w.preeditOwner != "" {
		return shortcut.Chord{}
	}
	if key.printable {
		// Use the original focus, not a focus the handler may move to while
		// processing this key. An unbound printable press needs no query.
		if _, bound := w.commands.Lookup(key.chord); !bound || w.router.TextInput().Mode != ui.TextInputNone {
			return shortcut.Chord{}
		}
	}
	return key.chord
}

func (w *window) executeShortcut(chord shortcut.Chord) {
	if chord == (shortcut.Chord{}) || w.preeditOwner != "" {
		return
	}
	command, current, bound := w.commands.LookupCurrent(chord)
	if !bound {
		return
	}
	if command.Enabled != nil && (!w.mailbox.Claim() || !command.Enabled()) {
		return
	}
	// Enabled may have replaced this registration or requested close.
	// Claim execution separately and never hold locks in user code.
	if !w.mailbox.Claim() || !current() {
		return
	}
	command.Execute()
	w.invalidate()
}
