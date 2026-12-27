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

func (w *window) suppressShortcutRepeat(key shortcutKey, name ui.Key, focused ui.ID) bool {
	if !key.repeat || w.preeditOwner != "" || (name != "Enter" && name != "Escape") {
		return false
	}
	// Controls still receive their first press, but a bound activation
	// key must not keep clicking buttons or opening menus on repeat.
	return w.shortcutRegistry(key.chord, focused) != nil
}

func (w *window) shortcutFallback(key shortcutKey, focused ui.ID) shortcut.Chord {
	if key.repeat || key.chord == (shortcut.Chord{}) || w.preeditOwner != "" {
		return shortcut.Chord{}
	}
	if key.printable {
		// Use the original focus, not a focus the handler may move to while
		// processing this key. An unbound printable press needs no query.
		if w.shortcutRegistry(key.chord, focused) == nil || w.router.TextInput().Mode != ui.TextInputNone {
			return shortcut.Chord{}
		}
	}
	return key.chord
}

// shortcutRegistry selects the first bound scope without evaluating Enabled.
// A focused scope belongs only to the original control, not its ancestors.
func (w *window) shortcutRegistry(chord shortcut.Chord, focused ui.ID) *shortcut.Registry {
	var control *shortcut.Registry
	if focused != "" && w.targetEligible(focused) {
		control = w.focusedCommands(focused, false)
	}
	for _, registry := range [...]*shortcut.Registry{control, &w.commands, w.appCommands} {
		if registry != nil {
			if _, bound := registry.Lookup(chord); bound {
				return registry
			}
		}
	}
	return nil
}

func (w *window) executeShortcut(chord shortcut.Chord, focused, target ui.ID) error {
	if chord == (shortcut.Chord{}) || w.preeditOwner != "" || !w.targetEligible(target) || !w.mailbox.Claim() {
		return nil
	}
	registry := w.shortcutRegistry(chord, focused)
	if registry == nil {
		return nil
	}
	command, current, bound := registry.LookupCurrent(chord)
	if !bound {
		return nil
	}
	if command.Enabled != nil {
		before := w.router.Focused()
		eligible := w.targetEligible(focused)
		if !command.Enabled() || !w.mailbox.Claim() {
			return nil
		}
		if err := w.reconcileInput(); err != nil {
			return err
		}
		// Enabled may change focus or eligibility, or install a higher-priority
		// binding. This press may not retry dispatch with a different winner.
		if w.router.Focused() != before || w.preeditOwner != "" || !w.targetEligible(target) || w.targetEligible(focused) != eligible {
			return nil
		}
	}
	// Claim execution separately and never hold locks in user code.
	if !w.mailbox.Claim() || w.shortcutRegistry(chord, focused) != registry || !current() {
		return nil
	}
	command.Execute()
	w.invalidate()
	return nil
}
