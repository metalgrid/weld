package sdl3

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func (r gpuProbeResult) writePNG(path string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("sdl3 gpu: create fresh readback PNG: %w", err)
	}

	encodeErr := png.Encode(file, r.first)
	if err := errors.Join(encodeErr, file.Close()); err != nil {
		// Exclusive creation succeeded, so only this failed output needs cleanup.
		return fmt.Errorf("sdl3 gpu: write readback PNG %q: %w", path, errors.Join(err, os.Remove(path)))
	}
	return nil
}

func TestGPUReadbackPNG(t *testing.T) {
	result := gpuProbeResult{first: image.NewRGBA(image.Rect(0, 0, 2, 1))}
	t.Run("creates a private PNG", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "readback.png")
		if err := result.writePNG(path); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("readback PNG mode = %04o; want 0600", mode)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if got.Bounds() != result.first.Bounds() {
			t.Fatalf("readback PNG bounds = %v; want %v", got.Bounds(), result.first.Bounds())
		}
	})

	t.Run("preserves existing files and symlinks", func(t *testing.T) {
		dir := t.TempDir()
		existing := filepath.Join(dir, "existing.png")
		if err := os.WriteFile(existing, []byte("keep me"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := result.writePNG(existing); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("expected existing file refusal, got %v", err)
		}
		missing := filepath.Join(dir, "missing.png")
		for _, target := range []string{existing, missing} {
			link := target + ".link"
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			if err := result.writePNG(link); !errors.Is(err, fs.ErrExist) {
				t.Fatalf("expected symlink refusal, got %v", err)
			}
			if got, err := os.Readlink(link); err != nil || got != target {
				t.Fatalf("symlink changed: target = %q, error = %v", got, err)
			}
		}
		if got, err := os.ReadFile(existing); err != nil || string(got) != "keep me" {
			t.Fatalf("existing file changed: contents = %q, error = %v", got, err)
		}
		if _, err := os.Lstat(missing); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("dangling symlink target should not be created, got %v", err)
		}
	})

	t.Run("removes failed output", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "readback.png")
		invalid := gpuProbeResult{first: image.NewRGBA(image.Rectangle{})}
		if err := invalid.writePNG(path); err == nil {
			t.Fatal("expected encoding an empty image to fail")
		}
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("failed output should be absent, got %v", err)
		}
	})
}
