package sdl3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

const (
	waylandWakeChild = "weld-wayland-wake-child"
	waylandWakePass  = "WELD_WAYLAND_WAKE_VALIDATED"
)

var waylandWakeError error

func isWaylandWakeChild() bool {
	return os.Getenv("WELD_WAYLAND_WAKE_TEST") == "1" && os.Args[0] == waylandWakeChild
}

func init() {
	if isWaylandWakeChild() {
		// Package initialization runs on the startup thread. Keep it locked
		// through TestMain so video setup, wait, and shutdown all run there.
		runtime.LockOSThread()
	}
}

func TestWaylandWake(t *testing.T) {
	switch os.Getenv("WELD_WAYLAND_WAKE_TEST") {
	case "":
		t.Skip("set WELD_WAYLAND_WAKE_TEST=1 to require the Wayland wake proof")
	case "1":
	default:
		t.Fatal("set WELD_WAYLAND_WAKE_TEST=1 to request the Wayland wake proof")
	}
	if isWaylandWakeChild() {
		if waylandWakeError != nil {
			t.Fatal(waylandWakeError)
		}
		fmt.Println(waylandWakePass)
		return
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The child may be stuck in native code before its test runner starts.
	// Enforce the deadline in this separate supervising process.
	const deadline = 10 * time.Second
	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWaylandWake$", "-test.v")
	cmd.Args[0] = waylandWakeChild
	cmd.Env = append(os.Environ(), "SDL_VIDEO_DRIVER=wayland")
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("Wayland wake child exceeded its %s deadline: %v\n%s", deadline, ctx.Err(), output)
	}
	if err != nil {
		t.Fatalf("Wayland wake child failed: %v\n%s", err, output)
	}
	if !bytes.Contains(output, []byte("\n"+waylandWakePass+"\n")) {
		t.Fatalf("child exited without validating Wayland wake\n%s", output)
	}
	t.Logf("%s", output)
}

func checkWaylandWake() (err error) {
	p, err := NewPlatform("Weld Wayland wake proof", 128, 96)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	if driver := sdl.GetCurrentVideoDriver(); driver != "wayland" || !sdl.IsMainThread() {
		return fmt.Errorf("expected Wayland on SDL's main thread, got driver %q, main thread %t", driver, sdl.IsMainThread())
	}
	if err := p.Clear(0, 0, 0, 255); err != nil {
		return err
	}
	if err := p.Present(); err != nil {
		return err
	}
	if !sdl.SyncWindow(p.window) {
		return fmt.Errorf("sync Wayland window: %s", sdl.GetError())
	}
	if sdl.GetWindowFlags(p.window)&sdl.WindowHidden != 0 {
		return errors.New("Wayland window was not shown")
	}
	// Drain startup traffic until the compositor leaves the queue idle.
	for {
		_, ok, err := p.WaitEventTimeout(50 * time.Millisecond)
		if err != nil {
			return err
		}
		if !ok {
			break
		}
	}

	const wakeDelay = 150 * time.Millisecond
	posted := make(chan error, 1)
	timer := time.AfterFunc(wakeDelay, func() { posted <- p.Wake() })
	defer func() {
		if !timer.Stop() {
			err = errors.Join(err, <-posted)
		}
	}()
	for {
		start := time.Now()
		result, err := p.WaitEvent()
		if err != nil {
			return err
		}
		if result.Wake {
			// Incidental compositor events may precede the wake. Require the
			// wait that delivered it to have blocked, not found it queued.
			if elapsed := time.Since(start); elapsed < wakeDelay/2 {
				return fmt.Errorf("Wayland wait returned wake after only %s; expected a blocking wait", elapsed)
			}
			return nil
		}
	}
}
