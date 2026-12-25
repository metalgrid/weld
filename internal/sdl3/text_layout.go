package sdl3

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
)

const (
	maxTextLayoutBytes = 4096
	// SDL_ttf's point search computes weighted distances in C int arithmetic.
	maxTextLayoutPixels = 1 << 20
)

type textCluster struct {
	start, end int // Half-open UTF-8 byte range.
	rect       sdl.Rect
}

// textLayout is a Go-owned snapshot of text-local pixel geometry. SDL_ttf's
// shaping clusters are not Unicode graphemes or general editing boundaries.
type textLayout struct {
	width, height int32
	clusters      []textCluster
	byteLen       int
	endCaret      sdl.Rect
	hits          []int
}

// probeTextLayout borrows a live font on its owning OS thread. The caller must
// keep that thread pinned; the font and SDL_ttf lifecycle remain with the caller.
// This proof covers one unwrapped LTR line in a limited repertoire: printable
// ASCII, Latin letters, the Combining Diacritical Marks block, and private-use
// glyphs (including the embedded icons). It does not resolve bidirectional text.
// Each supplied point produces a byte offset in hits, in the same order.
// Another font or SDL_ttf build can produce different cluster boundaries.
func probeTextLayout(font *ttf.Font, value string, points ...sdl.Point) (textLayout, error) {
	// On the verified SDL_ttf 3.2.2 host, CreateText takes an 8-byte size_t,
	// and the substring APIs write a 36-byte TTF_SubString (rect at byte 20).
	// The pinned Go binding uses uint64 and the matching inline sdl.Rect.
	if strconv.IntSize != 64 {
		return textLayout{}, errors.New("sdl3: text layout requires a 64-bit size_t binding")
	}
	if font == nil {
		return textLayout{}, errors.New("sdl3: text layout requires a font")
	}
	if len(value) > maxTextLayoutBytes {
		return textLayout{}, fmt.Errorf("sdl3: text layout exceeds %d bytes", maxTextLayoutBytes)
	}
	if !utf8.ValidString(value) {
		return textLayout{}, errors.New("sdl3: text layout requires valid UTF-8")
	}
	for _, r := range value {
		if !(r >= ' ' && r <= '~' || unicode.IsLetter(r) && unicode.Is(unicode.Latin, r) ||
			r >= '\u0300' && r <= '\u036f' || unicode.Is(unicode.Co, r)) {
			return textLayout{}, fmt.Errorf("sdl3: text layout does not support %U in its single-line LTR repertoire", r)
		}
	}
	for _, p := range points {
		if p.X < -maxTextLayoutPixels || p.X > maxTextLayoutPixels || p.Y < -maxTextLayoutPixels || p.Y > maxTextLayoutPixels {
			return textLayout{}, errors.New("sdl3: text layout point is outside the supported pixel range")
		}
	}
	if dir := ttf.GetFontDirection(font); dir != ttf.DirectionInvalid && dir != ttf.DirectionLtr {
		return textLayout{}, errors.New("sdl3: text layout requires a default or LTR font direction")
	}

	text := ttf.CreateText(nil, font, value, uint64(len(value)))
	if text == nil {
		return textLayout{}, fmt.Errorf("sdl3: create layout text: %s", sdl.GetError())
	}
	defer ttf.DestroyText(text)

	layout := textLayout{byteLen: len(value)}
	if !ttf.GetTextSize(text, &layout.width, &layout.height) {
		return textLayout{}, fmt.Errorf("sdl3: measure layout text: %s", sdl.GetError())
	}
	if layout.width < 0 || layout.width > maxTextLayoutPixels || layout.height < 0 || layout.height > maxTextLayoutPixels {
		return textLayout{}, errors.New("sdl3: text layout size is outside the supported pixel range")
	}
	if err := layout.readClusters(text, value); err != nil {
		return textLayout{}, err
	}
	for _, p := range points {
		offset, err := layout.hitOffset(text, p)
		if err != nil {
			return textLayout{}, err
		}
		layout.hits = append(layout.hits, offset)
	}
	return layout, nil
}

