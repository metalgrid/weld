package sdl3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"testing"
	"time"
)

const (
	gpuProbeChild = "WELD_GPU_TEST_CHILD"
	gpuProbePass  = "WELD_GPU_READBACK_VALIDATED"
)

var (
	offscreenResult gpuProbeResult
	offscreenError  error
)

func TestMain(m *testing.M) {
	// Run SDL video setup and teardown on the child's main thread, not
	// the testing goroutine. The parent enforces a deadline on native calls.
	if os.Getenv("WELD_GPU_TEST") == "1" && os.Getenv(gpuProbeChild) == "1" {
		offscreenResult, offscreenError = probeRoundedGPU()
	}
	os.Exit(m.Run())
}

func TestGPUOffscreen(t *testing.T) {
	switch os.Getenv("WELD_GPU_TEST") {
	case "":
		t.Skip("set WELD_GPU_TEST=1 to require the SDL Vulkan hardware proof")
	case "1":
	default:
		t.Fatal("sdl3 gpu: set WELD_GPU_TEST=1 to request the hardware proof")
	}

	if os.Getenv(gpuProbeChild) != "1" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestGPUOffscreen$", "-test.v")
		cmd.Env = append(os.Environ(), gpuProbeChild+"=1")
		output, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("sdl3 gpu: hardware probe exceeded its 20s deadline: %v\n%s", ctx.Err(), output)
		}
		if err != nil {
			t.Fatalf("sdl3 gpu: hardware proof failed: %v\n%s", err, output)
		}
		if !bytes.Contains(output, []byte("\n"+gpuProbePass+"\n")) {
			t.Fatalf("sdl3 gpu: child exited without completing GPU readback validation\n%s", output)
		}
		t.Logf("%s", output)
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
		var output bytes.Buffer
		if err := png.Encode(&output, r.first); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, output.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote validated GPU readback to %s", path)
	}
	fmt.Println(gpuProbePass)
}
