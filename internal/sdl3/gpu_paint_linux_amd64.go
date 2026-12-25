package sdl3

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
)

// gpuPaintRenderer is a private 1× offscreen proof. It borrows the Vulkan
// device and adapter and must be used serially on their owning thread.
type gpuPaintRenderer struct {
	abi   *gpuABI
	frame *gpuFrame
	rect  *sdl.GPUGraphicsPipeline
	atlas *gpuAtlasResources
}

func newGPUPaintRenderer(abi *gpuABI, device *sdl.GPUDevice, width, height int) (*gpuPaintRenderer, error) {
	frame, err := abi.frameAPI().newFrame(device, width, height)
	if err != nil {
		return nil, err
	}
	return newGPUPaintRendererForFrame(abi, frame)
}

// newGPUPaintRendererForFrame takes ownership of frame even on failure.
func newGPUPaintRendererForFrame(abi *gpuABI, frame *gpuFrame) (*gpuPaintRenderer, error) {
	r := &gpuPaintRenderer{abi: abi, frame: frame}
	device := frame.device
	var err error
	r.rect, err = newGPURectPipeline(device)
	if err == nil {
		r.atlas, err = newGPUAtlasResources(device)
	}
	if err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}

func (r *gpuPaintRenderer) close() {
	if r.frame == nil {
		return
	}
	if r.atlas != nil {
		r.atlas.close()
	}
	if r.rect != nil {
		sdl.ReleaseGPUGraphicsPipeline(r.frame.device, r.rect)
	}
	r.frame.close()
	r.frame, r.rect, r.atlas = nil, nil, nil
}

// gpuPaintDraw represents one visible command. A nonempty run records its
// entire contiguous range of atlas draws at this position in the paint list.
type gpuPaintDraw struct {
	index      int
	rect       gpuRectDraw
	run        gpuAtlasRun
	first, end int
}

func (r *gpuPaintRenderer) render(commands []ui.PaintCommand) (*image.RGBA, error) {
	if r.frame == nil {
		return nil, errors.New("sdl3 gpu: offscreen paint renderer is closed")
	}
	draws, err := r.prepare(commands)
	if err != nil {
		return nil, err
	}
	var pixels *image.RGBA
	err = r.withPaint(draws, sdl.FColor{}, func(record func(*sdl.GPUCommandBuffer) error) error {
		var renderErr error
		pixels, renderErr = r.frame.render(func(cmd *sdl.GPUCommandBuffer) error {
			if err := record(cmd); err != nil {
				return err
			}
			return r.abi.recordDownload(cmd, r.frame)
		})
		return renderErr
	})
	if err != nil {
		// No more writes or atlas reuse after a native failure. The device
		// owner must tear down the device, as with the standalone proofs.
		r.close()
	}
	return pixels, err
}

// prepare checks the entire paint list before creating native texts or
// acquiring a command buffer, including commands hidden by clipping.
func (r *gpuPaintRenderer) prepare(commands []ui.PaintCommand) ([]gpuPaintDraw, error) {
	draws := make([]gpuPaintDraw, 0, len(commands))
	width, height := r.frame.width, r.frame.height
	runs := 0
	for i, command := range commands {
		if command.Type != ui.PaintText {
			draw, err := prepareGPURect(i, command, width, height)
			if err != nil {
				return nil, err
			}
			if draw.scissor.W > 0 && draw.scissor.H > 0 {
				draws = append(draws, gpuPaintDraw{index: i, rect: draw})
			}
			continue
		}
		runs++
		if runs > gpuAtlasMaxRuns {
			return nil, fmt.Errorf("sdl3 gpu: command %d exceeds atlas run limit", i)
		}
		run, err := prepareGPUText(i, command, width, height)
		if err != nil {
			return nil, err
		}
		if run.text != "" {
			draws = append(draws, gpuPaintDraw{index: i, run: run})
		}
	}
	return draws, nil
}

