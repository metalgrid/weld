package weld_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

func TestZeroWindowRegistration(t *testing.T) {
	var w weld.Window
	for _, err := range []error{
		w.BindShortcut("Ctrl+S", func() {}),
		w.RegisterCommand(weld.Command{ID: "save", Execute: func() {}}),
	} {
		if !errors.Is(err, weld.ErrWindowClosed) {
			t.Fatalf("zero Window registration = %v; want ErrWindowClosed", err)
		}
	}
}

func TestZeroShortcutSets(t *testing.T) {
	var app weld.Application
	var w weld.Window
	for _, tc := range []struct {
		name string
		set  weld.ShortcutSet
	}{
		{"zero set", weld.ShortcutSet{}},
		{"zero application", app.Shortcuts()},
		{"zero window", w.Shortcuts()},
		{"zero focus", w.ShortcutsFor("field")},
		{"zero window takes precedence over empty focus ID", w.ShortcutsFor("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, err := range closedShortcutMutations(tc.set) {
				if !errors.Is(err, weld.ErrWindowClosed) {
					t.Errorf("mutation returned %v; want ErrWindowClosed", err)
				}
			}
			if got, found := tc.set.CommandShortcut("save"); got != "" || found {
				t.Errorf("CommandShortcut returned (%q, %t); want (empty, false)", got, found)
			}
		})
	}
}

func closedShortcutMutations(set weld.ShortcutSet) []error {
	return []error{
		set.BindShortcut("Ctrl+S", func() {}),
		set.BindShortcut("", nil, weld.BindOption(99)),
		set.RegisterCommand(weld.Command{ID: "save", Execute: func() {}}),
		set.UnbindShortcut(""),
		set.RemoveCommand(""),
	}
}

type commandTest struct{ applicationTest }

func checkDummyCommands() {
	t := commandTest{}
	t.registration()
	t.concurrentRegistration()
	t.failedBuild()
	t.sharedShortcutSets()
}

func (t commandTest) conflict(err error, chord, owner string) {
	t.assert(errors.Is(err, weld.ErrShortcutConflict), "expected ErrShortcutConflict", err)
	var conflict *weld.ShortcutConflictError
	t.assert(errors.As(err, &conflict), "expected *ShortcutConflictError", err)
	t.assert(conflict.Shortcut == chord && conflict.CommandID == owner, "unexpected shortcut conflict details", conflict)
}

func (t commandTest) registration() {
	neverRun := func() { panic("registration must not run Execute") }
	neverCheck := func() bool { panic("registration must not check Enabled") }
	var handle *weld.Window
	t.requireOK(weld.Run(t.options(false), func(w *weld.Window) (ui.Element, error) {
		handle = w
		command := weld.Command{ID: "save", Label: "Save", Shortcut: "Ctrl+S", Execute: neverRun, Enabled: neverCheck}
		t.requireOK(w.RegisterCommand(command))
		command.Label = "Save changes"
		t.requireOK(w.RegisterCommand(command))
		t.conflict(w.BindShortcut("ctrl+s", neverRun), "Ctrl+S", "save")
		t.conflict(w.RegisterCommand(weld.Command{ID: "send", Shortcut: "Ctrl+S", Execute: neverRun}), "Ctrl+S", "save")
		t.requireOK(w.BindShortcut("shift+ctrl+k", neverRun))
		t.conflict(w.BindShortcut("Ctrl+Shift+K", neverRun), "Ctrl+Shift+K", "")

		// A failed update must preserve the command's current shortcut and the
		// other owner. Moving with Override frees the old shortcut.
		command.Shortcut = "Ctrl+Shift+K"
		t.conflict(w.RegisterCommand(command), "Ctrl+Shift+K", "")
		t.conflict(w.BindShortcut("Ctrl+S", neverRun), "Ctrl+S", "save")
		t.requireOK(w.RegisterCommand(command, weld.Override))
		t.conflict(w.BindShortcut("Ctrl+Shift+K", neverRun), "Ctrl+Shift+K", "save")
		t.requireOK(w.BindShortcut("Ctrl+S", neverRun))
		t.requireOK(w.BindShortcut("Ctrl+S", neverRun, weld.Override))
		t.requireOK(w.BindShortcut("Ctrl+Shift+K", neverRun, weld.Override))
		t.conflict(w.RegisterCommand(command), "Ctrl+Shift+K", "")

		// An empty shortcut registers the command without a binding.
		command.Shortcut = ""
		t.requireOK(w.RegisterCommand(command))
		for _, tc := range []struct {
			err  error
			want string
		}{
			{w.BindShortcut("", neverRun), "empty token"},
			{w.BindShortcut("Ctrl+X", nil), "missing execute callback"},
			{w.BindShortcut("Cmd+X", neverRun), "unknown key or modifier"},
			{w.RegisterCommand(weld.Command{Execute: neverRun}), "missing command ID"},
			{w.RegisterCommand(weld.Command{ID: "broken"}), "missing execute callback"},
			{w.RegisterCommand(weld.Command{ID: "broken", Execute: neverRun, Shortcut: "Ctrl+"}), "empty token"},
			{w.BindShortcut("Ctrl+S", neverRun, weld.Override, weld.BindOption(99)), "unknown bind option"},
			{w.RegisterCommand(weld.Command{ID: "bad-option", Shortcut: "Ctrl+S", Execute: neverRun}, weld.Override, weld.BindOption(99)), "unknown bind option"},
		} {
			t.assert(tc.err != nil && strings.Contains(tc.err.Error(), tc.want), "expected "+tc.want, tc.err)
		}
		t.conflict(w.BindShortcut("Ctrl+S", neverRun), "Ctrl+S", "")

		for range 256 {
			t.requireOK(w.Post(func() error { panic("closed build must not run queued work") }))
		}
		t.assert(errors.Is(w.Post(func() error { return nil }), weld.ErrQueueFull), "expected a full work queue", nil)
		t.requireOK(w.BindShortcut("F1", neverRun))
		t.requireOK(w.RegisterCommand(weld.Command{ID: "help", Shortcut: "F1", Execute: neverRun}, weld.Override))
		t.requireOK(w.Close())
		t.closedRegistration(w) // The handle is still attached during build.
		return ui.NewColumn("root"), nil
	}))
	t.closedRegistration(handle)
}

