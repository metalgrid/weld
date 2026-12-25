package sdl3

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"testing"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/image/font/gofont/goregular"
)

func TestGPUPaintTextCoalescing(t *testing.T) {
	var textures [2]struct {
		texture sdl.GPUTexture
		_       byte // Distinguish the opaque handles in Go memory.
	}
	a, b := &textures[0].texture, &textures[1].texture
	clip := sdl.Rect{W: 40, H: 30}
	other := sdl.Rect{X: 1, W: 39, H: 30}
	g := gpuAtlasGeometry{coalesce: true}
	for _, d := range []gpuAtlasDraw{
		{a, clip, 0, 3}, {a, clip, 3, 6}, {a, other, 9, 3}, {b, other, 12, 3}, {a, other, 15, 3}, {a, other, 21, 3},
	} {
		g.appendDraw(d)
	}
	g.batchStart = len(g.draws) // A non-text draw intervenes.
	g.appendDraw(gpuAtlasDraw{a, other, 24, 3})
	want := []gpuAtlasDraw{{a, clip, 0, 9}, {a, other, 9, 3}, {b, other, 12, 3}, {a, other, 15, 3}, {a, other, 21, 3}, {a, other, 24, 3}}
	if !slices.Equal(g.draws, want) {
		t.Fatalf("coalesced draws = %v; want %v", g.draws, want)
	}
}

func TestGPUStandaloneAtlasVertexBudget(t *testing.T) {
	// Use three positions and repeated indices to hit the exact standalone
	// limit, then verify an additional triangle is refused before expansion.
	points := [3]sdl.FPoint{{}, {X: 1}, {Y: 1}}
	var indices [6144]int32
	seq := ttf.GPUAtlasDrawSequence{AtlasTexture: new(sdl.GPUTexture), XY: &points[0], UV: &points[0], NumVertices: 3,
		Indices: &indices[0], NumIndices: int32(len(indices)), ImageType: ttf.ImageAlpha}
	g := gpuAtlasGeometry{maxVertices: gpuAtlasMaxVertices}
	clip := image.Rect(0, 0, 8, 8)
	if err := g.appendRun(&seq, gpuAtlasRun{}, clip, 8, 8); err != nil {
		t.Fatalf("standalone limit should fit: %v", err)
	}
	seq.NumIndices = 3
	if err := g.appendRun(&seq, gpuAtlasRun{}, clip, 8, 8); err == nil || err.Error() != "sdl3 gpu: expanded atlas vertex limit (6144) exceeded" {
		t.Fatalf("standalone excess was not refused: %v", err)
	}
}

type gpuWorkloadEvidence struct {
	offset, ink, clipped, delta int
	mode                        string
	stats                       gpuPaintTextStats
}

