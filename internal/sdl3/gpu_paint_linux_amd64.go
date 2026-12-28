package sdl3

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
)

const (
	gpuPaintMaxTextCommands = 1024
	gpuPaintMaxVertices     = 24576 // Expanded text triangle vertices per frame.

	// Retain room for a full text workload plus shapes. Larger batches can
	// still be drawn; their backing arrays are not kept between frames.
	gpuPaintMaxRetainedDraws = 2048
)

// Counts recorded paint commands, not SDL_ttf's internal glyph uploads.
type gpuPaintTextStats struct {
	draws, vertexUploads, uploadedVertices int
}

// gpuPaintRenderer draws in physical pixels. It borrows the Vulkan device
// and adapter and must be used serially on their owning thread.
type gpuPaintRenderer struct {
	abi             *gpuABI
	frame           *gpuFrame
	rect            *sdl.GPUGraphicsPipeline
	atlas           *gpuAtlasResources
	geometry        gpuAtlasGeometry
	preparation     gpuPaintPreparation
	textStats       gpuPaintTextStats
	painting        bool
	imageCacheBytes int64
	bitmaps         bitmapCache[*sdl.GPUTexture]
	bitmapPipeline  *gpuBitmapPipeline
	pathPipeline    *gpuPathPipeline
}

func newGPUPaintRenderer(abi *gpuABI, device *sdl.GPUDevice, width, height int) (*gpuPaintRenderer, error) {
	frame, err := abi.frameAPI().newFrame(device, width, height)
	if err != nil {
		return nil, err
	}
	return newGPUPaintRendererForFrame(abi, frame, nil)
}

// newGPUPaintRendererForFrame takes ownership of frame even on failure.
func newGPUPaintRendererForFrame(abi *gpuABI, frame *gpuFrame, session *Session) (*gpuPaintRenderer, error) {
	r := &gpuPaintRenderer{abi: abi, frame: frame,
		geometry: gpuAtlasGeometry{maxVertices: gpuPaintMaxVertices, coalesce: true}}
	device := frame.device
	var err error
	r.rect, err = newGPURectPipeline(device)
	if err == nil {
		r.atlas, err = newGPUAtlasResources(device, r.geometry.maxVertices, session)
	}
	if err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}

func (r *gpuPaintRenderer) close() {
	r.preparation = gpuPaintPreparation{}
	if r.frame == nil {
		return
	}
	if r.pathPipeline != nil {
		r.pathPipeline.close()
		r.pathPipeline = nil
	}
	r.bitmaps.clear(r.releaseBitmap)
	if r.bitmapPipeline != nil {
		r.bitmapPipeline.close()
		r.bitmapPipeline = nil
	}
	if r.atlas != nil {
		r.atlas.close()
	}
	if r.rect != nil {
		sdl.ReleaseGPUGraphicsPipeline(r.frame.device, r.rect)
	}
	r.frame.close()
	r.frame, r.rect, r.atlas = nil, nil, nil
	r.geometry = gpuAtlasGeometry{}
}

// gpuPaintDraw represents visible work from a command. Its range starts at the first
// atlas draw not already represented by a preceding compatible text draw.
type gpuPaintDraw struct {
	index      int
	rect       gpuRectDraw
	run        gpuAtlasRun
	font       gpuFontKey
	first, end int
	bitmap     *ui.ImageDraw
	path       *pathDraw
}

func (r *gpuPaintRenderer) render(commands []ui.PaintCommand) (*image.RGBA, error) {
	if r.frame == nil {
		return nil, errors.New("sdl3 gpu: offscreen paint renderer is closed")
	}
	if r.painting {
		return nil, errors.New("sdl3 gpu: paint is already in use")
	}
	draws, err := r.prepare(commands)
	if err != nil {
		return nil, err
	}
	return r.renderDraws(draws)
}

// renderDraws reads back a preflighted batch, including draws prepared at scale.
func (r *gpuPaintRenderer) renderDraws(draws []gpuPaintDraw) (*image.RGBA, error) {
	images, err := r.bitmapFrame(draws)
	if err != nil {
		return nil, err
	}
	var pixels *image.RGBA
	err = r.withPaint(draws, images, sdl.FColor{}, func(record func(*sdl.GPUCommandBuffer) error) error {
		var renderErr error
		pixels, renderErr = r.frame.render(func(cmd *sdl.GPUCommandBuffer) error {
			if err := record(cmd); err != nil {
				return err
			}
			return r.abi.recordDownload(cmd, r.frame)
		})
		// A failed submission or fence wait can leave GPU work outstanding.
		// Try to drain before withPaint destroys the texts and their glyph slots.
		if renderErr != nil && !r.abi.waitIdle(r.frame.device) {
			renderErr = errors.Join(renderErr, gpuFailure("drain GPU after offscreen paint failure", sdl.GetError()))
		}
		return renderErr
	})
	if err != nil && !errors.Is(err, errBitmapTexture) && !errors.Is(err, errApplicationFont) {
		// No more writes or atlas reuse after a native failure. The device
		// owner must tear down the device, as with the standalone proofs.
		r.close()
	}
	return pixels, err
}

