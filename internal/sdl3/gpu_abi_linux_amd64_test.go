package sdl3

import (
	"testing"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// Keep these values paired with the C header assertions in testdata/gpu/abi.c.
func TestGPUReadbackABI(t *testing.T) {
	var r sdl.GPUTextureRegion
	var d sdl.GPUTextureTransferInfo
	got := [...]uintptr{
		unsafe.Sizeof(r), unsafe.Offsetof(r.Texture), unsafe.Offsetof(r.MipLevel),
		unsafe.Offsetof(r.Layer), unsafe.Offsetof(r.X), unsafe.Offsetof(r.Y),
		unsafe.Offsetof(r.Z), unsafe.Offsetof(r.W), unsafe.Offsetof(r.H), unsafe.Offsetof(r.D),
		unsafe.Sizeof(d), unsafe.Offsetof(d.TransferBuffer), unsafe.Offsetof(d.Offset),
		unsafe.Offsetof(d.PixelsPerRow), unsafe.Offsetof(d.RowsPerLayer),
		unsafe.Sizeof(sdl.PropertiesID(0)), unsafe.Sizeof(bool(false)),
	}
	want := [...]uintptr{40, 0, 8, 12, 16, 20, 24, 28, 32, 36, 24, 0, 8, 12, 16, 4, 1}
	if got != want {
		t.Fatalf("SDL GPU readback ABI changed: got %v; want %v", got, want)
	}
}
