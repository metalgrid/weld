package weld

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/internal/window"
	"github.com/metalgrid/weld/ui"
)

// Command is a named action registered in a shortcut scope.
type Command struct {
	ID       string      // A nonempty ID unique within the scope.
	Label    string      // Human-readable label; it does not affect matching.
	Shortcut string      // A key chord, or empty to register without a binding.
	Execute  func()      // Required callback, called on the UI thread.
	Enabled  func() bool // Optional predicate, evaluated on the UI thread; nil means enabled.
}

// ShortcutSet is a handle to one window, focus, or application shortcut scope.
// Its methods are synchronous, safe from any goroutine, and do not invoke
// command callbacks. The zero value and sets whose window or application has
// closed return ErrWindowClosed from mutation methods.
type ShortcutSet struct {
	window  *window.Handle
	app     *window.Application
	focusID ui.ID
	focused bool
}

// Shortcuts returns the window-wide shortcut scope.
func (w *Window) Shortcuts() ShortcutSet { return ShortcutSet{window: w.handle} }

// ShortcutsFor returns the window's shortcut scope for the given focus ID.
// The ID need not be mounted when registering. An empty ID is invalid and
// does not select the window-wide scope.
func (w *Window) ShortcutsFor(id ui.ID) ShortcutSet {
	return ShortcutSet{window: w.handle, focusID: id, focused: true}
}

// Shortcuts returns the application-wide shortcut scope.
func (app *Application) Shortcuts() ShortcutSet { return ShortcutSet{app: app.handle} }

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

// Error describes the occupied shortcut and its previous owner.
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
	return w.Shortcuts().BindShortcut(shortcut, execute, options...)
}

// RegisterCommand adds or updates an action by ID. An empty Shortcut registers
// the command without a binding. A shortcut held by another action is left
// unchanged and causes a *ShortcutConflictError unless Override is supplied.
// This method is synchronous and safe from any goroutine, including during
// build. It does not use Post's queue or invoke command callbacks. A closed or
// zero window returns ErrWindowClosed.
func (w *Window) RegisterCommand(command Command, options ...BindOption) error {
	return w.Shortcuts().RegisterCommand(command, options...)
}

// BindShortcut registers an anonymous action for a nonempty key chord.
// Execute must not be nil. An existing binding in this scope is unchanged
// unless Override is supplied; a conflict returns a *ShortcutConflictError.
func (s ShortcutSet) BindShortcut(chord string, execute func(), options ...BindOption) error {
	return s.bind(options, func(r *shortcut.Registry) error {
		return r.Bind(chord, execute, len(options) != 0)
	})
}

// RegisterCommand adds or updates an action by ID in this scope. An empty
// Shortcut registers the command without a binding. A shortcut held by another
// action in this scope causes a *ShortcutConflictError unless Override is supplied.
func (s ShortcutSet) RegisterCommand(command Command, options ...BindOption) error {
	return s.bind(options, func(r *shortcut.Registry) error {
		return r.Register(shortcut.Command(command), len(options) != 0)
	})
}

// UnbindShortcut removes the binding for a valid, nonempty chord in this scope
// without removing its named command, if any. An absent binding is not an error.
func (s ShortcutSet) UnbindShortcut(chord string) error {
	return s.mutate(false, func(r *shortcut.Registry) error {
		parsed, err := shortcut.Parse(chord)
		if err != nil {
			return err
		}
		if r != nil {
			r.Unbind(parsed)
		}
		return nil
	})
}

// RemoveCommand removes a named command and its binding in this scope. The ID
// must not be empty. An absent command is not an error.
func (s ShortcutSet) RemoveCommand(id string) error {
	return s.mutate(false, func(r *shortcut.Registry) error {
		if id == "" {
			return errors.New("weld: missing command ID")
		}
		if r != nil {
			r.Remove(id)
		}
		return nil
	})
}

// CommandShortcut returns the canonical chord and true for a named command in
// this scope. A known unbound command returns an empty chord and true. An
// unknown command or an invalid or closed scope returns an empty chord and false.
func (s ShortcutSet) CommandShortcut(id string) (string, bool) {
	var registry *shortcut.Registry
	if s.app != nil {
		registry = s.app.ShortcutRegistry()
	} else if s.window != nil && (!s.focused || s.focusID != "") {
		registry = s.window.ShortcutRegistry(s.focusID)
	}
	if registry == nil {
		return "", false
	}
	command, found := registry.LookupID(id)
	return command.Shortcut, found
}

func (s ShortcutSet) bind(options []BindOption, mutate func(*shortcut.Registry) error) error {
	for _, option := range options {
		if option != Override {
			// Report a closed or invalid scope before the option error without
			// creating a registry for a registration that cannot succeed.
			return s.mutate(false, func(*shortcut.Registry) error {
				return fmt.Errorf("weld: unknown bind option %d", option)
			})
		}
	}
	return bindError(s.mutate(true, mutate))
}

func (s ShortcutSet) mutate(create bool, mutate func(*shortcut.Registry) error) error {
	if s.app != nil {
		if registry := s.app.ShortcutRegistry(); registry != nil {
			return mutate(registry)
		}
	}
	if s.window != nil {
		if s.focused && s.focusID == "" {
			if !s.window.AcceptsCommandRegistration() {
				return ErrWindowClosed
			}
			return errors.New("weld: missing focus ID")
		}
		return s.window.MutateShortcuts(s.focusID, create, mutate)
	}
	return ErrWindowClosed
}

func bindError(err error) error {
	if conflict, ok := errors.AsType[*shortcut.Conflict](err); ok {
		return &ShortcutConflictError{Shortcut: conflict.Chord.String(), CommandID: conflict.PreviousID}
	}
	return err
}
