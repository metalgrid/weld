package css

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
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
	return (ThemeFiles{Base: base, Light: light, Dark: dark}).Read()
}

// ThemeFiles selects the application file system or, for LoadFileTheme only,
// trusted host paths when FS is nil.
type ThemeFiles struct {
	FS                fs.FS
	Base, Light, Dark string
}

// Read checks all application names before opening the first file.
func (f ThemeFiles) Read() ([3]Source, error) {
	inputs := [...]struct{ role, path string }{{"base", f.Base}, {"light", f.Light}, {"dark", f.Dark}}
	if f.FS != nil {
		for _, input := range inputs {
			if input.path == "." || !fs.ValidPath(input.path) || strings.ContainsAny(input.path, ":\\\x00") {
				return [3]Source{}, fmt.Errorf("css: invalid %s file name: %w", input.role, fs.ErrInvalid)
			}
		}
	}
	var sources [3]Source
	for i, input := range inputs {
		source, err := f.read(input.path)
		if err != nil {
			return [3]Source{}, fmt.Errorf("css: reload %s file: %w", input.role, err)
		}
		sources[i] = source
	}
	return sources, nil
}

func (f ThemeFiles) read(path string) (_ Source, err error) {
	// Reject special files before opening when possible. fs.Stat on a plain
	// fs.FS would open the file twice and could hide the first close error.
	var file fs.File
	var stat func(string) (fs.FileInfo, error)
	if f.FS == nil {
		stat = os.Stat
	} else if s, ok := f.FS.(fs.StatFS); ok {
		stat = s.Stat
	}
	if stat != nil {
		info, err := stat(path)
		if err != nil {
			return Source{}, err
		}
		if !info.Mode().IsRegular() {
			return Source{}, fmt.Errorf("%q is not a regular file", path)
		}
	}
	if f.FS == nil {
		file, err = os.Open(path)
	} else {
		file, err = f.FS.Open(path)
	}
	if err != nil {
		return Source{}, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	info, err := file.Stat()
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
	return Source{Name: path, Text: string(data)}, nil
}
