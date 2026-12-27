package sdl3

import (
	"testing"
	"unsafe"
)

func TestBitmapFormatLimits(t *testing.T) {
	if unsafe.Sizeof(vkBitmapInstanceInfo{}) != 64 || unsafe.Sizeof(vkBitmapFormat{}) != 32 || unsafe.Offsetof(vkBitmapProperties{}.name) != 20 || unsafe.Sizeof(vkBitmapProperties{}) < 824 {
		t.Fatal("wrong Vulkan ABI")
	}
	var limits vkBitmapFormat
	limits.include(vkBitmapFormat{width: 32768, height: 16384, resourceBytes: 1 << 34})
	limits.include(vkBitmapFormat{width: 16384, height: 32768, resourceBytes: 2 << 30})
	if !limits.supports(16384, 16384, 1<<30) || limits.supports(65536, 1, 262144) || limits.supports(1, 16385, 65540) || limits.supports(1, 1, 3<<30) {
		t.Fatal("expected the minimum of matching devices")
	}
	if (vkBitmapFormat{}).supports(8192, 1, 32768) {
		t.Fatal("accepted unknown device")
	}
}
