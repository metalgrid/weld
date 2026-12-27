package shortcut

import (
	"errors"
	"fmt"
	"sync"
)

// Command is a named action, or an anonymous action when returned from a chord
// lookup with an empty ID. Shortcut is the canonical active chord, or empty
// when unbound. The caller decides when to check Enabled and invoke Execute.
type Command struct {
	ID       string
	Label    string
	Shortcut string
	Execute  func()
	Enabled  func() bool
}

// Conflict reports a binding rejected because another owner already has the
// chord. An empty ID denotes an anonymous binding.
type Conflict struct {
	Chord      Chord
	PreviousID string
	NewID      string
}

func (c *Conflict) Error() string {
	return fmt.Sprintf("shortcut: chord %q is already bound to %q; cannot bind to %q without override", c.Chord, c.PreviousID, c.NewID)
}

// Registry owns the commands and bindings in one scope. Its zero value is
// empty and ready to use. It is safe for concurrent use but must not be copied
// after first use. It never invokes command callbacks.
type Registry struct {
	mu      sync.RWMutex
	byID    map[string]*registration
	byChord map[Chord]*registration
}

type registration struct {
	command Command
	chord   Chord
}

var errMissingExecute = errors.New("shortcut: missing execute callback")

// Register adds or replaces a named command. It requires a nonempty ID and
// Execute callback; an empty Shortcut registers an unbound command. Taking a
// chord from another owner requires override. A failed registration changes
// neither the named command nor any binding.
func (r *Registry) Register(command Command, override bool) error {
	var errs []error
	if command.ID == "" {
		errs = append(errs, errors.New("shortcut: missing command ID"))
	}
	if command.Execute == nil {
		errs = append(errs, errMissingExecute)
	}
	var chord Chord
	if command.Shortcut != "" {
		var err error
		chord, err = Parse(command.Shortcut)
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) != 0 {
		return errors.Join(errs...)
	}

	command.Shortcut = chord.String()
	return r.replace(command, chord, override)
}

// Bind installs an anonymous action at a valid, nonempty shortcut. It requires
// an Execute callback. Taking a chord from any other action, named or anonymous,
// requires override. A failed bind preserves the previous binding.
func (r *Registry) Bind(shortcut string, execute func(), override bool) error {
	chord, err := Parse(shortcut)
	if execute == nil {
		err = errors.Join(err, errMissingExecute)
	}
	if err != nil {
		return err
	}
	return r.replace(Command{Shortcut: chord.String(), Execute: execute}, chord, override)
}

func (r *Registry) replace(command Command, chord Chord, override bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := command.ID
	if previous := r.byChord[chord]; previous != nil && (id == "" || previous.command.ID != id) {
		if !override {
			return &Conflict{Chord: chord, PreviousID: previous.command.ID, NewID: id}
		}
		r.unbindLocked(chord)
	}

	entry := &registration{command: command, chord: chord}
	if id != "" {
		if previous := r.byID[id]; previous != nil {
			delete(r.byChord, previous.chord)
		}
		if r.byID == nil {
			r.byID = make(map[string]*registration)
		}
		r.byID[id] = entry
	}
	if chord != (Chord{}) {
		if r.byChord == nil {
			r.byChord = make(map[Chord]*registration)
		}
		r.byChord[chord] = entry
	}
	return nil
}

// Unbind removes the current binding without removing its named command, if
// any. A displaced binding is not restored.
func (r *Registry) Unbind(chord Chord) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unbindLocked(chord)
}

func (r *Registry) unbindLocked(chord Chord) bool {
	entry := r.byChord[chord]
	if entry == nil {
		return false
	}
	delete(r.byChord, chord)
	entry.chord = Chord{}
	entry.command.Shortcut = ""
	return true
}

// Remove removes a named command and its active binding, if present.
func (r *Registry) Remove(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry := r.byID[id]
	if entry == nil {
		return false
	}
	delete(r.byChord, entry.chord)
	delete(r.byID, id)
	return true
}

// Empty reports whether the scope holds neither named commands nor active bindings.
func (r *Registry) Empty() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.byID) == 0 && len(r.byChord) == 0
}

// Lookup returns the currently bound command without evaluating Enabled.
func (r *Registry) Lookup(chord Chord) (Command, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if entry := r.byChord[chord]; entry != nil {
		return entry.command, true
	}
	return Command{}, false
}

// LookupCurrent returns the bound command and a function that checks whether
// that exact registration still owns the chord. Call the check after Enabled
// to detect changes it made before calling Execute. The check is not a lease:
// concurrent changes can still occur after it returns. A miss returns a zero
// Command, a nil check, and false.
func (r *Registry) LookupCurrent(chord Chord) (Command, func() bool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry := r.byChord[chord]
	if entry == nil {
		return Command{}, nil, false
	}
	return entry.command, func() bool {
		r.mu.RLock()
		defer r.mu.RUnlock()
		return r.byChord[chord] == entry
	}, true
}

// LookupID returns a named command whether or not it has an active binding.
func (r *Registry) LookupID(id string) (Command, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if entry := r.byID[id]; entry != nil {
		return entry.command, true
	}
	return Command{}, false
}