func (t commandTest) concurrentRegistration() {
	t.requireOK(weld.Run(t.options(false), func(w *weld.Window) (ui.Element, error) {
		const contenders = 32
		errs := make(chan error, contenders)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range contenders {
			wg.Go(func() {
				<-start
				errs <- w.BindShortcut("Ctrl+J", func() {})
			})
		}
		close(start)
		wg.Wait()
		close(errs)
		winners := 0
		for err := range errs {
			if err == nil {
				winners++
			} else {
				t.conflict(err, "Ctrl+J", "")
			}
		}
		t.assert(winners == 1, "concurrent registrations must have exactly one winner", winners)

		focus := w.ShortcutsFor("unmounted")
		const lastChord = "F6"
		for range 32 {
			t.requireOK(focus.BindShortcut(lastChord, func() {}))
			start := make(chan struct{})
			var registerErr, unbindErr error
			wg.Go(func() {
				<-start
				registerErr = focus.RegisterCommand(weld.Command{ID: "find", Shortcut: "F3", Execute: func() {}})
			})
			wg.Go(func() {
				<-start
				unbindErr = focus.UnbindShortcut(lastChord)
			})
			close(start)
			wg.Wait()
			t.requireOK(registerErr)
			t.requireOK(unbindErr)
			t.shortcut(focus, "find", "F3", true)
			t.requireOK(focus.RemoveCommand("find"))
		}
		return ui.NewColumn("root"), w.Close()
	}))
}

func (t commandTest) failedBuild() {
	wantBuild := errors.New("test command build error")
	var failed *weld.Window
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		escaped, err := app.NewWindow(t.options(false), func(w *weld.Window) (ui.Element, error) {
			failed = w
			t.requireOK(w.BindShortcut("Ctrl+N", func() {}))
			return nil, wantBuild
		})
		t.assert(escaped == nil && errors.Is(err, wantBuild), "provisional window must fail build", err)
		t.closedRegistration(failed)
		w, err := app.NewWindow(t.options(false), func(w *weld.Window) (ui.Element, error) {
			t.requireOK(w.RegisterCommand(weld.Command{ID: "new", Shortcut: "Ctrl+N", Execute: func() {}}))
			return ui.NewColumn("root"), nil
		})
		t.requireOK(err)
		return w.Close()
	}))
	t.closedRegistration(failed)
}

func (t commandTest) closedRegistration(w *weld.Window) {
	t.assert(w != nil, "expected a window handle", w)
	err := w.BindShortcut("Ctrl+S", func() {})
	t.assert(errors.Is(err, weld.ErrWindowClosed), "closed Window.BindShortcut must return ErrWindowClosed", err)
	err = w.RegisterCommand(weld.Command{ID: "save", Execute: func() {}})
	t.assert(errors.Is(err, weld.ErrWindowClosed), "closed Window.RegisterCommand must return ErrWindowClosed", err)
	err = w.BindShortcut("Ctrl+S", func() {}, weld.BindOption(99))
	t.assert(errors.Is(err, weld.ErrWindowClosed), "closed registration with invalid option must return ErrWindowClosed", err)
}

