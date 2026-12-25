package css

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// ReloadFiles reads one trusted local regular file for base and for each theme,
// then compiles and publishes both variants as Reload does. Each call rereads
// all three paths. Reads are serialized with other Reloader writers, but not
// with edits to the files themselves. Failure leaves the snapshot unchanged.
func (r *Reloader) ReloadFiles(base, light, dark string) error {
	r.writers.Lock()
	defer r.writers.Unlock()

	sources, err := ReadThemeFiles(base, light, dark)
	if err != nil {
		return err
	}
	return r.reloadLocked(sources[:1], sources[1:2], sources[2:])
}

// ReadThemeFiles captures the bytes of three trusted local regular files in
// base, light, dark order, using the paths as source names. It rejects files
// larger than MaxSourceBytes and returns a zero array on failure.
func ReadThemeFiles(base, light, dark string) ([3]Source, error) {
	var sources [3]Source
	for i, input := range [...]struct {
		role string
		path stylesheetPath
	}{
		{"base", stylesheetPath(base)},
		{"light", stylesheetPath(light)},
		{"dark", stylesheetPath(dark)},
	} {
		source, err := input.path.read()
		if err != nil {
			return [3]Source{}, fmt.Errorf("css: reload %s file: %w", input.role, err)
		}
		sources[i] = source
	}
	return sources, nil
}

type stylesheetPath string

func (path stylesheetPath) read() (_ Source, err error) {
	// Reject special files before opening: opening a named pipe can block.
	info, err := os.Stat(string(path))
	if err != nil {
		return Source{}, err
	}
	if !info.Mode().IsRegular() {
		return Source{}, fmt.Errorf("%q is not a regular file", path)
	}
	file, err := os.Open(string(path))
	if err != nil {
		return Source{}, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	info, err = file.Stat()
	if err != nil {
		return Source{}, err
	}
	if !info.Mode().IsRegular() {
		return Source{}, fmt.Errorf("%q is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxSourceBytes+1))
	if err != nil {
		return Source{}, err
	}
	if len(data) > MaxSourceBytes {
		return Source{}, fmt.Errorf("%q exceeds the %d-byte source limit", path, MaxSourceBytes)
	}
	return Source{Name: string(path), Text: string(data)}, nil
}
