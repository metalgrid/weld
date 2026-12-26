package weld

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/shortcut"
)

// Command is a named action registered on one window.
type Command struct {
	ID       string      // A nonempty ID unique within the window's command registry.
	Label    string      // Human-readable label; it does not affect matching.
	Shortcut string      // A key chord, or empty to register without a binding.
	Execute  func()      // Required callback, called on the window thread.
	Enabled  func() bool // Optional predicate, evaluated on the window thread; nil means enabled.
}

// BindOption controls how a shortcut is registered. Only Override is valid.
type BindOption int

// Override allows a registration to replace a shortcut owned by another action.
const Override BindOption = 1

// ErrShortcutConflict reports that a shortcut is owned by another action.
var ErrShortcutConflict = errors.New("weld: shortcut conflict")

// ShortcutConflictError identifies the existing owner of a refused binding.
type ShortcutConflictError struct {
	Shortcut  string // Canonical spelling of the occupied shortcut.
	CommandID string // ID of the previous owner, or empty for an anonymous binding.
}

func (e *ShortcutConflictError) Error() string {
	if e.CommandID == "" {
		return fmt.Sprintf("weld: shortcut %q is already bound to an anonymous action", e.Shortcut)
	}
	return fmt.Sprintf("weld: shortcut %q is already bound to command %q", e.Shortcut, e.CommandID)
}

// Unwrap lets errors.Is match ErrShortcutConflict.
func (e *ShortcutConflictError) Unwrap() error { return ErrShortcutConflict }

// BindShortcut registers an anonymous action for a nonempty key chord. Execute
// must not be nil. An existing binding is unchanged unless Override is supplied.
// A conflict returns a *ShortcutConflictError. This method is synchronous and
// safe from any goroutine, including during build. It does not use Post's queue
// or call execute. A closed or zero window returns ErrWindowClosed.
func (w *Window) BindShortcut(shortcut string, execute func(), options ...BindOption) error {
	override, err := w.bindOverride(options)
	if err != nil {
		return err
	}
	return bindError(w.handle.BindShortcut(shortcut, execute, override))
}

// RegisterCommand adds or updates an action by ID. An empty Shortcut registers
// the command without a binding. A shortcut held by another action is left
// unchanged and causes a *ShortcutConflictError unless Override is supplied.
// This method is synchronous and safe from any goroutine, including during
// build. It does not use Post's queue or invoke command callbacks. A closed or
// zero window returns ErrWindowClosed.
func (w *Window) RegisterCommand(command Command, options ...BindOption) error {
	override, err := w.bindOverride(options)
	if err != nil {
		return err
	}
	return bindError(w.handle.RegisterCommand(shortcut.Command(command), override))
}

func (w *Window) bindOverride(options []BindOption) (bool, error) {
	if w.handle == nil {
		return false, ErrWindowClosed
	}
	for _, option := range options {
		if option != Override {
			// Check liveness even when validation prevents an attempt to bind.
			if !w.handle.AcceptsCommandRegistration() {
				return false, ErrWindowClosed
			}
			return false, fmt.Errorf("weld: unknown bind option %d", option)
		}
	}
	return len(options) != 0, nil
}

func bindError(err error) error {
	if conflict, ok := errors.AsType[*shortcut.Conflict](err); ok {
		return &ShortcutConflictError{Shortcut: conflict.Chord.String(), CommandID: conflict.PreviousID}
	}
	return err
}
