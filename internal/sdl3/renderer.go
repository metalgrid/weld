package sdl3

import (
	"errors"
	"fmt"
	"math"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

// Render applies commands in order on the SDL renderer and stops at the first
// SDL or validation error. Clip state is restored before the renderer is reused.
func (p *Platform) Render(commands []ui.PaintCommand) error {
	if err := p.requireRenderer("render"); err != nil {
		return err
	}
	var viewport sdl.Rect
	if err := p.prepareBitmaps(commands, &viewport); err != nil {
		return err
	}
	var paths pathFrame
	var pathDraws map[int]*pathDraw
	for i := range commands {
		if commands[i].Type != ui.PaintPath {
			continue
		}
		if pathDraws == nil {
			if !sdl.GetRenderViewport(p.renderer, &viewport) {
				return fmt.Errorf("sdl3: get path viewport: %s", sdl.GetError())
			}
			pathDraws = make(map[int]*pathDraw)
		}
		d, err := paths.prepare(commands[i], int(viewport.W), int(viewport.H), 1, 1)
		if err != nil {
			return fmt.Errorf("sdl3: command %d: %w", i, err)
		}
		if d != nil {
			pathDraws[i] = d
		}
	}
	defer sdl.SetRenderClipRect(p.renderer, nil)
	for i, command := range commands {
		if command.Type == ui.PaintPath {
			if d := pathDraws[i]; d != nil {
				if err := p.renderPath(d); err != nil {
					return err
				}
			}
			continue
		}
		if command.Type == ui.PaintImage {
			if err := p.renderBitmap(command, viewport); err != nil {
				return err
			}
			continue
		}
		if err := p.applyClip(command.RenderClip()); err != nil {
			return err
		}
		var err error
		switch command.Type {
		case ui.PaintRect:
			err = p.renderRect(command)
		case ui.PaintText:
			err = p.renderText(command)
		case ui.PaintNineTile:
			err = p.renderNineTile(command)
		case ui.PaintRoundedRect:
			err = p.renderRoundedRect(command)
		case ui.PaintGradient:
			err = p.renderGradient(command)
		case ui.PaintShadow:
			err = p.renderShadow(command)
		default:
			err = fmt.Errorf("sdl3: unknown paint command %d", command.Type)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func rendererClip(clip ui.Rect) sdl.Rect {
	return sdl.Rect{X: int32(clip.X), Y: int32(clip.Y), W: int32(clip.Width), H: int32(clip.Height)}
}

func (p *Platform) applyClip(clip *ui.Rect) error {
	if clip == nil {
		sdl.SetRenderClipRect(p.renderer, nil)
		return nil
	}
	rect := rendererClip(*clip)
	if !sdl.SetRenderClipRect(p.renderer, &rect) {
		return fmt.Errorf("sdl3: set clip rectangle: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (p *Platform) renderRect(command ui.PaintCommand) (err error) {
	color := command.Color
	if color.A == 0 {
		return nil
	}
	if !sdl.SetRenderDrawColor(p.renderer, color.R, color.G, color.B, color.A) {
		return fmt.Errorf("sdl3: set rectangle color: %w", errors.New(sdl.GetError()))
	}
	// Opaque fills keep the direct path. Translucent fills must not inherit
	// the caller's blend mode, which can overwrite the destination.
	if color.A < 255 {
		var previous sdl.BlendMode
		if !sdl.GetRenderDrawBlendMode(p.renderer, &previous) {
			return fmt.Errorf("sdl3: get rectangle blend mode: %w", errors.New(sdl.GetError()))
		}
		if previous != sdl.BlendModeBlend {
			defer func() {
				if !sdl.SetRenderDrawBlendMode(p.renderer, previous) {
					err = errors.Join(err, fmt.Errorf("sdl3: restore rectangle blend mode: %w", errors.New(sdl.GetError())))
				}
			}()
			if !sdl.SetRenderDrawBlendMode(p.renderer, sdl.BlendModeBlend) {
				return fmt.Errorf("sdl3: set rectangle blend mode: %w", errors.New(sdl.GetError()))
			}
		}
	}
	rect := sdl.FRect{
		X: command.Rect.X,
		Y: command.Rect.Y,
		W: command.Rect.Width,
		H: command.Rect.Height,
	}
	if !sdl.RenderFillRect(p.renderer, &rect) {
		return fmt.Errorf("sdl3: fill rectangle: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (p *Platform) renderRoundedRect(command ui.PaintCommand) error {
	if err := command.RoundedRect.Validate(); err != nil {
		return fmt.Errorf("sdl3: invalid rounded rectangle: %w", err)
	}
	if command.Rect.Width <= 0 || command.Rect.Height <= 0 {
		return nil
	}
	geometry := newRoundedGeometry(command.Rect, command.RoundedRect.Radius)
	vertices, indices := geometry.solid(command.Color)
	return p.renderGeometry(vertices, indices)
}

func (p *Platform) renderGradient(command ui.PaintCommand) error {
	if err := command.Gradient.Validate(); err != nil {
		return fmt.Errorf("sdl3: invalid gradient: %w", err)
	}
	if command.Rect.Width <= 0 || command.Rect.Height <= 0 {
		return nil
	}
	geometry := newRoundedGeometry(command.Rect, command.RoundedRect.Radius)
	vertices, indices := geometry.gradient(command.Gradient)
	return p.renderGeometry(vertices, indices)
}

func (p *Platform) renderShadow(command ui.PaintCommand) error {
	if err := command.Shadow.Validate(); err != nil {
		return fmt.Errorf("sdl3: invalid shadow: %w", err)
	}
	if command.Rect.Width <= 0 || command.Rect.Height <= 0 {
		return nil
	}

	shadow := command.Shadow
	layers := 1
	if shadow.Blur > 0 {
		layers = int(math.Ceil(float64(shadow.Blur))) + 1
	}
	for layer := layers - 1; layer >= 0; layer-- {
		fraction := float32(0)
		if layers > 1 {
			fraction = float32(layer) / float32(layers-1)
		}
		outset := shadow.Spread + shadow.Blur*fraction
		rect := command.Rect
		rect.X += shadow.Offset.X - outset
		rect.Y += shadow.Offset.Y - outset
		rect.Width += 2 * outset
		rect.Height += 2 * outset

		color := command.Color
		if layers > 1 && color.A > 0 {
			color.A = uint8(max(1, int(math.Round(float64(color.A)/float64(layers)))))
		}
		geometry := newRoundedGeometry(rect, min(64, shadow.Radius+outset))
		vertices, indices := geometry.solid(color)
		if err := p.renderGeometry(vertices, indices); err != nil {
			return err
		}
	}
	return nil
}

func (p *Platform) renderGeometry(vertices []sdl.Vertex, indices []int32) error {
	var previous sdl.BlendMode
	if !sdl.GetRenderDrawBlendMode(p.renderer, &previous) {
		return fmt.Errorf("sdl3: get render draw blend mode: %w", errors.New(sdl.GetError()))
	}
	if !sdl.SetRenderDrawBlendMode(p.renderer, sdl.BlendModeBlend) {
		return fmt.Errorf("sdl3: set render draw blend mode: %w", errors.New(sdl.GetError()))
	}
	defer sdl.SetRenderDrawBlendMode(p.renderer, previous)
	if !sdl.RenderGeometry(p.renderer, nil, vertices, indices) {
		return fmt.Errorf("sdl3: render geometry: %w", errors.New(sdl.GetError()))
	}
	return nil
}

// roundedGeometry builds meshes for one rectangle. Clamping the radius keeps
// oversized or invalid values from turning the perimeter inside out.
type roundedGeometry struct {
	rect   ui.Rect
	radius float32
}

func newRoundedGeometry(rect ui.Rect, radius float32) roundedGeometry {
	return roundedGeometry{rect: rect, radius: radius}
}

// perimeter returns a clockwise outline shared by solid and gradient meshes.
func (g roundedGeometry) perimeter() []sdl.FPoint {
	rect := g.rect
	radius := min(max(g.radius, 0), rect.Width/2, rect.Height/2)
	if radius == 0 {
		return []sdl.FPoint{
			{X: rect.X, Y: rect.Y},
			{X: rect.X + rect.Width, Y: rect.Y},
			{X: rect.X + rect.Width, Y: rect.Y + rect.Height},
			{X: rect.X, Y: rect.Y + rect.Height},
		}
	}

	const segments = 24
	centers := [4]sdl.FPoint{
		{X: rect.X + rect.Width - radius, Y: rect.Y + radius},
		{X: rect.X + rect.Width - radius, Y: rect.Y + rect.Height - radius},
		{X: rect.X + radius, Y: rect.Y + rect.Height - radius},
		{X: rect.X + radius, Y: rect.Y + radius},
	}
	starts := [4]float32{float32(-math.Pi / 2), 0, float32(math.Pi / 2), float32(math.Pi)}
	perimeter := make([]sdl.FPoint, 0, 4*(segments+1))
	for corner := range 4 {
		for step := range segments + 1 {
			angle := starts[corner] + float32(step)/float32(segments)*float32(math.Pi)/2
			perimeter = append(perimeter, sdl.FPoint{
				X: centers[corner].X + radius*float32(math.Cos(float64(angle))),
				Y: centers[corner].Y + radius*float32(math.Sin(float64(angle))),
			})
		}
	}
	return perimeter
}

// indices connects the center vertex to each consecutive perimeter pair.
func (g roundedGeometry) indices(pointCount int) []int32 {
	indices := make([]int32, 0, 3*pointCount)
	for i := range pointCount {
		next := (i + 1) % pointCount
		indices = append(indices, 0, int32(i+1), int32(next+1))
	}
	return indices
}

// solid assigns one color to the center and every perimeter vertex.
func (g roundedGeometry) solid(color ui.Color) ([]sdl.Vertex, []int32) {
	perimeter := g.perimeter()
	vertices := make([]sdl.Vertex, 1, len(perimeter)+1)
	vertices[0] = sdl.Vertex{
		Position: sdl.FPoint{X: g.rect.X + g.rect.Width/2, Y: g.rect.Y + g.rect.Height/2},
		Color:    sdlColor(color),
	}
	for _, point := range perimeter {
		vertices = append(vertices, sdl.Vertex{Position: point, Color: sdlColor(color)})
	}
	return vertices, g.indices(len(perimeter))
}

// gradient colors the center and outline along the requested axis.
func (g roundedGeometry) gradient(gradient ui.Gradient) ([]sdl.Vertex, []int32) {
	perimeter := g.perimeter()
	center := sdl.FPoint{X: g.rect.X + g.rect.Width/2, Y: g.rect.Y + g.rect.Height/2}
	vertices := make([]sdl.Vertex, 1, len(perimeter)+1)
	vertices[0] = sdl.Vertex{Position: center, Color: g.gradientColorAt(gradient, center)}
	for _, point := range perimeter {
		vertices = append(vertices, sdl.Vertex{Position: point, Color: g.gradientColorAt(gradient, point)})
	}
	return vertices, g.indices(len(perimeter))
}

// gradientColorAt clamps interpolation so samples outside the rectangle
// retain the nearest endpoint color instead of extrapolating beyond it.
func (g roundedGeometry) gradientColorAt(gradient ui.Gradient, point sdl.FPoint) sdl.FColor {
	rect := g.rect
	from := sdlColor(gradient.From)
	to := sdlColor(gradient.To)
	fraction := float32(0)
	if gradient.Direction == ui.GradientToRight && rect.Width > 0 {
		fraction = (point.X - rect.X) / rect.Width
	} else if rect.Height > 0 {
		fraction = (point.Y - rect.Y) / rect.Height
	}
	fraction = min(max(fraction, 0), 1)
	return sdl.FColor{
		R: from.R + (to.R-from.R)*fraction,
		G: from.G + (to.G-from.G)*fraction,
		B: from.B + (to.B-from.B)*fraction,
		A: from.A + (to.A-from.A)*fraction,
	}
}

func sdlColor(color ui.Color) sdl.FColor {
	return sdl.FColor{
		R: float32(color.R) / 255,
		G: float32(color.G) / 255,
		B: float32(color.B) / 255,
		A: float32(color.A) / 255,
	}
}
