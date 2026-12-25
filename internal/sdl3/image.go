package sdl3

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/ui"
	"github.com/jupiterrider/purego-sdl3/img"
	"github.com/jupiterrider/purego-sdl3/sdl"
)

func (p *Platform) texture(path string) (*sdl.Texture, error) {
	if p.images == nil {
		p.images = make(map[string]*sdl.Texture)
	}
	if texture := p.images[path]; texture != nil {
		return texture, nil
	}
	texture := img.LoadTexture(p.renderer, path)
	if texture == nil {
		return nil, fmt.Errorf("sdl3: load image %q: %w", path, errors.New(sdl.GetError()))
	}
	p.images[path] = texture
	return texture, nil
}

func (p *Platform) closeImages() {
	for _, texture := range p.images {
		sdl.DestroyTexture(texture)
	}
	p.images = nil
}

func (p *Platform) renderNineTile(command ui.PaintCommand) error {
	if command.NineTile == nil {
		return errors.New("sdl3: nine-tile command has no image")
	}
	if command.NineTile.Path == "" {
		return errors.New("sdl3: nine-tile image path must not be empty")
	}
	if command.Rect.Width <= 0 || command.Rect.Height <= 0 {
		return nil
	}
	if err := command.NineTile.Slice.Validate(); err != nil {
		return fmt.Errorf("sdl3: invalid nine-slice insets: %w", err)
	}
	texture, err := p.texture(command.NineTile.Path)
	if err != nil {
		return err
	}
	slice := command.NineTile.Slice
	if slice.Left+slice.Right > float32(texture.W) || slice.Top+slice.Bottom > float32(texture.H) {
		return errors.New("sdl3: nine-slice insets exceed image dimensions")
	}

	destination := command.Rect
	left := min(slice.Left, destination.Width)
	right := min(slice.Right, destination.Width-left)
	top := min(slice.Top, destination.Height)
	bottom := min(slice.Bottom, destination.Height-top)
	sourceX := [4]float32{0, slice.Left, float32(texture.W) - slice.Right, float32(texture.W)}
	sourceY := [4]float32{0, slice.Top, float32(texture.H) - slice.Bottom, float32(texture.H)}
	destinationX := [4]float32{
		destination.X,
		destination.X + left,
		destination.X + destination.Width - right,
		destination.X + destination.Width,
	}
	destinationY := [4]float32{
		destination.Y,
		destination.Y + top,
		destination.Y + destination.Height - bottom,
		destination.Y + destination.Height,
	}

	for row := range 3 {
		for column := range 3 {
			source := sdl.FRect{
				X: sourceX[column],
				Y: sourceY[row],
				W: sourceX[column+1] - sourceX[column],
				H: sourceY[row+1] - sourceY[row],
			}
			destinationRect := sdl.FRect{
				X: destinationX[column],
				Y: destinationY[row],
				W: destinationX[column+1] - destinationX[column],
				H: destinationY[row+1] - destinationY[row],
			}
			if source.W <= 0 || source.H <= 0 || destinationRect.W <= 0 || destinationRect.H <= 0 {
				continue
			}
			if !sdl.RenderTexture(p.renderer, texture, &source, &destinationRect) {
				return fmt.Errorf("sdl3: render nine-tile: %w", errors.New(sdl.GetError()))
			}
		}
	}
	return nil
}
