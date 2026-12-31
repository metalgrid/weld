package sdl3

import (
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/ui"
)

func resolveBitmap(c ui.PaintCommand) (*imageasset.Pixels, image.Rectangle, error) {
	if c.Image == nil || c.Image.Filter > ui.FilterNearest {
		return nil, image.Rectangle{}, errors.New("invalid image or filter")
	}
	p, source := imageasset.Resolve(c.Image.Image)
	if p == nil || source.Empty() {
		return nil, image.Rectangle{}, errors.New("invalid image source")
	}
	r := c.Rect
	if !(r.X+r.Width > r.X && r.Y+r.Height > r.Y && r.X+r.Width <= math.MaxFloat32 && r.Y+r.Height <= math.MaxFloat32) {
		return nil, image.Rectangle{}, errors.New("invalid image destination")
	}
	return p, source, nil
}

func bitmapClip(c ui.PaintCommand, viewport sdl.Rect) sdl.Rect {
	r := c.Rect
	left, top := max(r.X, 0), max(r.Y, 0)
	right, bottom := min(r.X+r.Width, float32(viewport.W)), min(r.Y+r.Height, float32(viewport.H))
	if cell := imageasset.TileOf(&c); cell != nil {
		left, top = max(cell.Left, 0), max(cell.Top, 0)
		right, bottom = min(cell.Right, float32(viewport.W)), min(cell.Bottom, float32(viewport.H))
	}
	if clip := c.Clip; clip != nil {
		x, y, x2, y2 := clip.X, clip.Y, clip.X+clip.Width, clip.Y+clip.Height
		if cell := imageasset.TileOf(&c); cell != nil && cell.Mask != nil {
			// Match the border viewport at fractional cuts. The cell itself
			// already limits the draw to the exact border interior.
			box := rendererClip(*clip)
			x, y = float32(box.X), float32(box.Y)
			x2, y2 = x+float32(box.W), y+float32(box.H)
		}
		left, top = max(left, x), max(top, y)
		right, bottom = min(right, x2), min(bottom, y2)
	}
	if !(right > left && bottom > top) {
		return sdl.Rect{}
	}
	edge := func(v float32) int32 { return int32(math.Ceil(float64(v) - 0.5)) }
	x, y := edge(left), edge(top)
	return sdl.Rect{X: x, Y: y, W: edge(right) - x, H: edge(bottom) - y}
}

func (p *Platform) prepareBitmaps(commands []ui.PaintCommand, viewport *sdl.Rect) error {
	var haveViewport bool
	var frame bitmapFrame
	for i := range commands {
		if commands[i].Type != ui.PaintImage {
			continue
		}
		pixels, _, err := resolveBitmap(commands[i])
		if err != nil {
			return fmt.Errorf("sdl3: image command %d: %w", i, err)
		}
		if !haveViewport {
			if !sdl.GetRenderViewport(p.renderer, viewport) {
				return fmt.Errorf("sdl3: get image viewport: %s", sdl.GetError())
			}
			haveViewport = true
		}
		if clip := bitmapClip(commands[i], *viewport); clip.W <= 0 || clip.H <= 0 {
			continue
		}
		if err := frame.add(pixels.ID, bitmapSource{pixels.Width, pixels.Height, pixels.RGBA}, p.imageCacheBytes); err != nil {
			return err
		}
	}
	return p.bitmaps.prepare(frame, p.imageCacheBytes, p.uploadBitmap, sdl.DestroyTexture)
}

func (p *Platform) uploadBitmap(src bitmapSource) (*sdl.Texture, error) {
	if src.width > math.MaxInt32/4 || src.height > math.MaxInt32 {
		return nil, errors.New("sdl3: image exceeds SDL texture or row pitch limits")
	}
	texture := sdl.CreateTexture(p.renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessStatic, int32(src.width), int32(src.height))
	if texture == nil {
		return nil, fmt.Errorf("sdl3: create %dx%d image texture: %s", src.width, src.height, sdl.GetError())
	}
	if !sdl.SetTextureBlendMode(texture, sdl.BlendModeBlendPremultiplied) || !sdl.UpdateTexture(texture, nil, unsafe.Pointer(unsafe.SliceData(src.rgba)), int32(src.width*4)) {
		err := fmt.Errorf("sdl3: upload image: %s", sdl.GetError())
		sdl.DestroyTexture(texture)
		return nil, err
	}
	return texture, nil
}