type gpuPaintFonts struct {
	keys [gpuFontCapacity]gpuFontKey
	used int
}

func (f *gpuPaintFonts) add(key gpuFontKey) bool {
	if slices.Contains(f.keys[:f.used], key) {
		return true
	}
	if f.used == len(f.keys) {
		return false
	}
	f.keys[f.used] = key
	f.used++
	return true
}

func (r *gpuPaintRenderer) prepare(commands []ui.PaintCommand) ([]gpuPaintDraw, error) {
	return r.preparation.fonts.prepareGPUPaint(commands, r.frame.width, r.frame.height, nil)
}

// prepareGPUPaint returns caller-owned draws for the standalone paths.
func (fonts fontRegistry) prepareGPUPaint(commands []ui.PaintCommand, width, height uint32, scale *gpuPaintScale) ([]gpuPaintDraw, error) {
	prep := gpuPaintPreparation{fonts: fonts}
	if err := prep.prepare(commands, width, height, scale); err != nil {
		return nil, err
	}
	return prep.draws, nil
}

// gpuPaintPreparation holds CPU-only draws for a single responsive frame.
// The batch is borrowed through recording and never returned to the caller.
type gpuPaintPreparation struct {
	fonts fontRegistry
	paths *pathFrame
	draws []gpuPaintDraw
	inUse bool
}

func (p *gpuPaintPreparation) reset() {
	if cap(p.draws) > gpuPaintMaxRetainedDraws {
		p.draws = nil
	} else {
		clear(p.draws) // The backing array must not keep strings or clips alive.
		p.draws = p.draws[:0]
	}
	if p.paths != nil {
		p.paths.reset()
	}
	p.inUse = false
}

// prepare preflights every command, including hidden ones. The extent is the
// intended physical target; that target need not exist yet. A nil scale means
// 1× input, with the original paint validation rules.
func (p *gpuPaintPreparation) prepare(commands []ui.PaintCommand, width, height uint32, scale *gpuPaintScale) error {
	draws := p.draws[:0]
	if hint := min(len(commands), gpuPaintMaxTextCommands); draws == nil || cap(draws) < hint {
		draws = make([]gpuPaintDraw, 0, hint)
	}
	// Publish partial work as well so reset clears it on every exit.
	defer func() { p.draws = draws }()
	var fonts gpuPaintFonts
	runs := 0
	for i, command := range commands {
		if command.Type == ui.PaintPath {
			if p.paths == nil {
				p.paths = new(pathFrame)
			}
			sx, sy := 1.0, 1.0
			if scale != nil {
				sx = float64(scale.physical.X) / float64(scale.logical.Width)
				sy = float64(scale.physical.Y) / float64(scale.logical.Height)
			}
			draw, err := p.paths.prepare(command, int(width), int(height), sx, sy)
			if err != nil {
				return fmt.Errorf("sdl3 gpu: command %d: %w", i, err)
			}
			if draw != nil {
				draws = append(draws, gpuPaintDraw{index: i, path: draw})
			}
			continue
		}
		if command.Type == ui.PaintShadow {
			next, err := appendGPUShadow(draws, i, command, width, height, scale)
			if err != nil {
				// Shadows append only value draws. Keep the existing prefix
				// for cleanup if shadow preparation discards its result.
				return err
			}
			draws = next
			continue
		}
		if scale != nil {
			if err := scale.command(&command); err != nil {
				return fmt.Errorf("sdl3 gpu: command %d: %w", i, err)
			}
		}
		if command.Type == ui.PaintImage {
			if _, _, err := resolveBitmap(command); err != nil {
				return fmt.Errorf("sdl3 gpu: command %d: %w", i, err)
			}
			draw, err := preparePhysicalGPURect(i, command, width, height)
			if err != nil {
				return err
			}
			if draw.scissor.W > 0 && draw.scissor.H > 0 {
				draws = append(draws, gpuPaintDraw{index: i, rect: draw, bitmap: command.Image})
			}
			continue
		}
		if command.Type != ui.PaintText {
			if scale == nil {
				if err := validateGPURectPayload(command); err != nil {
					return fmt.Errorf("sdl3 gpu: command %d: %w", i, err)
				}
			}
			draw, err := preparePhysicalGPURect(i, command, width, height)
			if err != nil {
				return err
			}
			if draw.scissor.W > 0 && draw.scissor.H > 0 {
				if command.Type == ui.PaintGradient && draw.uniform.shape[0] > 0 && i > 0 &&
					commands[i-1].Type == ui.PaintRoundedRect && len(draws) > 0 {
					base := &draws[len(draws)-1]
					if base.index == i-1 && base.rect.scissor == draw.scissor &&
						base.rect.uniform.bounds == draw.uniform.bounds && base.rect.uniform.shape[0] == draw.uniform.shape[0] {
						// Negative mode marks a base under the same curved gradient.
						// Pass both stop alphas so the two draws share one edge.
						base.rect.uniform.shape[1] = -draw.uniform.shape[1]
						base.rect.uniform.shape[2] = draw.uniform.rgba[3]
						base.rect.uniform.shape[3] = draw.uniform.stop[3]
					}
				}
				draws = append(draws, gpuPaintDraw{index: i, rect: draw})
			}
			continue
		}
		runs++
		if runs > gpuPaintMaxTextCommands {
			return fmt.Errorf("sdl3 gpu: command %d exceeds mixed paint text command limit (%d)", i, gpuPaintMaxTextCommands)
		}
		draw, err := p.fonts.prepareGPUText(i, command, width, height)
		if err != nil {
			return err
		}
		if draw.run.text != "" {
			if !fonts.add(draw.font) {
				return fmt.Errorf("sdl3 gpu: command %d exceeds mixed paint font key limit (%d)", i, gpuFontCapacity)
			}
			draws = append(draws, draw)
		}
	}
	return nil
}

