package sdl3

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

type pathCrossing struct {
	x     float32
	delta int
}

// coverage samples the same 8×8 lattice as the shader. Sort crossings once
// per sample row and accumulate spans, not separately blended triangles.
func (d *pathDraw) coverage(x, y int, counts []byte, scratch []pathCrossing) {
	clear(counts)
	block := d.frame.data[d.base:]
	header := block[(y-int(d.clip.Y))/pathBandHeight]
	edges := block[int(header[0]):int(header[0]+header[1])]
	for j := range 8 {
		sample := float32(y) + (float32(j)+0.5)/8
		hits := scratch[:0]
		for _, e := range edges {
			if sample < min(e[1], e[3]) || sample >= max(e[1], e[3]) {
				continue
			}
			delta := 1
			if e[3] < e[1] {
				delta = -1
				e[0], e[1], e[2], e[3] = e[2], e[3], e[0], e[1]
			}
			at := e[0] + float32((sample-e[1])/(e[3]-e[1])*(e[2]-e[0]))
			hits = append(hits, pathCrossing{at, delta})
		}
		slices.SortFunc(hits, func(a, b pathCrossing) int { return cmp.Compare(a.x, b.x) })
		previous, winding := 0, 0
		for _, hit := range hits {
			stop := min(len(counts)*8, max(0, int(math.Ceil((float64(hit.x)-float64(x))*8-0.5))))
			if winding != 0 && (!d.evenOdd || winding&1 != 0) {
				for previous < stop {
					n := min(8-previous%8, stop-previous)
					counts[previous/8] += byte(n)
					previous += n
				}
			}
			previous = stop
			winding += hit.delta
		}
	}
}

func (p *Platform) renderPath(d *pathDraw) error {
	if !sdl.SetRenderClipRect(p.renderer, &d.clip) {
		return fmt.Errorf("sdl3: clip path: %s", sdl.GetError())
	}
	const tileWidth = 1024
	width := min(tileWidth, d.clip.W)
	tile := sdl.CreateTexture(p.renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessStreaming, width, pathBandHeight)
	if tile == nil {
		return fmt.Errorf("sdl3: create path tile: %s", sdl.GetError())
	}
	defer sdl.DestroyTexture(tile)
	if !sdl.SetTextureBlendMode(tile, sdl.BlendModeBlendPremultiplied) || !sdl.SetTextureScaleMode(tile, sdl.ScaleModeNearest) {
		return fmt.Errorf("sdl3: configure path tile: %s", sdl.GetError())
	}
	var counts [tileWidth]byte
	var scratch []pathCrossing
	c := d.color
	for y := d.clip.Y; y < d.clip.Y+d.clip.H; {
		rows := min(pathBandHeight, d.clip.Y+d.clip.H-y)
		b := d.frame.data[int(d.base)+int(y-d.clip.Y)/pathBandHeight]
		scratch = slices.Grow(scratch[:0], int(b[1]))
		for x := int32(b[2]); x < int32(b[3]); {
			cols := min(width, int32(b[3])-x)
			rect := sdl.Rect{W: cols, H: rows}
			var data unsafe.Pointer
			var pitch int32
			if !sdl.LockTexture(tile, &rect, &data, &pitch) {
				return fmt.Errorf("sdl3: lock path tile: %s", sdl.GetError())
			}
			for j := range rows {
				row := unsafe.Slice((*byte)(unsafe.Add(data, int(j)*int(pitch))), int(cols)*4)
				d.coverage(int(x), int(y+j), counts[:cols], scratch)
				for i, n := range counts[:cols] {
					a := int(n) * int(c.A)
					for k, v := range [...]byte{c.R, c.G, c.B, 255} {
						row[i*4+k] = byte((int(v)*a + 8160) / 16320)
					}
				}
			}
			sdl.UnlockTexture(tile)
			src := sdl.FRect{W: float32(cols), H: float32(rows)}
			dst := sdl.FRect{X: float32(x), Y: float32(y), W: src.W, H: src.H}
			if !sdl.RenderTexture(p.renderer, tile, &src, &dst) {
				return fmt.Errorf("sdl3: draw path tile: %s", sdl.GetError())
			}
			x += cols
		}
		y += rows
	}
	return nil
}
