package sdl3

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestGPUResidencyRejectsNonStartupThread(t *testing.T) {
	t.Setenv("WELD_GPU_RESIDENCY_SIZE", "invalid") // Neither path can initialize native video here.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var err error
	if syscall.Gettid() != os.Getpid() {
		err = checkGPUResidency()
	} else {
		// The startup thread is held by this goroutine, so the other call
		// cannot run on it.
		result := make(chan error, 1)
		go func() { result <- checkGPUResidency() }()
		err = <-result
	}
	if err == nil || !strings.Contains(err.Error(), "startup OS thread") {
		t.Fatalf("expected refusal before reading fixture configuration, got %v", err)
	}
}

func TestGPUResidencyWaylandGuard(t *testing.T) {
	// Use a fake Unix socket, never a compositor or a bus. Test only the
	// guard: it may inspect the path, but must not connect to it.
	dir := t.TempDir()
	for _, name := range []string{"weld-test", "wayland-0"} {
		socket, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, name), Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = socket.Close() })
	}
	if err := os.Symlink("weld-test", filepath.Join(dir, "weld-link")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("SDL_VIDEODRIVER", "wayland")
	t.Setenv("SDL_VIDEO_DRIVER", "wayland")
	// Clear only this test process's variable; t.Setenv restores it on exit.
	t.Setenv("WAYLAND_SOCKET", "")
	if err := os.Unsetenv("WAYLAND_SOCKET"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, display, optIn, want string }{
		{"explicit private socket", "weld-test", "weld-test", ""},
		{"no private opt-in", "weld-test", "", "WELD_GPU_RESIDENCY_SOCKET"},
		{"mismatch", "weld-test", "wrong-socket", "match WAYLAND_DISPLAY"},
		{"default socket", "wayland-0", "wayland-0", "non-default"},
		{"absolute path", filepath.Join(dir, "weld-test"), filepath.Join(dir, "weld-test"), "socket basename"},
		{"symlink", "weld-link", "weld-link", "symlinks are not allowed"},
		{"missing socket", "weld-absent", "weld-absent", "stat explicit Wayland socket"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WAYLAND_DISPLAY", tc.display)
			t.Setenv("WELD_GPU_RESIDENCY_SOCKET", tc.optIn)
			err := checkResidencyWayland()
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected refusal containing %q, got %v", tc.want, err)
			}
		})
	}
	t.Run("inherited Wayland descriptor", func(t *testing.T) {
		t.Setenv("WAYLAND_DISPLAY", "weld-test")
		t.Setenv("WELD_GPU_RESIDENCY_SOCKET", "weld-test")
		t.Setenv("WAYLAND_SOCKET", "") // Presence alone must be refused.
		if err := checkResidencyWayland(); err == nil || !strings.Contains(err.Error(), "WAYLAND_SOCKET") {
			t.Fatalf("expected inherited WAYLAND_SOCKET refusal, got %v", err)
		}
	})
}
