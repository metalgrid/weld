package shortcut

import "errors"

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

// Conflict reports that a successful bind displaced another owner in this
// registry. An empty ID denotes an anonymous binding. Callers may report the
// conflict after the registry has committed the new binding.
type Conflict struct {
	Chord      Chord
	PreviousID string
	NewID      string
}

// Registry owns the commands and bindings in one scope. Its zero value is
// empty and ready to use. It is UI-thread owned, not safe for concurrent use,
// and must not be copied after first use. It never invokes command callbacks.
type Registry struct {
	byID    map[string]*registration
	byChord map[Chord]*registration
}

type registration struct {
	command Command
	chord   Chord
}

var errMissingExecute = errors.New("shortcut: missing execute callback")

// Register adds or replaces a named command. It requires a nonempty ID and
// Execute callback; an empty Shortcut registers an unbound command. Invalid
// input does not change the registry. A bind displaces any other chord owner.
func (r *Registry) Register(command Command) (*Conflict, error) {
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
		return nil, errors.Join(errs...)
	}

	// Detach the old binding before attaching the new one. Reusing the same
	// chord for this command does not count as displacing another owner.
	r.Remove(command.ID)
	command.Shortcut = chord.String()
	entry := &registration{command: command, chord: chord}
	if r.byID == nil {
		r.byID = make(map[string]*registration)
	}
	r.byID[command.ID] = entry
	if chord == (Chord{}) {
		return nil, nil
	}
	return r.attach(entry), nil
}

// Bind installs an anonymous action at a valid, nonempty shortcut. It requires
// an Execute callback. The last successful bind wins, even for two anonymous
// actions. An invalid bind does not change the registry.
func (r *Registry) Bind(shortcut string, execute func()) (*Conflict, error) {
	chord, err := Parse(shortcut)
	if execute == nil {
		err = errors.Join(err, errMissingExecute)
	}
	if err != nil {
		return nil, err
	}
	return r.attach(&registration{
		command: Command{Shortcut: chord.String(), Execute: execute},
		chord:   chord,
	}), nil
}

func (r *Registry) attach(entry *registration) *Conflict {
	var conflict *Conflict
	if previous := r.byChord[entry.chord]; previous != nil {
		conflict = &Conflict{Chord: entry.chord, PreviousID: previous.command.ID, NewID: entry.command.ID}
		r.Unbind(entry.chord)
	}
	if r.byChord == nil {
		r.byChord = make(map[Chord]*registration)
	}
	r.byChord[entry.chord] = entry
	return conflict
}

// Unbind removes the current binding without removing its named command, if
// any. A displaced binding is not restored.
func (r *Registry) Unbind(chord Chord) bool {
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
	entry := r.byID[id]
	if entry == nil {
		return false
	}
	delete(r.byChord, entry.chord)
	delete(r.byID, id)
	return true
}

// Lookup returns the currently bound command without evaluating Enabled.
func (r *Registry) Lookup(chord Chord) (Command, bool) {
	if entry := r.byChord[chord]; entry != nil {
		return entry.command, true
	}
	return Command{}, false
}

// LookupID returns a named command whether or not it has an active binding.
func (r *Registry) LookupID(id string) (Command, bool) {
	if entry := r.byID[id]; entry != nil {
		return entry.command, true
	}
	return Command{}, false
}
