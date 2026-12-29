package weld_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

const setRootChild = "weld-set-root-boundary-child"

func init() {
	if os.Args[0] != setRootChild {
		return
	}
	// Native window creation must run on the startup thread, not a test goroutine.
	runtime.LockOSThread()
	if os.Getenv("SDL_VIDEO_DRIVER") != "dummy" || os.Getenv("SDL_VIDEODRIVER") != "dummy" {
		panic("SetRoot test child requires SDL dummy video")
	}
	if err := checkSetRootBoundary(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("WELD_SET_ROOT_OK")
	os.Exit(0)
}

func TestSetRootBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe)
	cmd.Args[0] = setRootChild
	private := t.TempDir()
	cmd.Env = append(os.Environ(), "SDL_VIDEO_DRIVER=dummy", "SDL_VIDEODRIVER=dummy",
		"SDL_RENDER_DRIVER=software", "DISPLAY=", "WAYLAND_DISPLAY=", "XDG_RUNTIME_DIR="+private,
		"AT_SPI_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-atspi"),
		"DBUS_SESSION_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-session"))
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "WELD_SET_ROOT_OK") {
		t.Fatalf("SetRoot child: %v (context: %v)\n%s", err, ctx.Err(), out)
	}
}

func checkSetRootBoundary() error {
	options := weld.Options{Width: 96, Height: 64, Backend: weld.BackendRenderer}
	var w weld.Window
	if err := expectSetRootClosed("zero window", &w); err != nil {
		return err
	}
	var standalone *weld.Window
	if err := weld.Run(options, func(w *weld.Window) (ui.Element, error) {
		standalone = w
		if err := expectSetRootRefused("Run build", w); err != nil {
			return nil, err
		}
		return queueSetRootChecks(w)
	}); err != nil {
		return err
	}
	if err := expectSetRootClosed("after Run", standalone); err != nil {
		return err
	}

	var first, second *weld.Window
	if err := weld.RunApp(func(app *weld.Application) error {
		var err error
		first, err = app.NewWindow(options, func(w *weld.Window) (ui.Element, error) {
			if err := expectSetRootRefused("RunApp build", w); err != nil {
				return nil, err
			}
			if err := w.Post(func() error {
				if err := expectSetRootRefused("sibling's Post", second); err != nil {
					return err
				}
				third, err := app.NewWindow(options, func(nested *weld.Window) (ui.Element, error) {
					if err := expectSetRootRefused("nested build's own window", nested); err != nil {
						return nil, err
					}
					if err := expectSetRootRefused("nested build's outer Post window", w); err != nil {
						return nil, err
					}
					return &setRootProbe{Container: ui.NewColumn("nested"), idHook: func() error {
						return expectSetRootRefused("nested discovery's outer Post window", w)
					}}, nil
				})
				if err != nil {
					return err
				}
				if err := third.Close(); err != nil {
					return err
				}
				if err := w.SetRoot(ui.NewColumn("after-build")); err != nil {
					return fmt.Errorf("own Post after nested build: %w", err)
				}
				return w.Close()
			}); err != nil {
				return nil, err
			}
			return ui.NewColumn("first"), nil
		})
		if err != nil {
			return err
		}
		second, err = app.NewWindow(options, queueSetRootChecks)
		return err
	}); err != nil {
		return err
	}
	return errors.Join(expectSetRootClosed("after RunApp (first)", first), expectSetRootClosed("after RunApp (second)", second))
}

func queueSetRootChecks(w *weld.Window) (ui.Element, error) {
	old := &setRootProbe{Container: ui.NewColumn("old")}
	var cleaned, discovered, epilogue bool
	if err := w.RequestFocus(old.ID()); err != nil {
		return nil, err
	}
	if err := w.Post(func() error {
		worker := make(chan error, 1)
		go func() { worker <- expectSetRootRefused("worker during own Post", w) }()
		if err := <-worker; err != nil {
			return err
		}
		if err := w.SetRoot(nil); err == nil || strings.Contains(err.Error(), "its window's Post callback") {
			return fmt.Errorf("nil root inside Post: SetRoot = %v; want replacement validation error", err)
		}
		if !old.StateMetadata().Focus {
			return errors.New("test root was not focused before replacement")
		}
		old.blurHook = func() error {
			cleaned = true
			return expectSetRootRefused("reentrant cleanup", w)
		}
		next := &setRootProbe{Container: ui.NewColumn("new", ui.NewColumn("child")), idHook: func() error {
			discovered = true
			return expectSetRootRefused("reentrant discovery", w)
		}}
		if err := w.SetRoot(next); err != nil {
			return fmt.Errorf("own Post: %w", err)
		}
		if !cleaned || !discovered {
			return fmt.Errorf("SetRoot did not synchronously call cleanup and discovery: %t, %t", cleaned, discovered)
		}
		next.childrenHook = func() error {
			epilogue = true
			return expectSetRootRefused("Post epilogue", w)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := w.Post(func() error {
		if !epilogue {
			return errors.New("Post epilogue did not probe root replacement")
		}
		if err := w.SetRoot(ui.NewColumn("later")); err != nil {
			return fmt.Errorf("later Post: %w", err)
		}
		if err := w.Close(); err != nil {
			return err
		}
		if err := expectSetRootClosed("inside Post after Close", w); err != nil {
			return err
		}
		worker := make(chan error, 1)
		go func() { worker <- expectSetRootClosed("worker after Close", w) }()
		return <-worker
	}); err != nil {
		return nil, err
	}
	return old, nil
}

func expectSetRootRefused(where string, w *weld.Window) error {
	if err := w.SetRoot(nil); err == nil || !strings.Contains(err.Error(), "its window's Post callback") {
		return fmt.Errorf("%s: SetRoot = %v; want Post boundary error", where, err)
	}
	return nil
}

func expectSetRootClosed(where string, w *weld.Window) error {
	if err := w.SetRoot(nil); !errors.Is(err, weld.ErrWindowClosed) {
		return fmt.Errorf("%s: SetRoot = %v; want ErrWindowClosed", where, err)
	}
	return nil
}

type setRootProbe struct {
	*ui.Container
	state                          ui.StateMetadata
	idHook, blurHook, childrenHook func() error
}

func (p *setRootProbe) ID() ui.ID {
	p.runHook(&p.idHook)
	return p.Container.ID()
}

func (p *setRootProbe) StateMetadata() ui.StateMetadata { return p.state }

func (p *setRootProbe) SetStateMetadata(state ui.StateMetadata) {
	if p.state.Focus && !state.Focus {
		p.runHook(&p.blurHook)
	}
	p.state = state
}

func (p *setRootProbe) InputChildren(yield func(ui.Element, bool) bool) {
	p.runHook(&p.childrenHook)
	p.Container.InputChildren(yield)
}

func (p *setRootProbe) runHook(hook *func() error) {
	if fn := *hook; fn != nil {
		*hook = nil
		if err := fn(); err != nil {
			panic(err)
		}
	}
}
