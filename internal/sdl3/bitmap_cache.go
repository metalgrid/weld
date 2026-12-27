package sdl3

import (
	"container/list"
	"fmt"
)

// A frame borrows pixels until upload. The cache keeps only native handles,
// content identities and byte counts, never the application's pixel slices.
type bitmapSource struct {
	width, height int
	rgba          []byte
}

type bitmapFrame struct {
	sources map[[32]byte]bitmapSource
	bytes   int64
}

func (f *bitmapFrame) add(key [32]byte, src bitmapSource, limit int64) error {
	if _, ok := f.sources[key]; ok {
		return nil
	}
	n := int64(len(src.rgba))
	if n > limit-f.bytes {
		return fmt.Errorf("sdl3: visible images exceed the %d-byte texture budget", limit)
	}
	if f.sources == nil {
		f.sources = make(map[[32]byte]bitmapSource)
	}
	f.sources[key] = src
	f.bytes += n
	return nil
}

type bitmapEntry[T any] struct {
	key     [32]byte
	bytes   int64
	texture T
}

type bitmapCache[T any] struct {
	entries map[[32]byte]*list.Element
	lru     list.List
	bytes   int64
	uploads uint64
}

// prepare runs once per image frame after the previous submission completes.
// Move hits ahead of all eviction candidates before uploading any misses.
func (c *bitmapCache[T]) prepare(frame bitmapFrame, limit int64, upload func(bitmapSource) (T, error), release func(T)) error {
	if len(frame.sources) == 0 {
		return nil
	}
	missing := frame.bytes
	for key := range frame.sources {
		if e := c.entries[key]; e != nil {
			c.lru.MoveToFront(e)
			missing -= e.Value.(bitmapEntry[T]).bytes
		}
	}
	for c.bytes > limit-missing {
		c.evict(release)
	}
	if c.entries == nil {
		c.entries = make(map[[32]byte]*list.Element)
	}
	for key, src := range frame.sources {
		if c.entries[key] != nil {
			continue
		}
		texture, err := upload(src)
		if err != nil {
			return err
		}
		n := int64(len(src.rgba))
		c.uploads++
		c.entries[key] = c.lru.PushFront(bitmapEntry[T]{key, n, texture})
		c.bytes += n
	}
	return nil
}

func (c *bitmapCache[T]) texture(key [32]byte) T {
	return c.entries[key].Value.(bitmapEntry[T]).texture
}

func (c *bitmapCache[T]) evict(release func(T)) {
	entry := c.lru.Remove(c.lru.Back()).(bitmapEntry[T])
	delete(c.entries, entry.key)
	c.bytes -= entry.bytes
	release(entry.texture)
}

func (c *bitmapCache[T]) clear(release func(T)) {
	for c.lru.Len() != 0 {
		c.evict(release)
	}
	c.entries = nil
}