func (fonts fontRegistry) prepareGPUText(index int, command ui.PaintCommand, width, height uint32) (gpuPaintDraw, error) {
	key, err := fonts.gpuKey(command.FontPath, command.FontSize)
	if err != nil {
		return gpuPaintDraw{}, fmt.Errorf("sdl3 gpu: command %d: %w", index, err)
	}

	// Text uses Rect.X/Y as its origin, not Rect as an ink scissor.
	x, y := float64(command.Rect.X), float64(command.Rect.Y)
	if !(x >= math.MinInt32 && x <= math.MaxInt32 && x == math.Trunc(x) &&
		y >= math.MinInt32 && y <= math.MaxInt32 && y == math.Trunc(y)) {
		return gpuPaintDraw{}, fmt.Errorf("sdl3 gpu: command %d requires an integer pixel text origin in int32 range", index)
	}
	if !validGPUText(command.Text) {
		return gpuPaintDraw{}, fmt.Errorf("sdl3 gpu: command %d has invalid single-line UTF-8 text", index)
	}
	c := command.Color
	run := gpuAtlasRun{text: command.Text, origin: image.Pt(int(x), int(y)), tint: color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}}
	if clip := command.RenderClip(); clip != nil {
		bounds := newGPURectBounds(*clip)
		if !bounds.finite() {
			return gpuPaintDraw{}, fmt.Errorf("sdl3 gpu: command %d has non-finite clip bounds", index)
		}
		scissor := bounds.scissor(width, height)
		if scissor.W <= 0 || scissor.H <= 0 {
			return gpuPaintDraw{}, nil
		}
		run.clip = new(image.Rect(int(scissor.X), int(scissor.Y), int(scissor.X+scissor.W), int(scissor.Y+scissor.H)))
	}
	if run.tint.A == 0 || strings.TrimSpace(run.text) == "" {
		return gpuPaintDraw{}, nil
	}
	return gpuPaintDraw{index: index, run: run, font: key}, nil
}

// measureText measures a bounded, single-line run in physical pixels using
// the same face and effective size as paint, without creating an atlas text.
func (r *gpuPaintRenderer) measureText(text, fontPath string, fontSize float32) (ui.Size, error) {
	font, err := r.textFont(text, fontPath, fontSize)
	if err != nil {
		return ui.Size{}, err
	}
	return r.measureTextWithFont(font, text, r.preparation.fonts.measureFunc(fontPath))
}

func (r *gpuPaintRenderer) measureTextWithFont(font *ttf.Font, text string, measureString func(*ttf.Font, string, uint64, *int32, *int32) bool) (ui.Size, error) {
	key := gpuRetainedKey{font: font, text: text}
	entry := r.atlas.retained.peek(key)
	if entry != nil && entry.measurementValid {
		return ui.Size{Width: float32(entry.width), Height: float32(entry.height)}, nil
	}
	var width, height int32
	if !measureString(font, text, uint64(len(text)), &width, &height) {
		return ui.Size{}, gpuFailure("measure GPU paint text", sdl.GetError())
	}
	if entry != nil {
		entry.width, entry.height, entry.measurementValid = width, height, true
	}
	return ui.Size{Width: float32(width), Height: float32(height)}, nil
}

