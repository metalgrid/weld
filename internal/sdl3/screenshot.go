package sdl3

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// Screenshot writes the current SDL renderer contents to a PNG file.
// On GPU, request capture through DrawFrame and write its result instead.
func (p *Platform) Screenshot(path string) error {
	img, err := p.captureScreenshot()
	if err != nil {
		return err
	}
	return FrameResult{Screenshot: img}.WriteScreenshot(path)
}

func (p *Platform) captureScreenshot() (*image.RGBA, error) {
	if err := p.requireRenderer("screenshot"); err != nil {
		return nil, err
	}
	size, err := p.WindowSize()
	if err != nil {
		return nil, fmt.Errorf("sdl3: screenshot window size: %w", err)
	}
	rect := sdl.Rect{X: 0, Y: 0, W: int32(size.Width), H: int32(size.Height)}
	surface := sdl.RenderReadPixels(p.renderer, &rect)
	if surface == nil {
		return nil, fmt.Errorf("sdl3: read pixels: %w", errors.New(sdl.GetError()))
	}
	defer sdl.DestroySurface(surface)
	converted := sdl.ConvertSurface(surface, sdl.PixelFormatRGBA32)
	if converted == nil {
		return nil, fmt.Errorf("sdl3: convert pixels: %w", errors.New(sdl.GetError()))
	}
	if converted != surface {
		defer sdl.DestroySurface(converted)
	}

	width, height := int(converted.W), int(converted.H)
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	pixels := unsafe.Slice((*byte)(converted.Pixels), int(converted.Pitch)*height)
	for y := 0; y < height; y++ {
		start := y * int(converted.Pitch)
		copy(img.Pix[y*img.Stride:y*img.Stride+width*4], pixels[start:start+width*4])
	}

	return img, nil
}

// WriteScreenshot encodes the captured pixels as a PNG without calling SDL.
func (f FrameResult) WriteScreenshot(path string) error {
	if f.Screenshot == nil {
		return errors.New("sdl3: no screenshot captured")
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("sdl3: create screenshot: %w", err)
	}
	if err := png.Encode(file, f.Screenshot); err != nil {
		_ = file.Close()
		return fmt.Errorf("sdl3: encode screenshot: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("sdl3: close screenshot: %w", err)
	}
	return nil
}
