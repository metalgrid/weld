//go:build !linux || !amd64

package sdl3

import (
	"os"
	"runtime"
	"testing"
)

func TestGPUOffscreen(t *testing.T) {
	if os.Getenv("WELD_GPU_TEST") == "" {
		t.Skip("set WELD_GPU_TEST=1 to require the SDL Vulkan hardware proof")
	}
	t.Fatalf("sdl3 gpu: unsupported platform %s/%s; probe requires linux/amd64", runtime.GOOS, runtime.GOARCH)
}
