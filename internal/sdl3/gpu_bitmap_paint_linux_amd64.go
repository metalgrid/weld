package sdl3

import (
	"cmp"
	"fmt"
	"math"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/ui"
)

func (r *gpuPaintRenderer) bitmapLimit() int64 {
	return cmp.Or(r.imageCacheBytes, defaultImageCacheBytes)
}

// Gather the visible roots before any resize, upload or terminal GPU work.
func (r *gpuPaintRenderer) bitmapFrame(draws []gpuPaintDraw) (bitmapFrame, error) {
	var frame bitmapFrame
	for i := range draws {
		if draw := draws[i].bitmap; draw != nil {
			p, _ := imageasset.Resolve(draw.Image)
			if len(p.RGBA) > math.MaxUint32 {
				return bitmapFrame{}, fmt.Errorf("sdl3 gpu: image %dx%d exceeds the transfer buffer limit", p.Width, p.Height)
			}
			if err := frame.add(p.ID, bitmapSource{p.Width, p.Height, p.RGBA}, r.bitmapLimit()); err != nil {
				return bitmapFrame{}, err
			}
		}
	}
	for _, src := range frame.sources {
		if err := r.abi.checkBitmapSize(r.frame.device, src); err != nil {
			return bitmapFrame{}, err
		}
	}
	return frame, nil
}

func (r *gpuPaintRenderer) releaseBitmap(texture *sdl.GPUTexture) {
	sdl.ReleaseGPUTexture(r.frame.device, texture)
}

func (r *gpuPaintRenderer) prepareBitmaps(frame bitmapFrame) error {
	if r.bitmapPipeline == nil {
		pipeline, err := newGPUBitmapPipeline(r.frame.device)
		if err != nil {
			return err
		}
		r.bitmapPipeline = pipeline
	}
	return r.bitmaps.prepare(frame, r.bitmapLimit(), func(src bitmapSource) (*sdl.GPUTexture, error) {
		return uploadGPUBitmap(r.abi, r.frame.device, src.width, src.height, src.rgba)
	}, r.releaseBitmap)
}

func (r *gpuPaintRenderer) drawBitmap(cmd *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass, d *gpuPaintDraw) {
	pixels, source := imageasset.Resolve(d.bitmap.Image)
	r.bitmapPipeline.draw(cmd, pass, r.bitmaps.texture(pixels.ID), d.rect.uniform.bounds, d.rect.scissor, source, d.bitmap.Filter == ui.FilterNearest)
}