func (t commandTest) sharedShortcutSets() {
	neverRun := func() { panic("shortcut operations must not execute a command") }
	neverCheck := func() bool { panic("shortcut operations must not check Enabled") }
	save := weld.Command{ID: "save", Shortcut: "shift+ctrl+s", Execute: neverRun, Enabled: neverCheck}
	const canonical = "Ctrl+Shift+S"
	var appSet, winSet, focusSet weld.ShortcutSet
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		appSet = app.Shortcuts()
		t.requireOK(appSet.RegisterCommand(save)) // No window is required for application registration.

		w, err := app.NewWindow(t.options(false), func(w *weld.Window) (ui.Element, error) {
			winSet, focusSet = w.Shortcuts(), w.ShortcutsFor("field")
			t.requireOK(w.RegisterCommand(save))
			t.requireOK(focusSet.RegisterCommand(save)) // The focus ID need not be mounted.
			return ui.NewColumn("root"), nil
		})
		t.requireOK(err)
		sibling := t.mustOpen(app, false)
		// Use one command ID and chord concurrently in three independent scopes.
		var group sync.WaitGroup
		failures := make(chan error, 3)
		for _, set := range []weld.ShortcutSet{appSet, winSet, focusSet} {
			group.Go(func() {
				for range 16 {
					if err := set.RegisterCommand(save); err != nil {
						failures <- err
						return
					}
					if key, found := set.CommandShortcut(save.ID); !found || key != canonical {
						failures <- errors.New("lost concurrent shortcut registration")
						return
					}
				}
			})
		}
		group.Wait()
		close(failures)
		for err := range failures {
			t.requireOK(err)
		}
		t.shortcut(sibling.ShortcutsFor("field"), "save", "", false)
		otherFocus := w.ShortcutsFor("other")
		t.shortcut(otherFocus, "save", "", false)
		t.requireOK(otherFocus.UnbindShortcut(save.Shortcut))
		t.requireOK(otherFocus.RemoveCommand("save"))

		invalidFocus := w.ShortcutsFor("")
		for _, err := range []error{
			invalidFocus.BindShortcut(save.Shortcut, neverRun, weld.Override),
			invalidFocus.RegisterCommand(save, weld.Override),
			invalidFocus.UnbindShortcut(save.Shortcut),
			invalidFocus.RemoveCommand("save"),
		} {
			t.assert(err != nil && strings.Contains(err.Error(), "focus ID"), "empty focus ID must fail", err)
		}
		t.shortcut(invalidFocus, "save", "", false)
		t.conflict(w.BindShortcut(save.Shortcut, neverRun), canonical, "save")

		for _, set := range []weld.ShortcutSet{focusSet, winSet, appSet} {
			t.shortcut(set, "save", canonical, true)
			t.conflict(set.BindShortcut(save.Shortcut, neverRun), canonical, "save")
			t.requireOK(set.UnbindShortcut(save.Shortcut))
			t.requireOK(set.UnbindShortcut(save.Shortcut))
			t.shortcut(set, "save", "", true)

			t.requireOK(set.BindShortcut(save.Shortcut, neverRun))
			t.requireOK(set.RegisterCommand(save, weld.Override))
			t.requireOK(set.BindShortcut(save.Shortcut, neverRun, weld.Override))
			t.shortcut(set, "save", "", true)
			t.requireOK(set.RegisterCommand(save, weld.Override))
			t.requireOK(set.RemoveCommand("save"))
			t.requireOK(set.RemoveCommand("save"))
			t.shortcut(set, "save", "", false)
			t.requireOK(set.BindShortcut(save.Shortcut, neverRun)) // Removal also frees the chord.
		}
		for _, err := range []error{
			otherFocus.UnbindShortcut(""),
			otherFocus.UnbindShortcut("Cmd+S"),
			otherFocus.RemoveCommand(""),
			otherFocus.BindShortcut("F1", neverRun, weld.BindOption(99)),
		} {
			t.assert(err != nil && !errors.Is(err, weld.ErrWindowClosed), "invalid input in a live empty scope must fail validation", err)
		}

		for _, set := range []weld.ShortcutSet{focusSet, winSet, appSet} {
			t.requireOK(set.RegisterCommand(save, weld.Override))
		}
		t.requireOK(w.Close())
		t.closedSet(winSet)
		t.closedSet(focusSet)
		t.closedSet(otherFocus)
		t.shortcut(appSet, "save", canonical, true)
		return sibling.Close()
	}))
	t.closedSet(appSet)
}

func (t commandTest) shortcut(set weld.ShortcutSet, id, want string, wantFound bool) {
	got, found := set.CommandShortcut(id)
	t.assert(got == want && found == wantFound, "unexpected shortcut lookup", []any{id, got, found, want, wantFound})
}

func (t commandTest) closedSet(set weld.ShortcutSet) {
	for _, err := range closedShortcutMutations(set) {
		t.assert(errors.Is(err, weld.ErrWindowClosed), "closed ShortcutSet mutation must return ErrWindowClosed", err)
	}
	t.shortcut(set, "save", "", false)
}
