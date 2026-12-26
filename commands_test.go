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

type commandTest struct{ applicationTest }

func checkDummyCommands() {
	t := commandTest{}
	t.registration()
	t.concurrentRegistration()
	t.failedBuild()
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