func checkGPUScrollWorkload(abi *gpuABI, device *sdl.GPUDevice) ([]gpuWorkloadEvidence, error) {
	const width, height = 1920, 1080
	bounds := image.Rect(0, 0, width, height)
	renderer, err := newGPUPaintRenderer(abi, device, width, height)
	if err != nil {
		return nil, err
	}
	defer renderer.close()
	var cpu gpuAtlasFont
	if err := cpu.open(goregular.TTF, workloadFont); err != nil {
		return nil, err
	}
	defer cpu.close()
	workload, err := newScrollWorkload(func(text, path string, size float32) (ui.Size, error) {
		measured, err := renderer.measureText(text, path, size)
		if err != nil {
			return ui.Size{}, err
		}
		var w, h int32
		if !ttf.GetStringSize(cpu.font, text, uint64(len(text)), &w, &h) {
			return ui.Size{}, gpuFailure("measure independent CPU workload label", sdl.GetError())
		}
		if measured != (ui.Size{Width: float32(w), Height: float32(h)}) {
			return ui.Size{}, fmt.Errorf("measured %v, CPU measured %dx%d", measured, w, h)
		}
		return measured, nil
	})
	if err != nil {
		return nil, err
	}

	// Independent intersection of the fixture's parent and child clips.
	clip := image.Rect(44, 44, 1833, 1025)
	vertices, upload := renderer.atlas.vertices, renderer.atlas.upload
	var scratch *gpuAtlasVertex
	var first *image.RGBA
	var saved []byte
	var evidence []gpuWorkloadEvidence
	for _, frame := range []struct {
		offset int
		mode   string
	}{{0, "clipped"}, {7, "clipped"}, {19, "clipped"}, {0, "unclipped control"}, {0, "replay"}} {
		commands, err := workload.commands(frame.offset)
		if err != nil {
			return nil, err
		}
		wantClip := &clip
		if frame.mode == "unclipped control" {
			wantClip = nil
			commands = slices.Clone(commands)
			for i := range commands[1:] {
				commands[i+1].Clip = nil
			}
		}
		want := image.NewRGBA(bounds)
		black := color.RGBA{A: 255}
		draw.Draw(want, bounds, image.NewUniform(black), image.Point{}, draw.Src)
		result := gpuWorkloadEvidence{offset: frame.offset, mode: frame.mode}
		for _, command := range commands[1:] {
			visible, clipped, err := referenceGPUAtlasRun(want, cpu.font, gpuAtlasRun{text: command.Text,
				origin: image.Pt(int(command.Rect.X), int(command.Rect.Y)), clip: wantClip, tint: color.NRGBA{255, 255, 255, 255}})
			if err != nil {
				return nil, fmt.Errorf("CPU workload label %q: %w", command.Text, err)
			}
			result.ink += visible
			result.clipped += clipped
		}
		if result.ink == 0 || wantClip != nil && result.clipped == 0 {
			return nil, fmt.Errorf("offset %d: ineffective CPU clip fixture: %+v", frame.offset, result)
		}
		got, err := renderer.render(commands)
		if err != nil {
			return nil, fmt.Errorf("offset %d (%s): %w", frame.offset, frame.mode, err)
		}
		result.stats = renderer.textStats
		if result.stats != (gpuPaintTextStats{draws: 1, vertexUploads: 1, uploadedVertices: 18000}) {
			return nil, fmt.Errorf("offset %d: unexpected text recording counts: %+v", frame.offset, result.stats)
		}
		if got.Bounds() != bounds || got.Stride != width*4 || len(got.Pix) != width*height*4 {
			return nil, fmt.Errorf("offset %d: unexpected readback layout: %v, stride %d, bytes %d", frame.offset, got.Bounds(), got.Stride, len(got.Pix))
		}
		if scratch == nil {
			scratch = &renderer.geometry.vertices[:1][0]
		}
		if renderer.atlas.vertices != vertices || renderer.atlas.upload != upload || &renderer.geometry.vertices[:1][0] != scratch {
			return nil, fmt.Errorf("offset %d: vertex resources were not reused", frame.offset)
		}
		if first == nil {
			first, saved = got, bytes.Clone(got.Pix)
		} else if !bytes.Equal(first.Pix, saved) || bytes.Equal(got.Pix, saved) != (frame.mode == "replay") {
			return nil, fmt.Errorf("offset %d (%s): scroll or replay failed to preserve independent readbacks", frame.offset, frame.mode)
		}
		var revealed int
		for y := range height {
			for x := range width {
				p := image.Pt(x, y)
				gp, wp := got.RGBAAt(x, y), want.RGBAAt(x, y)
				delta := gpuPaintPixelDelta(gp, wp)
				result.delta = max(result.delta, delta)
				if delta > 2 || gp.A != 255 || (gp == black) != (wp == black) {
					return nil, fmt.Errorf("offset %d (%s) pixel %v = %v, want %v (delta %d)", frame.offset, frame.mode, p, gp, wp, delta)
				}
				if wantClip == nil {
					clipped := first.RGBAAt(x, y)
					if p.In(clip) && gp != clipped || !p.In(clip) && clipped != black {
						return nil, fmt.Errorf("clip changed a pixel inside the intersection or leaked ink outside at %v", p)
					}
					if !p.In(clip) && gp != black {
						revealed++
					}
				}
			}
		}
		if wantClip == nil {
			if revealed != evidence[0].clipped {
				return nil, fmt.Errorf("unclipped control revealed %d ink pixels; CPU reference clipped %d", revealed, evidence[0].clipped)
			}
			result.clipped = revealed
		}
		evidence = append(evidence, result)
	}
	return evidence, nil
}
