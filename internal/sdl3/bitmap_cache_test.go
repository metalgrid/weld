package sdl3

import (
	"errors"
	"testing"
)

func TestBitmapCache(t *testing.T) {
	var cache bitmapCache[int]
	a, b, c, d := [32]byte{1}, [32]byte{2}, [32]byte{3}, [32]byte{4}
	uploads, releases := 0, 0
	closed := map[int]bool{}
	closeTexture := func(texture int) {
		if texture == 0 || closed[texture] {
			t.Fatalf("unexpected release %d", texture)
		}
		closed[texture] = true
		releases++
	}
	uploadErr := errors.New("upload failed")
	load := func(src bitmapSource) (int, error) {
		uploads++
		if src.rgba[0] == d[0] {
			return 0, uploadErr
		}
		return uploads, nil
	}
	request := func(keys ...[32]byte) error {
		frame := bitmapFrame{}
		for _, key := range keys {
			if err := frame.add(key, bitmapSource{1, 1, []byte{key[0], 0, 0, 255}}, 8); err != nil {
				return err
			}
		}
		return cache.prepare(frame, 8, load, closeTexture)
	}
	if err := request(a, a, b); err != nil {
		t.Fatal(err)
	}
	if uploads != 2 || cache.bytes != 8 || cache.texture(a) == cache.texture(b) {
		t.Fatal("wrong resident set")
	}
	first := cache.texture(a)
	second := cache.texture(b)
	if err := request(c, a, b); err == nil || uploads != 2 || releases != 0 {
		t.Fatal("over-budget frame changed residency")
	}
	if err := request(c, a); err != nil {
		t.Fatal(err)
	}
	if uploads != 3 || cache.texture(a) != first || !closed[second] || closed[first] {
		t.Fatal("evicted a visible texture")
	}
	if err := request(d, a); !errors.Is(err, uploadErr) || cache.bytes != 4 || cache.texture(a) != first {
		t.Fatal("failed upload polluted cache")
	}
	if err := request(a); err != nil || uploads != 4 {
		t.Fatal("unnecessary retry")
	}
	cache.clear(closeTexture)
	cache.clear(closeTexture)
	if cache.bytes != 0 || releases != 3 {
		t.Fatal("teardown left a texture resident")
	}
}
