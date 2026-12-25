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

// Keep these values paired with the C header assertions in testdata/gpu/abi.c.
func TestGPUBlitABI(t *testing.T) {
	var _ func(*sdl.GPUCommandBuffer, *sdl.GPUBlitInfo) = gpuABI{}.blit
	var r sdl.GPUBlitRegion
	var i sdl.GPUBlitInfo
	var c sdl.FColor
	for _, check := range []struct {
		name      string
		got, want uintptr
	}{
		{"GPUBlitRegion size", unsafe.Sizeof(r), 32},
		{"GPUBlitRegion alignment", unsafe.Alignof(r), 8},
		{"GPUBlitInfo size", unsafe.Sizeof(i), 96},
		{"GPUBlitInfo alignment", unsafe.Alignof(i), 8},
		{"FColor size", unsafe.Sizeof(c), 16},
		{"FColor alignment", unsafe.Alignof(c), 4},
	} {
		if check.got != check.want {
			t.Errorf("SDL %s = %d; want %d", check.name, check.got, check.want)
		}
	}
	for _, field := range []struct {
		name                 string
		offset, size         uintptr
		wantOffset, wantSize uintptr
	}{
		{"GPUBlitRegion.Texture", unsafe.Offsetof(r.Texture), unsafe.Sizeof(r.Texture), 0, 8},
		{"GPUBlitRegion.MipLevel", unsafe.Offsetof(r.MipLevel), unsafe.Sizeof(r.MipLevel), 8, 4},
		{"GPUBlitRegion.LayerOrDepthPlane", unsafe.Offsetof(r.LayerOrDepthPlane), unsafe.Sizeof(r.LayerOrDepthPlane), 12, 4},
		{"GPUBlitRegion.X", unsafe.Offsetof(r.X), unsafe.Sizeof(r.X), 16, 4},
		{"GPUBlitRegion.Y", unsafe.Offsetof(r.Y), unsafe.Sizeof(r.Y), 20, 4},
		{"GPUBlitRegion.W", unsafe.Offsetof(r.W), unsafe.Sizeof(r.W), 24, 4},
		{"GPUBlitRegion.H", unsafe.Offsetof(r.H), unsafe.Sizeof(r.H), 28, 4},
		{"GPUBlitInfo.Source", unsafe.Offsetof(i.Source), unsafe.Sizeof(i.Source), 0, 32},
		{"GPUBlitInfo.Destination", unsafe.Offsetof(i.Destination), unsafe.Sizeof(i.Destination), 32, 32},
		{"GPUBlitInfo.LoadOp", unsafe.Offsetof(i.LoadOp), unsafe.Sizeof(i.LoadOp), 64, 4},
		{"GPUBlitInfo.ClearColor", unsafe.Offsetof(i.ClearColor), unsafe.Sizeof(i.ClearColor), 68, 16},
		{"GPUBlitInfo.FlipMode", unsafe.Offsetof(i.FlipMode), unsafe.Sizeof(i.FlipMode), 84, 4},
		{"GPUBlitInfo.Filter", unsafe.Offsetof(i.Filter), unsafe.Sizeof(i.Filter), 88, 4},
		{"GPUBlitInfo.Cycle", unsafe.Offsetof(i.Cycle), unsafe.Sizeof(i.Cycle), 92, 1},
		{"FColor.R", unsafe.Offsetof(c.R), unsafe.Sizeof(c.R), 0, 4},
		{"FColor.G", unsafe.Offsetof(c.G), unsafe.Sizeof(c.G), 4, 4},
		{"FColor.B", unsafe.Offsetof(c.B), unsafe.Sizeof(c.B), 8, 4},
		{"FColor.A", unsafe.Offsetof(c.A), unsafe.Sizeof(c.A), 12, 4},
	} {
		if field.offset != field.wantOffset || field.size != field.wantSize {
			t.Errorf("SDL %s offset and size = (%d, %d); want (%d, %d)",
				field.name, field.offset, field.size, field.wantOffset, field.wantSize)
		}
	}
}