func (l *textLayout) readClusters(text *ttf.Text, value string) error {
	// In 3.2.2, empty text has no clusters and GetTextSize returns 0×0,
	// unlike GetStringSize, which reports the font height for empty text.
	if l.byteLen == 0 {
		return nil
	}
	var sub ttf.SubString
	if !ttf.GetTextSubString(text, 0, &sub) {
		return fmt.Errorf("sdl3: read first layout cluster: %s", sdl.GetError())
	}
	// Each cluster must consume at least one byte and cover the input in order.
	for start := 0; start < l.byteLen; {
		length := int(sub.Length)
		if int(sub.Offset) != start || length <= 0 || length > l.byteLen-start ||
			(start+length < l.byteLen && !utf8.RuneStart(value[start+length])) ||
			!supportedLayoutSubstring(sub) {
			return fmt.Errorf("sdl3: unsupported native layout cluster at byte %d", start)
		}
		end := start + length
		l.clusters = append(l.clusters, textCluster{start: start, end: end, rect: sub.Rect})
		start = end
		if start < l.byteLen {
			var next ttf.SubString
			if !ttf.GetNextTextSubString(text, &sub, &next) {
				return fmt.Errorf("sdl3: read next layout cluster: %s", sdl.GetError())
			}
			sub = next
		}
	}
	// Query the text endpoint directly: iteration may also expose a separate
	// line-end record. The endpoint isn't necessarily at the measured width.
	if !ttf.GetTextSubString(text, int32(l.byteLen), &sub) {
		return fmt.Errorf("sdl3: read layout endpoint: %s", sdl.GetError())
	}
	if int(sub.Offset) != l.byteLen || sub.Length != 0 || sub.Rect.W != 0 ||
		sub.Flags&ttf.SubStringTextEnd == 0 || !supportedLayoutSubstring(sub) {
		return errors.New("sdl3: unsupported native layout endpoint")
	}
	l.endCaret = sub.Rect
	return nil
}

func supportedLayoutSubstring(sub ttf.SubString) bool {
	dir := ttf.Direction(sub.Flags & ttf.SubStringDirectionMask)
	r := sub.Rect
	return sub.LineIndex == 0 && (dir == ttf.DirectionInvalid || dir == ttf.DirectionLtr) &&
		r.X >= -maxTextLayoutPixels && r.X <= maxTextLayoutPixels && r.Y >= -maxTextLayoutPixels && r.Y <= maxTextLayoutPixels &&
		r.W >= 0 && r.W <= maxTextLayoutPixels && r.H >= 0 && r.H <= maxTextLayoutPixels
}

func (l textLayout) clusterAt(offset int) (textCluster, bool) {
	i, found := slices.BinarySearchFunc(l.clusters, offset, func(c textCluster, offset int) int {
		return cmp.Compare(c.start, offset)
	})
	if !found {
		return textCluster{}, false
	}
	return l.clusters[i], true
}

// caretAt answers only for exact cluster boundaries, including the text end.
// A byte inside a rune or shaping cluster is not rounded to a caret stop.
func (l textLayout) caretAt(offset int) (sdl.Rect, error) {
	if offset == l.byteLen {
		return l.endCaret, nil
	}
	if cluster, ok := l.clusterAt(offset); ok {
		r := cluster.rect
		r.W = 0
		return r, nil
	}
	return sdl.Rect{}, fmt.Errorf("sdl3: byte offset %d is not a layout cluster boundary", offset)
}

func (l textLayout) hitOffset(text *ttf.Text, point sdl.Point) (int, error) {
	if l.byteLen == 0 {
		return 0, nil
	}
	var sub ttf.SubString
	if !ttf.GetTextSubStringForPoint(text, point.X, point.Y, &sub) {
		return 0, fmt.Errorf("sdl3: hit layout text: %s", sdl.GetError())
	}
	if !supportedLayoutSubstring(sub) {
		return 0, errors.New("sdl3: unsupported native layout point hit")
	}
	if int(sub.Offset) == l.byteLen && sub.Length == 0 && sub.Flags&(ttf.SubStringLineEnd|ttf.SubStringTextEnd) != 0 {
		return l.byteLen, nil
	}
	cluster, ok := l.clusterAt(int(sub.Offset))
	if !ok || int(sub.Length) != cluster.end-cluster.start || sub.Rect != cluster.rect {
		return 0, errors.New("sdl3: native layout point hit did not match a cluster")
	}
	// SDL chooses the nearest cluster. The proof maps its left half to the
	// leading byte and its right half (including a tie) to the trailing byte.
	if 2*(point.X-cluster.rect.X) < cluster.rect.W {
		return cluster.start, nil
	}
	return cluster.end, nil
}
