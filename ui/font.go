package ui

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"reflect"
	"strings"

	"github.com/metalgrid/weld/internal/fontasset"
	"golang.org/x/image/font/sfnt"
)

type fontHandle = fontasset.Handle

// Font is an immutable, comparable handle to a single font. Its zero value is
// invalid. Create fonts with LoadFontFS.
type Font struct{ fontHandle }

const defaultMaxFontBytes = 16 << 20

// FontLimits bounds the size of one font file, not parser working memory.
// A zero MaxBytes selects 16 MiB. Negative limits are invalid.
type FontLimits struct {
	MaxBytes int64
}

// LoadFontFS loads a trusted single TrueType or OpenType font from an
// application file system. It checks the contents, not the extension, using
// sfnt or a CFF2 container check; it is not a sanitizer for untrusted fonts.
// Font collections are not supported.
//
// Use a slash-separated file name without a colon, backslash, NUL, empty
// component, "." or "..". Weld opens and closes the file once and does not
// retain the file system. Pass at most one limit set.
func LoadFontFS(assets fs.FS, name string, limits ...FontLimits) (Font, error) {
	var limit FontLimits
	switch len(limits) {
	case 0:
	case 1:
		limit = limits[0]
	default:
		return Font{}, errors.New("ui: expected at most one font limit set")
	}
	if limit.MaxBytes < 0 {
		return Font{}, errors.New("ui: font byte limit must not be negative")
	}
	value := reflect.ValueOf(assets)
	if assets == nil || (value.Kind() == reflect.Pointer && value.IsNil()) {
		return Font{}, fmt.Errorf("ui: missing font file system: %w", fs.ErrInvalid)
	}
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, ":\\\x00") {
		return Font{}, fmt.Errorf("ui: invalid font file name: %w", fs.ErrInvalid)
	}
	data, err := limit.readAsset(assets, name)
	if err != nil {
		return Font{}, fmt.Errorf("ui: read font %q: %w", name, err)
	}
	if bytes.HasPrefix(data, []byte("ttcf")) {
		return Font{}, fmt.Errorf("ui: load font %q: font collections are not supported", name)
	}
	if _, err := sfnt.Parse(data); err != nil && !validCFF2Container(data) {
		return Font{}, fmt.Errorf("ui: parse font %q: %w", name, err)
	}
	return Font{fontHandle: fontasset.New(data)}, nil
}

func (l FontLimits) readAsset(assets fs.FS, name string) (_ []byte, err error) {
	file, err := assets.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	// Read one extra byte to detect oversized files without trusting Stat's
	// size or overflowing the read limit or slice length.
	maxBytes := min(cmp.Or(l.MaxBytes, defaultMaxFontBytes), math.MaxInt-1)
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("exceeds the %d-byte limit", maxBytes)
	}
	return data, nil
}
