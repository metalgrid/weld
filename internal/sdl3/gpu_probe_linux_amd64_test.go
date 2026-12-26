package sdl3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	gpuProbeChild = "weld-gpu-probe-child"
	gpuProbePass  = "WELD_GPU_READBACK_VALIDATED"
)

var (
	offscreenResult gpuProbeResult
	offscreenError  error
)

func TestMain(m *testing.M) {
	// Run SDL video setup and teardown on the child's main thread, not
	// the testing goroutine. The parent enforces a deadline on native calls.
	if isWaylandWakeChild() {
		waylandWakeError = checkWaylandWake()
	}
	if os.Getenv("WELD_GPU_TEST") == "1" {
		switch os.Args[0] {
		case gpuProbeChild:
			offscreenResult, offscreenError = probeRoundedGPU()
		case gpuRectChild:
			gpuRectEvidence, gpuRectError = checkGPURectFrames()
		case gpuAtlasChild:
			gpuAtlasEvidence, gpuAtlasError = checkGPUAtlasFrames()
		case gpuPaintChild:
			gpuPaintEvidence, gpuPaintError = checkGPUPaintFrames()
		case gpuPresentChild:
			gpuPresentEvidence, gpuPresentError = checkGPUPresentation()
		case gpuPlatformChild:
			gpuPlatformFrame, gpuPlatformError = checkGPUPlatform()
		case gpuSessionChild:
			gpuSessionError = checkGPUSession()
		}
	}
	if os.Getenv("WELD_GPU_WORKLOAD_BENCH") == "1" && os.Args[0] == hardwareScrollChild {
		hardwareScrollError = runHardwareScrollBenchmark()
	}
	if os.Getenv(gpuResidencyOptIn) == "1" && os.Args[0] == gpuResidencyChild {
		gpuResidencyError = checkGPUResidency()
	}
	os.Exit(m.Run())
}

func TestGPUOffscreenInheritedChildEnvironment(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"TestGPUOffscreen", "TestGPUOffscreenRects", "TestGPUOffscreenAtlas", "TestGPUOffscreenPaint", "TestGPUPresent", "TestGPUPlatform", "TestGPUSession", "TestGPUResidency"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, executable, "-test.run=^"+name+"$")
			cmd.Env = append(os.Environ(), "WELD_GPU_TEST=1", "WELD_GPU_TEST_CHILD=1", "SDL_VIDEODRIVER=weld-invalid", "SDL_VIDEO_DRIVER=weld-invalid", "WELD_GPU_PNG=",
				gpuResidencyOptIn+"=1", "WELD_GPU_RESIDENCY_CHILD=1", "WELD_GPU_RESIDENCY_SIZE=")
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "hardware proof failed:") {
				t.Fatalf("expected the supervising parent to report the child failure, got %v\n%s", err, output)
			}
			if name == "TestGPUResidency" && (!strings.Contains(string(output), "require SDL_VIDEODRIVER=wayland") || strings.Contains(string(output), gpuResidencyPass)) {
				t.Fatalf("expected a refusal without a residency completion marker, got %v\n%s", err, output)
			}
		})
	}
}

func superviseGPU(t *testing.T, child, marker string) bool {
	t.Helper()
	return superviseGPUOptIn(t, "WELD_GPU_TEST", child, marker)
}

// superviseGPUOptIn returns true in the guarded child. The parent only accepts
// an explicit success marker emitted after validation and native teardown.
func superviseGPUOptIn(t *testing.T, optIn, child, marker string) bool {
	t.Helper()
	switch os.Getenv(optIn) {
	case "":
		t.Skipf("set %s=1 to require the SDL Vulkan hardware proof", optIn)
	case "1":
	default:
		t.Fatalf("sdl3 gpu: set %s=1 to request the hardware proof", optIn)
	}

	if os.Args[0] == child {
		return true
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.WaitDelay = time.Second // Also bound pipe draining after child exit or cancellation.
	// Only this launch sets the child's argv[0]; inherited environment
	// variables cannot send the test binary into native setup directly.
	cmd.Args[0] = child
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("sdl3 gpu: hardware probe exceeded its 20s deadline: %v\n%s", ctx.Err(), output)
	}
	if err != nil {
		t.Fatalf("sdl3 gpu: hardware proof failed: %v\n%s", err, output)
	}
	if !bytes.Contains(output, []byte("\n"+marker+"\n")) {
		t.Fatalf("sdl3 gpu: child exited without completing GPU validation\n%s", output)
	}
	t.Logf("%s", output)
	return false
}

func TestGPUOffscreen(t *testing.T) {
	if !superviseGPU(t, gpuProbeChild, gpuProbePass) {
		return
	}
	r := offscreenResult
	t.Logf("SDL %s video=%q backend=%q physical=%q driver=%q version=%q info=%q",
		r.version, r.video, r.backend, r.device, r.driver, r.driverVersion, r.driverInfo)
	if offscreenError != nil {
		t.Fatal(offscreenError)
	}
	if !bytes.Equal(r.first.Pix, r.second.Pix) {
		t.Fatal("two independent offscreen submissions produced different RGBA8 bytes")
	}

	const width, height = 64, 48
	if r.first.Bounds().Dx() != width || r.first.Bounds().Dy() != height || r.first.Stride != width*4 {
		t.Fatalf("unexpected offscreen image layout: bounds %v, stride %d", r.first.Bounds(), r.first.Stride)
	}
	clearColor := color.RGBA{12, 20, 36, 255}
	fillColor := color.RGBA{32, 184, 224, 255}
	filled := 0
	for y := range height {
		for x := range width {
			// Distance to the inset rectangle at pixel centers gives the
			// rounded corner mask. Check every pixel, including clear
			// corners inside the 40x24 bounding box at (11,10).
			px, py := float64(x)+0.5, float64(y)+0.5
			dx, dy := px-min(max(px, 18), 44), py-min(max(py, 17), 27)
			want := clearColor
			if dx*dx+dy*dy <= 49 {
				want = fillColor
				filled++
			}
			if got := r.first.RGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %v; want %v", x, y, got, want)
			}
		}
	}
	t.Logf("%dx%d RGBA8: %d fill pixels, %d clear pixels; repeat identical; raw SHA-256 %x",
		width, height, filled, width*height-filled, sha256.Sum256(r.first.Pix))
	if path := os.Getenv("WELD_GPU_PNG"); path != "" {
		if err := r.writePNG(path); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote validated GPU readback to %s", path)
	}
	fmt.Println(gpuProbePass)
}