func prepareGPUText(index int, command ui.PaintCommand, width, height uint32) (gpuAtlasRun, error) {
	var run gpuAtlasRun
	switch (fontKey{path: command.FontPath, size: command.FontSize}) {
	case fontKey{path: "", size: gpuAtlasRegularSize}:
		run.font = gpuAtlasRegular
	case fontKey{path: icons.FontIdentifier, size: gpuAtlasIconSize}:
		run.font = gpuAtlasIcons
	default:
		return gpuAtlasRun{}, fmt.Errorf("sdl3 gpu: command %d has unsupported font/size %q at %g pt", index, command.FontPath, command.FontSize)
	}

	// Text uses Rect.X/Y as its origin, not Rect as an ink scissor.
	x, y := float64(command.Rect.X), float64(command.Rect.Y)
	if !(x >= math.MinInt32 && x <= math.MaxInt32 && x == math.Trunc(x) &&
		y >= math.MinInt32 && y <= math.MaxInt32 && y == math.Trunc(y)) {
		return gpuAtlasRun{}, fmt.Errorf("sdl3 gpu: command %d requires an integer pixel text origin in int32 range", index)
	}
	c := command.Color
	run.text, run.origin, run.tint = command.Text, image.Pt(int(x), int(y)), color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	if !run.valid() {
		return gpuAtlasRun{}, fmt.Errorf("sdl3 gpu: command %d has invalid single-line UTF-8 text", index)
	}
	if clip := command.RenderClip(); clip != nil {
		bounds := newGPURectBounds(*clip)
		if !bounds.finite() {
			return gpuAtlasRun{}, fmt.Errorf("sdl3 gpu: command %d has non-finite clip bounds", index)
		}
		scissor := bounds.scissor(width, height)
		if scissor.W <= 0 || scissor.H <= 0 {
			return gpuAtlasRun{}, nil
		}
		run.clip = new(image.Rect(int(scissor.X), int(scissor.Y), int(scissor.X+scissor.W), int(scissor.Y+scissor.H)))
	}
	return run, nil
}

// withPaint keeps text and its atlas slots alive while run records and
// consumes the command buffer. Run must wait for submitted work before returning.
func (r *gpuPaintRenderer) withPaint(draws []gpuPaintDraw, clear sdl.FColor, run func(record func(*sdl.GPUCommandBuffer) error) error) error {
	var geometry gpuAtlasGeometry
	defer geometry.close()
	for i := range draws {
		d := &draws[i]
		if d.run.text != "" {
			d.first = len(geometry.draws)
			if err := r.atlas.prepareRun(&geometry, d.run, r.frame.width, r.frame.height); err != nil {
				return fmt.Errorf("sdl3 gpu: command %d: %w", d.index, err)
			}
			d.end = len(geometry.draws)
		}
	}
	if err := r.atlas.stageVertices(geometry.vertices); err != nil {
		return err
	}
	upload := r.atlas.vertexUpload(len(geometry.vertices))
	return run(func(cmd *sdl.GPUCommandBuffer) error {
		return r.frame.recordPaint(cmd, clear, upload, func(cmd *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass) {
			r.recordDraws(cmd, pass, draws, geometry.draws)
		})
	})
}

func (r *gpuPaintRenderer) recordDraws(cmd *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass, draws []gpuPaintDraw, atlasDraws []gpuAtlasDraw) {
	var pipeline *sdl.GPUGraphicsPipeline
	for i := range draws {
		d := &draws[i]
		if d.run.text != "" {
			if pipeline != r.atlas.pipeline {
				r.atlas.bind(pass)
				pipeline = r.atlas.pipeline
			}
			r.atlas.recordDraws(pass, atlasDraws[d.first:d.end])
		} else {
			if pipeline != r.rect {
				sdl.BindGPUGraphicsPipeline(pass, r.rect)
				pipeline = r.rect
			}
			d.rect.record(cmd, pass)
		}
	}
}