// textFont borrows the same cached font as paint, between submissions.
func (r *gpuPaintRenderer) textFont(text, fontPath string, fontSize float32) (*ttf.Font, error) {
	if r.atlas == nil {
		return nil, errors.New("sdl3 gpu: paint renderer is closed")
	}
	if r.painting {
		return nil, errors.New("sdl3 gpu: cannot borrow text font while paint is in use")
	}
	key, err := r.preparation.fonts.gpuKey(fontPath, fontSize)
	if err != nil {
		return nil, err
	}
	if !validGPUText(text) {
		return nil, errors.New("sdl3 gpu: invalid single-line UTF-8 text")
	}
	if err := r.atlas.loadFonts([]gpuFontKey{key}); err != nil {
		return nil, err
	}
	return r.atlas.fontFor(key), nil
}

// withPaint keeps text and its atlas slots alive while run records and
// consumes the command buffer. Run must wait for submitted work before returning.
func (r *gpuPaintRenderer) withPaint(draws []gpuPaintDraw, images bitmapFrame, clear sdl.FColor, run func(record func(*sdl.GPUCommandBuffer) error) error) error {
	if r.painting {
		return errors.New("sdl3 gpu: paint is already in use")
	}
	r.painting = true
	defer func() { r.painting = false }()

	var fonts gpuPaintFonts
	var paths *pathFrame
	for _, d := range draws {
		if d.path != nil {
			paths = d.path.frame
		}
		if d.run.text != "" && !fonts.add(d.font) {
			return fmt.Errorf("sdl3 gpu: command %d exceeds mixed paint font key limit (%d)", d.index, gpuFontCapacity)
		}
	}
	if paths != nil {
		if r.pathPipeline == nil {
			pipeline, err := newGPUPathPipeline(r.frame.device)
			if err != nil {
				return err
			}
			r.pathPipeline = pipeline
		}
		if err := r.pathPipeline.stage(paths.data); err != nil {
			return err
		}
	}
	if len(images.sources) != 0 {
		if err := r.prepareBitmaps(images); err != nil {
			return err
		}
	}
	if fonts.used != 0 {
		if err := r.atlas.loadFonts(fonts.keys[:fonts.used]); err != nil {
			return err
		}
		if err := r.atlas.ensureEngine(); err != nil {
			return err
		}
	}
	r.textStats = gpuPaintTextStats{}
	geometry := &r.geometry
	defer geometry.reset()
	for i := range draws {
		d := &draws[i]
		if d.run.text == "" {
			// Shapes and effects break text batches even when adjacent text
			// shares the same atlas and clip.
			geometry.batchStart = len(geometry.draws)
			continue
		}
		d.first = len(geometry.draws)
		if err := r.atlas.prepareRun(geometry, r.atlas.fontFor(d.font), d.run, r.frame.width, r.frame.height); err != nil {
			return fmt.Errorf("sdl3 gpu: command %d: %w", d.index, err)
		}
		d.end = len(geometry.draws)
	}
	if err := r.atlas.stageVertices(geometry.vertices); err != nil {
		return err
	}
	upload := r.atlas.vertexUpload(len(geometry.vertices))
	if upload != nil {
		recordUpload := upload
		upload = func(cmd *sdl.GPUCommandBuffer) error {
			if err := recordUpload(cmd); err != nil {
				return err
			}
			r.textStats.vertexUploads++
			r.textStats.uploadedVertices += len(geometry.vertices)
			return nil
		}
	}
	if paths != nil {
		uploadText := upload
		upload = func(cmd *sdl.GPUCommandBuffer) error {
			if uploadText != nil {
				if err := uploadText(cmd); err != nil {
					return err
				}
			}
			return r.pathPipeline.upload(cmd)
		}
	}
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
			if d.first == d.end {
				continue
			}
			if pipeline != r.atlas.pipeline {
				r.atlas.bind(pass)
				pipeline = r.atlas.pipeline
			}
			r.atlas.recordDraws(pass, atlasDraws[d.first:d.end])
			r.textStats.draws += d.end - d.first
		} else if path := d.path; path != nil {
			r.pathPipeline.draw(cmd, pass, path.clip, path.color, path.base, path.evenOdd)
			pipeline = nil
		} else if d.bitmap != nil {
			if pipeline != r.bitmapPipeline.pipeline {
				r.bitmapPipeline.bind(pass)
				pipeline = r.bitmapPipeline.pipeline
			}
			r.drawBitmap(cmd, pass, d)
		} else {
			if pipeline != r.rect {
				sdl.BindGPUGraphicsPipeline(pass, r.rect)
				pipeline = r.rect
			}
			d.rect.record(cmd, pass)
		}
	}
}
