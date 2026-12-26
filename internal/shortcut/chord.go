// Package shortcut parses and matches backend-independent logical key chords.
//
// A chord has zero or more modifiers, each followed by '+', and exactly one
// base key. The modifiers are Ctrl, Alt, Shift, and Super, in any input order
// and without duplicates. Base keys are Enter, Escape, Tab, Space, Backspace,
// Delete, Insert, Home, End, PageUp, PageDown, ArrowUp, ArrowDown, ArrowLeft,
// ArrowRight, F1 through F24, one ASCII digit, or one Unicode letter.
//
// Named tokens use ASCII case-insensitive spelling without aliases. Single
// letters use Unicode simple case folding, with the lowest letter code point
// in each fold group as the canonical spelling (uppercase for ASCII letters).
// There is no Unicode normalization or multi-code-point expansion. Input must
// be valid UTF-8, at most 32 bytes, with no whitespace or control characters.
// Formatting orders modifiers as Ctrl, Alt, Shift, Super.
//
// The package does not decide which syntactically valid chords can be bound or
// dispatched. Tab, printable keys, editor priority, repeat, AltGr, and lock
// handling are dispatcher concerns. Chords do not register global hotkeys.
package shortcut

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
)

// Modifiers is the mask of logical shortcut modifiers, independent of side.
type Modifiers uint8

const (
	Ctrl Modifiers = 1 << iota
	Alt
	Shift
	Super
)

const allModifiers = Ctrl | Alt | Shift | Super

var modifierNames = [...]struct {
	mask Modifiers
	name string
}{
	{Ctrl, "Ctrl"},
	{Alt, "Alt"},
	{Shift, "Shift"},
	{Super, "Super"},
}

// Chord is a comparable base key and exact modifier mask. Its zero value is
// invalid and never returned by a successful Parse.
type Chord struct {
	key  keyCode
	mods Modifiers
}

// Key codes store single letters and digits as runes and named keys above the
// Unicode range, so a Chord doesn't need to store or allocate a string.
type keyCode rune

const (
	firstNamedKey  keyCode = utf8.MaxRune + 1
	maxKeyNameSize         = len("ArrowRight")
	maxChordSize           = 32
)

var namedKeys = [...]string{
	"Enter", "Escape", "Tab", "Space", "Backspace", "Delete", "Insert", "Home", "End",
	"PageUp", "PageDown", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight",
	"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12",
	"F13", "F14", "F15", "F16", "F17", "F18", "F19", "F20", "F21", "F22", "F23", "F24",
}

var logicalNamedKeys = func() map[ui.Key]keyCode {
	keys := make(map[ui.Key]keyCode, len(namedKeys))
	for i, name := range namedKeys {
		keys[ui.Key(name)] = firstNamedKey + keyCode(i)
	}
	return keys
}()

// Parse validates a shortcut spelling and returns its canonical chord.
func Parse(value string) (Chord, error) {
	if len(value) > maxChordSize {
		return Chord{}, fmt.Errorf("shortcut: chord too long (maximum %d bytes)", maxChordSize)
	}
	if !utf8.ValidString(value) {
		return Chord{}, errors.New("shortcut: invalid UTF-8")
	}
	if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return Chord{}, errors.New("shortcut: whitespace or control character in chord")
	}

	var chord Chord
	for token := range strings.SplitSeq(value, "+") {
		if token == "" {
			return Chord{}, errors.New("shortcut: empty token")
		}
		if chord.key != 0 {
			return Chord{}, errors.New("shortcut: base key must be last")
		}
		if isASCII(token) {
			var mod Modifiers
			for _, candidate := range modifierNames {
				if strings.EqualFold(token, candidate.name) {
					mod = candidate.mask
					break
				}
			}
			if mod != 0 {
				if chord.mods&mod != 0 {
					return Chord{}, fmt.Errorf("shortcut: duplicate modifier %q", token)
				}
				chord.mods |= mod
				continue
			}
			for i, name := range namedKeys {
				if strings.EqualFold(token, name) {
					chord.key = firstNamedKey + keyCode(i)
					break
				}
			}
		}
		if chord.key == 0 {
			chord.key = singleKey(token)
		}
		if chord.key == 0 {
			return Chord{}, fmt.Errorf("shortcut: unknown key or modifier %q", token)
		}
	}
	if chord.key == 0 {
		return Chord{}, errors.New("shortcut: missing base key")
	}
	return chord, nil
}

// String returns the canonical shortcut spelling, or an empty string for the
// zero chord.
func (c Chord) String() string {
	if c.key == 0 {
		return ""
	}
	var result strings.Builder
	for _, mod := range modifierNames {
		if c.mods&mod.mask != 0 {
			result.WriteString(mod.name)
			result.WriteByte('+')
		}
	}
	if c.key >= firstNamedKey {
		result.WriteString(namedKeys[c.key-firstNamedKey])
	} else {
		result.WriteRune(rune(c.key))
	}
	return result.String()
}

// FromKey converts a normalized logical key and modifier mask into a lookup
// chord. Named keys use their exact canonical spelling; single letters are
// folded as in Parse. Unsupported keys or modifier bits return the zero chord.
// Callers compare chords directly so additional modifiers never match.
func FromKey(key ui.Key, mods Modifiers) Chord {
	if mods & ^allModifiers != 0 || len(key) > maxKeyNameSize {
		return Chord{}
	}
	code := singleKey(string(key))
	if code == 0 {
		code = logicalNamedKeys[key]
	}
	if code == 0 {
		return Chord{}
	}
	return Chord{key: code, mods: mods}
}

func isASCII(token string) bool {
	for i := range len(token) {
		if token[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func singleKey(token string) keyCode {
	if len(token) == 1 {
		b := token[0]
		switch {
		case 'a' <= b && b <= 'z':
			return keyCode(b - 'a' + 'A')
		case 'A' <= b && b <= 'Z', '0' <= b && b <= '9':
			return keyCode(b)
		}
		return 0
	}
	if len(token) > utf8.UTFMax {
		return 0
	}
	r, size := utf8.DecodeRuneInString(token)
	if size != len(token) || !unicode.IsLetter(r) {
		return 0
	}
	lowest := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		// A fold group may include a non-letter, which is not valid syntax.
		if next < lowest && unicode.IsLetter(next) {
			lowest = next
		}
	}
	return keyCode(lowest)
}
