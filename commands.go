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
	registry, err := s.bindingRegistry(options)
	if err != nil {
		return err
	}
	return bindError(registry.Bind(chord, execute, len(options) != 0))
}

// RegisterCommand adds or updates an action by ID in this scope. An empty
// Shortcut registers the command without a binding. A shortcut held by another
// action in this scope causes a *ShortcutConflictError unless Override is supplied.
func (s ShortcutSet) RegisterCommand(command Command, options ...BindOption) error {
	registry, err := s.bindingRegistry(options)
	if err != nil {
		return err
	}
	return bindError(registry.Register(shortcut.Command(command), len(options) != 0))
}

// UnbindShortcut removes the binding for a valid, nonempty chord in this scope
// without removing its named command, if any. An absent binding is not an error.
func (s ShortcutSet) UnbindShortcut(chord string) error {
	registry, err := s.registry(false)
	if err != nil {
		return err
	}
	parsed, err := shortcut.Parse(chord)
	if err != nil {
		return err
	}
	if registry != nil {
		registry.Unbind(parsed)
	}
	return nil
}

// RemoveCommand removes a named command and its binding in this scope. The ID
// must not be empty. An absent command is not an error.
func (s ShortcutSet) RemoveCommand(id string) error {
	registry, err := s.registry(false)
	if err != nil {
		return err
	}
	if id == "" {
		return errors.New("weld: missing command ID")
	}
	if registry != nil {
		registry.Remove(id)
	}
	return nil
}

// CommandShortcut returns the canonical chord and true for a named command in
// this scope. A known unbound command returns an empty chord and true. An
// unknown command or an invalid or closed scope returns an empty chord and false.
func (s ShortcutSet) CommandShortcut(id string) (string, bool) {
	registry, _ := s.registry(false)
	if registry == nil {
		return "", false
	}
	command, found := registry.LookupID(id)
	return command.Shortcut, found
}

func (s ShortcutSet) bindingRegistry(options []BindOption) (*shortcut.Registry, error) {
	for _, option := range options {
		if option != Override {
			// Report a closed or invalid scope before the option error, without
			// creating a focus registry for a registration that will fail.
			if _, err := s.registry(false); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("weld: unknown bind option %d", option)
		}
	}
	return s.registry(true)
}

func (s ShortcutSet) registry(create bool) (*shortcut.Registry, error) {
	if s.app != nil {
		if registry := s.app.ShortcutRegistry(); registry != nil {
			return registry, nil
		}
	}
	if s.window != nil {
		if s.focused && s.focusID == "" {
			if !s.window.AcceptsCommandRegistration() {
				return nil, ErrWindowClosed
			}
			return nil, errors.New("weld: missing focus ID")
		}
		if registry := s.window.ShortcutRegistry(s.focusID, create); registry != nil {
			return registry, nil
		}
		// A live window with no registry for this ID has an empty scope.
		if !create && s.window.AcceptsCommandRegistration() {
			return nil, nil
		}
	}
	return nil, ErrWindowClosed
}

func bindError(err error) error {
	if conflict, ok := errors.AsType[*shortcut.Conflict](err); ok {
		return &ShortcutConflictError{Shortcut: conflict.Chord.String(), CommandID: conflict.PreviousID}
	}
	return err
}
