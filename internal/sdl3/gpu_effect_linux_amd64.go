package sdl3

import (
	"fmt"
	"math"

	"github.com/metalgrid/weld/ui"
)

func validateGPURectPayload(command ui.PaintCommand) error {
	switch command.Type {
	case ui.PaintRect:
		return nil
	case ui.PaintGradient:
		if err := command.Gradient.Validate(); err != nil {
			return err
		}
		return command.RoundedRect.Validate()
	case ui.PaintRoundedRect:
		return command.RoundedRect.Validate()
	default:
		return fmt.Errorf("unsupported paint type %d", command.Type)
	}
}

// appendGPUShadow draws the same nested layers as the SDL renderer, outermost
// first. Build the layers in logical units so scaling does not change their
// count or alpha. Each layer then uses ordinary rounded rectangle scaling.
func appendGPUShadow(draws []gpuPaintDraw, index int, command ui.PaintCommand, width, height uint32, scale *gpuPaintScale) ([]gpuPaintDraw, error) {
	shadow := command.Shadow
	if err := shadow.Validate(); err != nil {
		return nil, fmt.Errorf("sdl3 gpu: command %d: %w", index, err)
	}
	if !newGPURectBounds(command.Rect).finite() || !newGPURectBounds(command.Bounds()).finite() {
		return nil, fmt.Errorf("sdl3 gpu: command %d has non-finite shadow bounds", index)
	}
	if command.Clip != nil && !newGPURectBounds(*command.Clip).finite() {
		return nil, fmt.Errorf("sdl3 gpu: command %d has non-finite clip bounds", index)
	}
	clip := command.RenderClip()
	if clip != nil && !newGPURectBounds(*clip).finite() {
		return nil, fmt.Errorf("sdl3 gpu: command %d has non-finite expanded shadow clip bounds", index)
	}
	if scale != nil {
		var err error
		clip, err = scale.clipPixels(clip)
		if err != nil {
			return nil, fmt.Errorf("sdl3 gpu: command %d: %w", index, err)
		}
	}
	if command.Rect.Width <= 0 || command.Rect.Height <= 0 {
		return draws, nil
	}

	steps := int(math.Ceil(float64(shadow.Blur)))
	tint := command.Color
	if steps > 0 && tint.A > 0 {
		tint.A = uint8(max(1, math.Round(float64(tint.A)/float64(steps+1))))
	}
	for i := steps; i >= 0; i-- {
		fraction := float32(0)
		if steps > 0 {
			fraction = float32(i) / float32(steps)
		}
		outset := shadow.Spread + shadow.Blur*fraction
		rect := command.Rect
		rect.X += shadow.Offset.X - outset
		rect.Y += shadow.Offset.Y - outset
		rect.Width += 2 * outset
		rect.Height += 2 * outset
		layer := ui.PaintCommand{
			Type: ui.PaintRoundedRect, Rect: rect, Color: tint,
			RoundedRect: ui.RoundedRect{Radius: min(64, shadow.Radius+outset)},
		}
		if scale != nil {
			if err := scale.command(&layer); err != nil {
				return nil, fmt.Errorf("sdl3 gpu: command %d shadow layer: %w", index, err)
			}
		}
		layer.Clip = clip
		draw, err := preparePhysicalGPURect(index, layer, width, height)
		if err != nil {
			return nil, err
		}
		if tint.A > 0 && draw.scissor.W > 0 && draw.scissor.H > 0 {
			draws = append(draws, gpuPaintDraw{index: index, rect: draw})
		}
	}
	return draws, nil
}