func (p *Platform) renderBitmap(c ui.PaintCommand, viewport sdl.Rect) error {
	clip := bitmapClip(c, viewport)
	if clip.W <= 0 || clip.H <= 0 {
		return nil
	}
	if cell := imageasset.TileOf(&c); cell != nil && cell.Mask != nil {
		return p.renderMaskedBitmap(c, clip, *cell.Mask)
	}
	return p.renderBitmapRegion(c, clip, nil)
}

func (p *Platform) renderBitmapRegion(c ui.PaintCommand, clip sdl.Rect, mask *bitmapCorners) error {
	if !sdl.SetRenderClipRect(p.renderer, &clip) {
		return fmt.Errorf("sdl3: set image clip: %s", sdl.GetError())
	}
	pixels, source := imageasset.Resolve(c.Image.Image)
	texture := p.bitmaps.texture(pixels.ID)
	mode := sdl.ScaleModeLinear
	if c.Image.Filter == ui.FilterNearest {
		mode = sdl.ScaleModeNearest
	}
	src := sdl.FRect{X: float32(source.Min.X), Y: float32(source.Min.Y), W: float32(source.Dx()), H: float32(source.Dy())}
	dst := sdl.FRect{X: c.Rect.X, Y: c.Rect.Y, W: c.Rect.Width, H: c.Rect.Height}
	software := sdl.GetRendererName(p.renderer) == "software"
	if mask != nil || software && needsSoftwareSampling(dst, src) {
		return p.sampleBitmap(c, pixels, source, clip, mask)
	}
	if !sdl.SetTextureScaleMode(texture, mode) {
		return fmt.Errorf("sdl3: set image filter: %s", sdl.GetError())
	}
	if !software && (imageasset.TileOf(&c) != nil || mode == sdl.ScaleModeLinear && (source.Dx() != pixels.Width || source.Dy() != pixels.Height)) {
		return p.renderClampedRegion(texture, src, dst, clip)
	}
	if !sdl.RenderTexture(p.renderer, texture, &src, &dst) {
		return fmt.Errorf("sdl3: draw image: %s", sdl.GetError())
	}
	return nil
}

// Hardware samplers clamp to the texture, not the source rectangle. Hold
// the outer half-texel strips at the nearest center to exclude atlas neighbors.
// SDL's software blitter already clamps to the source rectangle.
func (p *Platform) renderClampedRegion(texture *sdl.Texture, src, dst sdl.FRect, clip sdl.Rect) error {
	axis := func(start, length, origin, span, extent float32) ([4]float32, [4]float32) {
		inset := span / (2 * length)
		a, b := (start+0.5)/extent, (start+length-0.5)/extent
		return [4]float32{origin, origin + inset, origin + span - inset, origin + span}, [4]float32{a, a, b, b}
	}
	x, u := axis(src.X, src.W, dst.X, dst.W, float32(texture.W))
	y, v := axis(src.Y, src.H, dst.Y, dst.H, float32(texture.H))
	// The rasterizer can round a vertex onto a pixel center. Extend
	// the constant UV strips to cover every center owned by the scissor.
	x[0], x[3] = min(x[0], float32(clip.X)), max(x[3], float32(clip.X+clip.W))
	y[0], y[3] = min(y[0], float32(clip.Y)), max(y[3], float32(clip.Y+clip.H))
	var vertices [16]sdl.Vertex
	var indices [54]int32
	for row := range 4 {
		for col := range 4 {
			i := int32(row*4 + col)
			vertices[i] = sdl.Vertex{Position: sdl.FPoint{X: x[col], Y: y[row]}, Color: sdl.FColor{R: 1, G: 1, B: 1, A: 1}, TexCoord: sdl.FPoint{X: u[col], Y: v[row]}}
			if row < 3 && col < 3 {
				copy(indices[(row*3+col)*6:], []int32{i, i + 1, i + 5, i, i + 5, i + 4})
			}
		}
	}
	if !sdl.RenderGeometry(p.renderer, texture, vertices[:], indices[:]) {
		return fmt.Errorf("sdl3: draw image region: %s", sdl.GetError())
	}
	return nil
}
