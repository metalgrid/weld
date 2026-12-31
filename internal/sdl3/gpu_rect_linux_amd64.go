package sdl3

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/ui"
)

//go:embed shaders/paint_rect.frag.spv
var gpuRectFragment []byte

// gpuRectUniform matches the fragment shader's std140 block: four vec4s
// with 16-byte spacing. SDL copies these bytes into its uniform buffer.
type gpuRectUniform struct {
	bounds gpuRectBounds
	rgba   [4]float32
	shape  [4]float32
	stop   [4]float32
}

type gpuRectBounds [4]float32

func newGPURectBounds(r ui.Rect) gpuRectBounds {
	return gpuRectBounds{r.X, r.Y, r.X + r.Width, r.Y + r.Height}
}

func (b gpuRectBounds) finite() bool {
	for _, v := range b {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

func (b gpuRectBounds) intersect(c gpuRectBounds) gpuRectBounds {
	return gpuRectBounds{max(b[0], c[0]), max(b[1], c[1]), min(b[2], c[2]), min(b[3], c[3])}
}

func (b gpuRectBounds) scissor(width, height uint32) sdl.Rect {
	// Select pixels whose centers are within the half-open intersection.
	// Clamp before narrowing so even distant offscreen edges fit SDL's int32.
	edge := func(v float32, limit uint32) int32 {
		return int32(min(max(math.Ceil(float64(v)-0.5), 0), float64(limit)))
	}
	x, y := edge(b[0], width), edge(b[1], height)
	return sdl.Rect{X: x, Y: y, W: edge(b[2], width) - x, H: edge(b[3], height) - y}
}

type gpuRectDraw struct {
	scissor sdl.Rect
	uniform gpuRectUniform
}

// gpuRectRenderer renders ordered rectangles at 1× to a fixed-size offscreen
// target. It borrows the Vulkan device and adapter; create, render and close
// it serially on their owning thread, before tearing either one down.
type gpuRectRenderer struct {
	abi      *gpuABI
	pipeline *sdl.GPUGraphicsPipeline
	frame    *gpuFrame
}

func newGPURectRenderer(abi *gpuABI, device *sdl.GPUDevice, width, height int) (*gpuRectRenderer, error) {
	frame, err := abi.frameAPI().newFrame(device, width, height)
	if err != nil {
		return nil, err
	}
	pipeline, err := newGPURectPipeline(device)
	if err != nil {
		frame.close()
		return nil, err
	}
	return &gpuRectRenderer{abi: abi, pipeline: pipeline, frame: frame}, nil
}

func newGPURectPipeline(device *sdl.GPUDevice) (*sdl.GPUGraphicsPipeline, error) {
	return newOffscreenPipeline(device, "paint rectangle", gpuRectFragment, shaderBindings{uniforms: 1}, gpuPaintBlendState())
}

// The shaders emit straight RGBA; the target accumulates premultiplied RGBA.
func gpuPaintBlendState() sdl.GPUColorTargetBlendState {
	return sdl.GPUColorTargetBlendState{
		SrcColorBlendFactor: sdl.GPUBlendFactorSrcAlpha,
		DstColorBlendFactor: sdl.GPUBlendFactorOneMinusSrcAlpha,
		ColorBlendOp:        sdl.GPUBlendOpAdd,
		SrcAlphaBlendFactor: sdl.GPUBlendFactorOne,
		DstAlphaBlendFactor: sdl.GPUBlendFactorOneMinusSrcAlpha,
		AlphaBlendOp:        sdl.GPUBlendOpAdd,
		EnableBlend:         true,
	}
}

func (r *gpuRectRenderer) close() {
	if r.frame == nil {
		return
	}
	sdl.ReleaseGPUGraphicsPipeline(r.frame.device, r.pipeline)
	r.frame.close()
	r.frame, r.pipeline = nil, nil
}

// render starts from transparent black and returns Go-owned premultiplied
// RGBA8 pixels. Invalid paint is rejected before recording; a native failure
// closes the renderer and the device owner should tear down the device.
func (r *gpuRectRenderer) render(commands []ui.PaintCommand) (*image.RGBA, error) {
	if r.frame == nil {
		return nil, errors.New("sdl3 gpu: offscreen rectangle renderer is closed")
	}
	draws, err := r.prepare(commands)
	if err != nil {
		return nil, err
	}
	frame, err := r.frame.renderPaint(r.abi, nil, func(cmd *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass) {
		sdl.BindGPUGraphicsPipeline(pass, r.pipeline)
		for i := range draws {
			draws[i].record(cmd, pass)
		}
	})
	if err != nil {
		r.close()
	}
	return frame, err
}

func (r *gpuRectRenderer) prepare(commands []ui.PaintCommand) ([]gpuRectDraw, error) {
	draws := make([]gpuRectDraw, 0, len(commands))
	for i, command := range commands {
		draw, err := prepareGPURect(i, command, r.frame.width, r.frame.height)
		if err != nil {
			return nil, err
		}
		if draw.scissor.W > 0 && draw.scissor.H > 0 {
			draws = append(draws, draw)
		}
	}
	return draws, nil
}

func prepareGPURect(index int, command ui.PaintCommand, width, height uint32) (gpuRectDraw, error) {
	switch command.Type {
	case ui.PaintRect:
	case ui.PaintRoundedRect:
		if err := command.RoundedRect.Validate(); err != nil {
			return gpuRectDraw{}, fmt.Errorf("sdl3 gpu: command %d: %w", index, err)
		}
	default:
		return gpuRectDraw{}, fmt.Errorf("sdl3 gpu: command %d has unsupported paint type %d", index, command.Type)
	}
	return preparePhysicalGPURect(index, command, width, height)
}

// preparePhysicalGPURect takes a rectangle with its kind and radius already
// validated. Its pixel radius is limited only by the rectangle's own size.
func preparePhysicalGPURect(index int, command ui.PaintCommand, width, height uint32) (gpuRectDraw, error) {
	bounds := newGPURectBounds(command.Rect)
	if !bounds.finite() {
		return gpuRectDraw{}, fmt.Errorf("sdl3 gpu: command %d has non-finite rectangle bounds", index)
	}
	u := gpuRectUniform{bounds: bounds, rgba: gpuStraightRGBA(command.Color)}
	clipped := bounds
	if cell := imageasset.TileOf(&command); cell != nil && command.Type == ui.PaintImage {
		clipped = gpuRectBounds{cell.Left, cell.Top, cell.Right, cell.Bottom}
		// Bitmap draws reuse the rectangle record. They have no gradient stop.
		if m := cell.Mask; m != nil {
			u.stop = [4]float32{m.Left, m.Top, m.Right, m.Bottom}
			u.shape[0] = m.Radius
		}
	}
	if clip := command.RenderClip(); clip != nil {
		clipBounds := newGPURectBounds(*clip)
		if !clipBounds.finite() {
			return gpuRectDraw{}, fmt.Errorf("sdl3 gpu: command %d has non-finite clip bounds", index)
		}
		clipped = clipped.intersect(clipBounds)
	}
	if command.Type == ui.PaintRoundedRect || command.Type == ui.PaintGradient {
		u.shape[0] = min(command.RoundedRect.Radius, command.Rect.Width/2, command.Rect.Height/2)
	}
	if command.Type == ui.PaintGradient {
		u.rgba, u.stop = gpuStraightRGBA(command.Gradient.From), gpuStraightRGBA(command.Gradient.To)
		// Mode 0 is solid; 1 and 2 select the Y and X axes, respectively.
		u.shape[1] = 1 + float32(command.Gradient.Direction)
	}
	return gpuRectDraw{scissor: clipped.scissor(width, height), uniform: u}, nil
}

func gpuStraightRGBA(c ui.Color) [4]float32 {
	return [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255}
}

func (d *gpuRectDraw) record(cmd *sdl.GPUCommandBuffer, pass *sdl.GPURenderPass) {
	sdl.SetGPUScissor(pass, &d.scissor)
	sdl.PushGPUFragmentUniformData(cmd, 0, unsafe.Pointer(&d.uniform), uint32(unsafe.Sizeof(d.uniform)))
	sdl.DrawGPUPrimitives(pass, 3, 1, 0, 0)
}
