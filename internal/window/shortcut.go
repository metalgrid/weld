package window

import (
	"unicode/utf8"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/editor"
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
		// Layout selectors reject the chord but do not start a new press.
		return shortcutKey{repeat: result.Repeat}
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

type activationKeys struct{ enter, escape, space bool }

func (w *window) suppressShortcutRepeat(key shortcutKey, event ui.Event, focused ui.ID) bool {
	var held *bool
	switch event.Key {
	case "Space", " ":
		// Only suppress Space across a layer change. Repeats within an editor remain valid.
		if event.Type == ui.EventKeyUp || event.Type == ui.EventKeyDown && !key.repeat {
			w.heldActivation.space = false
		}
		return event.Type == ui.EventKeyDown && key.repeat && w.heldActivation.space
	case "Enter":
		held = &w.heldActivation.enter
	case "Escape":
		held = &w.heldActivation.escape
	default:
		return false
	}
	if event.Type == ui.EventKeyUp {
		*held = false
		return false
	}
	if event.Type != ui.EventKeyDown {
		return false
	}
	// The initial press can close a menu and move focus out of the scope
	// that owned the binding. Keep suppression until a fresh press.
	if !key.repeat {
		*held = w.modal() || w.shortcutRegistry(key.chord, focused) != nil
		return false
	}
	return w.preeditOwner == "" && (*held || w.shortcutRegistry(key.chord, focused) != nil)
}

func (w *window) shortcutFallback(key shortcutKey) shortcut.Chord {
	if key.repeat || key.chord == (shortcut.Chord{}) || w.preeditOwner != "" {
		return shortcut.Chord{}
	}
	// Protect text input before dispatch, but resolve bindings only after
	// the focused control has had its chance to handle the key.
	if key.printable && w.router.TextInput().Mode != ui.TextInputNone {
		return shortcut.Chord{}
	}
	return key.chord
}

// shortcutRegistry selects the first bound scope without evaluating Enabled.
// A focused scope belongs only to the original control, not its ancestors.
func (w *window) shortcutRegistry(chord shortcut.Chord, focused ui.ID) *shortcut.Registry {
	var control *shortcut.Registry
	if focused != "" && w.targetEligible(focused) {
		control = w.focusedCommands(focused)
	}
	scopes := [...]*shortcut.Registry{control, &w.commands, w.appCommands}
	for i, registry := range scopes {
		if i > 0 && w.modal() {
			break
		}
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
		layerRevision := w.layerRevision()
		before := editor.Revision(&w.router)
		eligible := w.targetEligible(focused)
		if !command.Enabled() || !w.mailbox.Claim() {
			return nil
		}
		if err := w.reconcileInput(); err != nil {
			return err
		}
		// Enabled may change focus or eligibility, or install a higher-priority
		// binding. This press may not retry dispatch with a different winner.
		if w.layerRevision() != layerRevision || editor.Revision(&w.router) != before || w.preeditOwner != "" || !w.targetEligible(target) || w.targetEligible(focused) != eligible {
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
