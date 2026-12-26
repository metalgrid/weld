//go:build !linux || !amd64

package sdl3

import (
	"os"
	"runtime"
	"testing"
)

func TestGPUOffscreen(t *testing.T) {
	unsupportedGPU(t)
}

func TestGPUOffscreenRects(t *testing.T) {
	unsupportedGPU(t)
}

func TestGPUOffscreenAtlas(t *testing.T) {
	unsupportedGPU(t)
}

func TestGPUOffscreenPaint(t *testing.T) {
	unsupportedGPU(t)
}

func TestGPUPresent(t *testing.T) {
	unsupportedGPU(t)
}

func TestGPUSession(t *testing.T) {
	unsupportedGPU(t)
}

func unsupportedGPU(t *testing.T) {
	t.Helper()
	if os.Getenv("WELD_GPU_TEST") == "" {
		t.Skip("set WELD_GPU_TEST=1 to require the SDL Vulkan hardware proof")
	}
	t.Fatalf("sdl3 gpu: unsupported platform %s/%s; probe requires linux/amd64", runtime.GOOS, runtime.GOARCH)
}
