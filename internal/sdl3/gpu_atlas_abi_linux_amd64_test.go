package sdl3

import (
	"testing"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
)

// Keep these values paired with the header assertions in testdata/gpu/atlas_abi.c.
func TestGPUAtlasABI(t *testing.T) {
	var s ttf.GPUAtlasDrawSequence
	var p sdl.FPoint
	got := [...]uintptr{
		unsafe.Sizeof(s), unsafe.Alignof(s), unsafe.Offsetof(s.AtlasTexture),
		unsafe.Offsetof(s.XY), unsafe.Offsetof(s.UV), unsafe.Offsetof(s.NumVertices),
		unsafe.Offsetof(s.Indices), unsafe.Offsetof(s.NumIndices), unsafe.Offsetof(s.ImageType), unsafe.Offsetof(s.Next),
		unsafe.Sizeof(s.NumVertices), unsafe.Sizeof(*s.Indices), unsafe.Sizeof(s.NumIndices), unsafe.Sizeof(s.ImageType),
		unsafe.Sizeof(p), unsafe.Alignof(p), unsafe.Offsetof(p.X), unsafe.Offsetof(p.Y),
	}
	want := [...]uintptr{56, 8, 0, 8, 16, 24, 32, 40, 44, 48, 4, 4, 4, 4, 8, 4, 0, 4}
	if got != want {
		t.Fatalf("SDL_ttf GPU atlas ABI changed: got %v; want %v", got, want)
	}
	if got := [...]ttf.ImageType{ttf.ImageInvalid, ttf.ImageAlpha, ttf.ImageColor, ttf.ImageSDF}; got != [...]ttf.ImageType{0, 1, 2, 3} {
		t.Fatalf("SDL_ttf GPU atlas image types changed: %v", got)
	}
}
