// Package runtimemeasure instruments real SDL window loops in supervised test children.
package runtimemeasure

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/sdl3"
)

const (
	child     = "weld-runtime-measure-child"
	completed = "WELD_RUNTIME_MEASURE_COMPLETED"
	limit     = 60 * time.Second
)

func init() {
	if os.Args[0] == child {
		runtime.LockOSThread()
	}
}

// ChildOptions holds the validated measurement options for one child.
type ChildOptions struct {
	profile activeProfile
	qualify bool
}

// Main allows TestMain to run the selected measurement on the startup thread.
func Main(target string, run func(mode string, options ChildOptions) error) bool {
	if os.Args[0] != child {
		return false
	}
	if os.Getenv("WELD_RUNTIME_MEASURE") != "1" {
		fmt.Fprintln(os.Stderr, "runtime measurement child requires WELD_RUNTIME_MEASURE=1")
		os.Exit(1)
	}
	options, err := childOptions(target, os.Getenv("WELD_RUNTIME_PROFILE"), os.Getenv("WELD_RUNTIME_PROFILE_DIR"), os.Getenv("WELD_RUNTIME_QUALIFY"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if options.profile.mode != "" {
		fmt.Printf("profile_mode=%s timing_baseline=not-qualified\n", options.profile.mode)
	}
	if err := run(os.Getenv("WELD_RUNTIME_MEASURE_MODE"), options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if options.qualify {
		fmt.Println("timing_qualification=passed")
	}
	fmt.Println(completed)
	return true
}

func childOptions(target, mode, dir, qualify string) (ChildOptions, error) {
	if (target == "multiwindow" || target == "timing") && (mode != "" || dir != "" || qualify != "") {
		return ChildOptions{}, fmt.Errorf("runtime measurement: %s does not support WELD_RUNTIME_PROFILE, WELD_RUNTIME_PROFILE_DIR, or WELD_RUNTIME_QUALIFY", target)
	}
	switch qualify {
	case "", "0", "1":
	default:
		return ChildOptions{}, fmt.Errorf("runtime measurement: WELD_RUNTIME_QUALIFY must be empty, 0, or 1, got %q", qualify)
	}
	if qualify == "1" && (mode != "" || dir != "") {
		return ChildOptions{}, errors.New("runtime measurement: WELD_RUNTIME_QUALIFY=1 requires an unprofiled run; unset WELD_RUNTIME_PROFILE and WELD_RUNTIME_PROFILE_DIR")
	}
	profile, err := newActiveProfile(mode, dir)
	if err != nil {
		return ChildOptions{}, fmt.Errorf("runtime measurement: WELD_RUNTIME_PROFILE/WELD_RUNTIME_PROFILE_DIR: %w", err)
	}
	if profile.mode != "" {
		info, err := os.Stat(dir)
		if err != nil {
			return ChildOptions{}, fmt.Errorf("runtime measurement: WELD_RUNTIME_PROFILE_DIR: %w", err)
		}
		if !info.IsDir() {
			return ChildOptions{}, fmt.Errorf("runtime measurement: WELD_RUNTIME_PROFILE_DIR %q is not a directory", dir)
		}
	}
	return ChildOptions{profile: profile, qualify: qualify == "1"}, nil
}

// Supervise starts exactly one native test child and requires explicit completion.
func Supervise(t *testing.T) {
	t.Helper()
	switch os.Getenv("WELD_RUNTIME_MEASURE") {
	case "":
		t.Skip("set WELD_RUNTIME_MEASURE=1 to measure the native loop")
	case "1":
	default:
		t.Fatal("WELD_RUNTIME_MEASURE must be 1 or unset")
	}

	video, renderer := "", ""
	switch os.Getenv("WELD_RUNTIME_MEASURE_MODE") {
	case "dummy":
		video, renderer = "dummy", "software"
	case "wayland":
		video = "wayland"
	default:
		t.Fatal("set WELD_RUNTIME_MEASURE_MODE to dummy (software renderer) or wayland (strict GPU)")
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	private := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Args[0] = child
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER="+video, "SDL_VIDEO_DRIVER="+video, "SDL_RENDER_DRIVER="+renderer,
		"SDL_VIDEO_DUMMY_SAVE_FRAMES=0",
		"AT_SPI_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-atspi"),
		"DBUS_SESSION_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-session"),
		"DBUS_SYSTEM_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-system"))
	out, err := cmd.CombinedOutput()
	if err != nil || ctx.Err() != nil || !bytes.HasSuffix(out, []byte(completed+"\n")) {
		t.Fatalf("runtime measurement child: %v (context: %v)\n%s", err, ctx.Err(), out)
	}
	t.Logf("\n%s", out)
}

