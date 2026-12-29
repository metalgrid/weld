// Package virtualmeasure measures virtual widgets on an isolated native SDL platform.
package virtualmeasure

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	optIn          = "WELD_VIRTUAL_MEASURE"
	modeEnv        = "WELD_VIRTUAL_MEASURE_MODE"
	waylandDirEnv  = "WELD_VIRTUAL_MEASURE_WAYLAND_DIR"
	waylandNameEnv = "WELD_VIRTUAL_MEASURE_WAYLAND_SOCKET"
	child          = "weld-virtual-measure-child"
	completed      = "WELD_VIRTUAL_MEASURE_COMPLETED"
)

func init() {
	if os.Args[0] == child {
		runtime.LockOSThread()
	}
}

func TestMain(m *testing.M) {
	if os.Args[0] != child {
		os.Exit(m.Run())
	}
	if err := newChild().run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(completed)
	os.Exit(0)
}

func TestVirtualMeasure(t *testing.T) {
	switch os.Getenv(optIn) {
	case "":
		t.Skip("set " + optIn + "=1 to measure virtual widgets with SDL")
	case "1":
	default:
		t.Fatal(optIn + " must be 1 or unset")
	}
	for _, kind := range []string{"list", "table"} {
		for _, rows := range []int{100_000, 1_000_000} {
			c := launch{kind: kind, rows: rows, mode: os.Getenv(modeEnv)}
			t.Run(fmt.Sprintf("%s/%d", kind, rows), c.supervise)
		}
	}
}

type launch struct {
	kind, mode string
	rows       int
}

func newChild() launch {
	rows, _ := strconv.Atoi(os.Getenv("WELD_VIRTUAL_MEASURE_ROWS"))
	return launch{kind: os.Getenv("WELD_VIRTUAL_MEASURE_KIND"), rows: rows, mode: os.Getenv(modeEnv)}
}

func (c launch) supervise(t *testing.T) {
	t.Helper()
	private := t.TempDir()
	env, err := c.environment(private)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Args[0] = child
	cmd.Env = env
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil || ctx.Err() != nil || !bytes.HasSuffix(out, []byte(completed+"\n")) {
		t.Fatalf("virtualmeasure: child did not complete: process=%v context=%v\n%s", err, ctx.Err(), out)
	}
	t.Logf("\n%s", out)
}

func (c launch) environment(private string) ([]string, error) {
	// An allowlist removes inherited displays, Wayland descriptors, bus
	// addresses, SDL hints, driver overrides and session credentials.
	renderer, dir, display := "software", private, ""
	switch c.mode {
	case "dummy":
	case "wayland":
		renderer, dir, display = "", os.Getenv(waylandDirEnv), os.Getenv(waylandNameEnv)
		if ambient, err := filepath.EvalSymlinks(os.Getenv("XDG_RUNTIME_DIR")); err == nil && dir == ambient {
			return nil, fmt.Errorf("virtualmeasure: %s must not be the invoking session's XDG_RUNTIME_DIR", waylandDirEnv)
		}
		if err := c.checkWayland(dir, display); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("virtualmeasure: %s must be dummy or wayland", modeEnv)
	}
	env := []string{
		optIn + "=1", modeEnv + "=" + c.mode,
		"WELD_VIRTUAL_MEASURE_KIND=" + c.kind, "WELD_VIRTUAL_MEASURE_ROWS=" + strconv.Itoa(c.rows),
		"SDL_VIDEODRIVER=" + c.mode, "SDL_VIDEO_DRIVER=" + c.mode, "SDL_RENDER_DRIVER=" + renderer,
		"SDL_VIDEO_DUMMY_SAVE_FRAMES=0", "SDL_AUDIODRIVER=dummy",
		"HOME=" + private, "XDG_RUNTIME_DIR=" + dir,
		"AT_SPI_BUS_ADDRESS=unix:path=" + filepath.Join(private, "absent-atspi"),
		"DBUS_SESSION_BUS_ADDRESS=unix:path=" + filepath.Join(private, "absent-session"),
		"DBUS_SYSTEM_BUS_ADDRESS=unix:path=" + filepath.Join(private, "absent-system"),
	}
	if display != "" {
		env = append(env, "WAYLAND_DISPLAY="+display)
	}
	for _, key := range []string{"LD_LIBRARY_PATH", "GOMAXPROCS", "GOGC", "GOMEMLIMIT"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env, nil
}

func (c launch) checkWayland(dir, display string) error {
	if !filepath.IsAbs(dir) || dir == filepath.Join("/run/user", strconv.Itoa(os.Getuid())) ||
		display == "" || display == "." || display == ".." ||
		strings.ContainsRune(display, '/') || strings.HasPrefix(display, "wayland-") {
		return fmt.Errorf("virtualmeasure: set %s to a private absolute runtime directory and %s to a non-default socket basename", waylandDirEnv, waylandNameEnv)
	}
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("virtualmeasure: resolve Wayland runtime directory: %w", err)
	}
	if canonical != dir {
		return fmt.Errorf("virtualmeasure: Wayland runtime directory must be canonical: %q", dir)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("virtualmeasure: stat Wayland runtime directory: %w", err)
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return fmt.Errorf("virtualmeasure: Wayland runtime directory must be owned by this user with mode 0700: %q", dir)
	}
	socket := filepath.Join(dir, display)
	info, err = os.Lstat(socket)
	if err != nil {
		return fmt.Errorf("virtualmeasure: stat private Wayland socket: %w", err)
	}
	if info.Mode()&os.ModeSocket == 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return fmt.Errorf("virtualmeasure: expected a Wayland socket owned by this user, not a symlink: %q", socket)
	}
	return nil
}
