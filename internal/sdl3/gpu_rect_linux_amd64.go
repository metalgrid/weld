package sdl3

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

//go:embed shaders/paint_rect.frag.spv
var gpuRectFragment []byte

// gpuRectUniform matches the fragment shader's std140 block: three vec4s
// with 16-byte spacing. SDL copies these bytes into its uniform buffer.
type gpuRectUniform struct {
	bounds gpuRectBounds
	rgba   [4]float32
	shape  [4]float32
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
	// The shader emits straight RGBA; the RGBA8 target accumulates
	// premultiplied RGB and source-over alpha.
	pipeline, err := newOffscreenPipeline(device, "paint rectangle", gpuRectFragment, 1, sdl.GPUColorTargetBlendState{
		SrcColorBlendFactor: sdl.GPUBlendFactorSrcAlpha,
		DstColorBlendFactor: sdl.GPUBlendFactorOneMinusSrcAlpha,
		ColorBlendOp:        sdl.GPUBlendOpAdd,
		SrcAlphaBlendFactor: sdl.GPUBlendFactorOne,
		DstAlphaBlendFactor: sdl.GPUBlendFactorOneMinusSrcAlpha,
		AlphaBlendOp:        sdl.GPUBlendOpAdd,
		EnableBlend:         true,
	})
	if err != nil {
		frame.close()
		return nil, err
	}
	return &gpuRectRenderer{abi: abi, pipeline: pipeline, frame: frame}, nil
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
	frame, err := r.frame.render(func(cmd *sdl.GPUCommandBuffer) error {
		return r.record(cmd, draws)
	})
	if err != nil {
		r.close()
	}
	return frame, err
}

func (r *gpuRectRenderer) prepare(commands []ui.PaintCommand) ([]gpuRectDraw, error) {
	draws := make([]gpuRectDraw, 0, len(commands))
	for i, command := range commands {
		var radius float32
		switch command.Type {
		case ui.PaintRect:
		case ui.PaintRoundedRect:
			if err := command.RoundedRect.Validate(); err != nil {
				return nil, fmt.Errorf("sdl3 gpu: command %d: %w", i, err)
			}
			radius = min(command.RoundedRect.Radius, command.Rect.Width/2, command.Rect.Height/2)
		default:
			return nil, fmt.Errorf("sdl3 gpu: command %d has unsupported paint type %d", i, command.Type)
		}

		bounds := newGPURectBounds(command.Bounds())
		if !bounds.finite() {
			return nil, fmt.Errorf("sdl3 gpu: command %d has non-finite rectangle bounds", i)
		}
		clipped := bounds
		if clip := command.RenderClip(); clip != nil {
			clipBounds := newGPURectBounds(*clip)
			if !clipBounds.finite() {
				return nil, fmt.Errorf("sdl3 gpu: command %d has non-finite clip bounds", i)
			}
			clipped = bounds.intersect(clipBounds)
		}
		scissor := clipped.scissor(r.frame.width, r.frame.height)
		if scissor.W <= 0 || scissor.H <= 0 {
			continue
		}
		c := command.Color
		draws = append(draws, gpuRectDraw{scissor: scissor, uniform: gpuRectUniform{
			bounds: bounds,
			rgba:   [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255},
			shape:  [4]float32{radius},
		}})
	}
	return draws, nil
}

func (r *gpuRectRenderer) record(cmd *sdl.GPUCommandBuffer, draws []gpuRectDraw) error {
	pass := sdl.BeginGPURenderPass(cmd, []sdl.GPUColorTargetInfo{{
		Texture: r.frame.target,
		LoadOp:  sdl.GPULoadOpClear,
		StoreOp: sdl.GPUStoreOpStore,
	}}, nil)
	if pass == nil {
		return gpuFailure("begin offscreen paint pass", sdl.GetError())
	}
	sdl.BindGPUGraphicsPipeline(pass, r.pipeline)
	for i := range draws {
		draw := &draws[i]
		sdl.SetGPUScissor(pass, &draw.scissor)
		sdl.PushGPUFragmentUniformData(cmd, 0, unsafe.Pointer(&draw.uniform), uint32(unsafe.Sizeof(draw.uniform)))
		sdl.DrawGPUPrimitives(pass, 3, 1, 0, 0)
	}
	sdl.EndGPURenderPass(pass)
	return r.abi.recordDownload(cmd, r.frame)
}