// Open uses only the requested backend and verifies the SDL video driver.
func Open(target, mode string, width, height int32) (*sdl3.Platform, error) {
	var backend sdl3.Backend
	switch mode {
	case "dummy":
		backend = sdl3.BackendRenderer
	case "wayland":
		backend = sdl3.BackendGPU
	default:
		return nil, fmt.Errorf("runtime measurement: invalid mode %q", mode)
	}
	// Verify the launch environment before SDL touches the desktop.
	if os.Getenv("SDL_VIDEODRIVER") != mode || os.Getenv("SDL_VIDEO_DRIVER") != mode ||
		(mode == "dummy" && os.Getenv("SDL_RENDER_DRIVER") != "software") {
		return nil, errors.New("runtime measurement: unexpected SDL launch environment")
	}
	p, err := sdl3.NewPlatformWithBackend("Weld measurement: "+target, width, height, backend)
	if err != nil {
		return nil, err
	}
	if sdl.GetCurrentVideoDriver() != mode || p.Backend() != backend || !sdl.IsMainThread() {
		return nil, errors.Join(fmt.Errorf("runtime measurement: expected %s/%s on the SDL main thread, got %s/%s",
			mode, backend, sdl.GetCurrentVideoDriver(), p.Backend()), p.Close())
	}
	windows := sdl.GetWindows()
	if len(windows) != 1 {
		return nil, errors.Join(fmt.Errorf("runtime measurement: expected one SDL window, got %d", len(windows)), p.Close())
	}
	implementation := "vulkan"
	if mode == "dummy" {
		renderer := sdl.GetRenderer(windows[0])
		if renderer == nil || sdl.GetRendererName(renderer) != "software" {
			return nil, errors.Join(errors.New("runtime measurement: expected SDL software renderer"), p.Close())
		}
		implementation = "software"
	}
	var pixelWidth, pixelHeight int32
	if !sdl.GetWindowSizeInPixels(windows[0], &pixelWidth, &pixelHeight) {
		return nil, errors.Join(fmt.Errorf("runtime measurement: initial drawable size: %s", sdl.GetError()), p.Close())
	}
	major, minor, patch := sdl.GetVersion()
	tmaj, tmin, tpatch := ttf.Version()
	fmt.Printf("target=%s video=%s backend=%s implementation=%s requested_window=%dx%d initial_drawable=%dx%d SDL=%d.%d.%d SDL_ttf=%d.%d.%d Go=%s GOMAXPROCS=%d\n",
		target, mode, backend, implementation, width, height, pixelWidth, pixelHeight,
		major, minor, patch, tmaj, tmin, tpatch, runtime.Version(), runtime.GOMAXPROCS(0))
	return p, nil
}

// Quit asks the real SDL loop to exit through its native quit path.
func Quit() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var raw sdl.Event
	*(*sdl.EventType)(unsafe.Pointer(&raw)) = sdl.EventQuit
	if !sdl.PushEvent(&raw) {
		return fmt.Errorf("runtime measurement: queue SDL quit: %s", sdl.GetError())
	}
	return nil
}
