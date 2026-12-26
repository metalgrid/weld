package sdl3

import (
	"container/list"
	"image"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
)

const (
	// Leave room for the full scrolling workload. Bound string storage and
	// ink independently: short UTF-8 input can shape into multiple glyphs.
	gpuRetainedMaxEntries  = 1024
	gpuRetainedMaxBytes    = 64 * 1024
	gpuRetainedMaxVertices = 6 * 8192 // Six indices per atlas glyph quad.
)

type gpuRetainedKey struct {
	// Each live handle represents one actual face and effective size. The
	// entire cache is discarded before any font handle can be recycled.
	font *ttf.Font
	text string
}

type gpuRetainedText struct {
	key      gpuRetainedKey
	text     *ttf.Text
	vertices int
	frame    uint64

	width, height    int32 // Physical pixels; valid only after a successful measurement.
	measurementValid bool
}

// prepareRun is the mixed paint entry point. The standalone proof does not
// retain text across frames.
func (r *gpuAtlasResources) prepareRun(g *gpuAtlasGeometry, font *ttf.Font, run gpuAtlasRun, width, height uint32) error {
	return r.prepareAtlasRun(g, font, run, width, height, &r.retained)
}

func (g *gpuAtlasGeometry) appendRetained(entry *gpuRetainedText, run gpuAtlasRun, clip image.Rectangle, width, height uint32) error {
	if entry.vertices == 0 {
		return nil // This immutable text previously succeeded without ink.
	}
	// Never store the returned sequence. The retained text and its font
	// have not changed, so nil draw data on this ink-bearing run is an error.
	seq := ttf.GetGPUTextDrawData(entry.text)
	if seq == nil {
		return gpuFailure("get retained GPU atlas text draw data", sdl.GetError())
	}
	return g.appendRun(seq, run, clip, width, height)
}

// gpuRetainedCache belongs to one atlas engine. Only immutable text objects
// survive a frame; SDL_ttf owns their sequences and the referenced glyph slots.
type gpuRetainedCache struct {
	entries         map[gpuRetainedKey]*list.Element
	lru             list.List // Oldest first; this frame's texts are at the back.
	bytes, vertices int
	frame           uint64
}

// peek finds an entry without changing its frame or LRU position.
func (c *gpuRetainedCache) peek(key gpuRetainedKey) *gpuRetainedText {
	e := c.entries[key]
	if e == nil {
		return nil
	}
	return e.Value.(*gpuRetainedText)
}

func (c *gpuRetainedCache) get(key gpuRetainedKey) *gpuRetainedText {
	e := c.entries[key]
	if e == nil {
		return nil
	}
	entry := e.Value.(*gpuRetainedText)
	entry.frame = c.frame
	c.lru.MoveToBack(e)
	return entry
}

// add takes ownership only on success. If all remaining candidates are in
// use, the caller keeps the new text alive just for this frame instead.
func (c *gpuRetainedCache) add(key gpuRetainedKey, text *ttf.Text, vertices int) bool {
	if len(key.text) > gpuRetainedMaxBytes || vertices > gpuRetainedMaxVertices {
		return false
	}
	for len(c.entries) == gpuRetainedMaxEntries || c.bytes+len(key.text) > gpuRetainedMaxBytes ||
		c.vertices+vertices > gpuRetainedMaxVertices {
		oldest := c.lru.Front()
		if oldest.Value.(*gpuRetainedText).frame == c.frame {
			return false
		}
		c.remove(oldest)
	}
	if c.entries == nil {
		c.entries = make(map[gpuRetainedKey]*list.Element)
	}
	key.text = strings.Clone(key.text)
	entry := &gpuRetainedText{key: key, text: text, vertices: vertices, frame: c.frame}
	c.entries[key] = c.lru.PushBack(entry)
	c.bytes += len(key.text)
	c.vertices += vertices
	return true
}

func (c *gpuRetainedCache) remove(e *list.Element) {
	entry := c.lru.Remove(e).(*gpuRetainedText)
	delete(c.entries, entry.key)
	c.bytes -= len(entry.key.text)
	c.vertices -= entry.vertices
	ttf.DestroyText(entry.text)
}

// clear runs only between frames, before destroying the engine and its fonts.
func (c *gpuRetainedCache) clear() {
	for c.lru.Len() != 0 {
		c.remove(c.lru.Front())
	}
	c.entries = nil
}
