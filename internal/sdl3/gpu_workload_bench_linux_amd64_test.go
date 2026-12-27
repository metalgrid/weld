package sdl3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	hardwareScrollChild = "weld-hardware-scroll-bench-child"
	hardwareScrollPass  = "WELD_HARDWARE_SCROLL_BENCH_COMPLETED"
	hardwareScrollLimit = 2 * time.Minute
	hardwareScrollWarm  = 120
	hardwareScrollCount = 600
	hardwareScrollRuns  = 5
)

var hardwareScrollError error

// Run in a local Wayland session: WELD_GPU_WORKLOAD_BENCH=1 go test -count=1 -v ./internal/sdl3 -run '^TestGPUWorkloadBenchmark$'.
func TestGPUWorkloadBenchmark(t *testing.T) {
	switch os.Getenv("WELD_GPU_WORKLOAD_BENCH") {
	case "":
		t.Skip("set WELD_GPU_WORKLOAD_BENCH=1 to run the hardware scrolling benchmark")
	case "1":
	default:
		t.Fatal("sdl3 workload: set WELD_GPU_WORKLOAD_BENCH=1 to request the benchmark")
	}
	if os.Args[0] == hardwareScrollChild {
		if hardwareScrollError != nil {
			t.Fatal(hardwareScrollError)
		}
		fmt.Println(hardwareScrollPass)
		return
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), hardwareScrollLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestGPUWorkloadBenchmark$", "-test.v")
	cmd.WaitDelay = 2 * time.Second
	cmd.Args[0] = hardwareScrollChild // Only the supervised launch selects native main-thread setup.
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER=wayland")
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("sdl3 workload: hardware benchmark exceeded %s: %v\n%s", hardwareScrollLimit, ctx.Err(), output)
	}
	if err != nil || !bytes.Contains(output, []byte("\n"+hardwareScrollPass+"\n")) {
		t.Fatalf("sdl3 workload: hardware benchmark did not complete: %v\n%s", err, output)
	}
	t.Logf("\n%s", output)
}

type hardwareScrollBenchmark struct {
	abi      *gpuABI
	device   *sdl.GPUDevice
	workload *scrollWorkload
}

func runHardwareScrollBenchmark() error {
	started := time.Now()
	_, err := withHardwareGPU(func(abi *gpuABI, device *sdl.GPUDevice) error {
		deviceSetup := time.Since(started)
		if video := sdl.GetCurrentVideoDriver(); video != "wayland" {
			return fmt.Errorf("sdl3 workload: require Wayland, got %q", video)
		}
		props := sdl.GetGPUDeviceProperties(device)
		major, minor, patch := sdl.GetVersion()
		tmaj, tmin, tpatch := ttf.Version()
		fmt.Printf("SDL %d.%d.%d SDL_ttf %d.%d.%d video=wayland backend=vulkan hardware_required=true adapter=%q driver=%q version=%q info=%q Go=%s GOMAXPROCS=%d\n",
			major, minor, patch, tmaj, tmin, tpatch,
			sdl.GetStringProperty(props, sdl.PropGPUDeviceNameString, ""),
			sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverNameString, ""),
			sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverVersionString, ""),
			sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverInfoString, ""), runtime.Version(), runtime.GOMAXPROCS(0))
		fmt.Printf("Both targets: %dx%d 1x RGBA8 offscreen, no window/swapchain/scanout/vsync; %d labels at %dpx, %d scroll offsets\n",
			workloadWidth, workloadHeight, workloadLabels, workloadFont, workloadOffsets)
		fmt.Printf("Timing: cached SDL gpu renderer draw + offscreen RenderPresent vs direct SDL_GPU paint + submit; same device, both wait GPU idle per frame. No readback in timings. %d warmup + %d timed frames per path per repeat, %d alternating-order repeats.\n",
			hardwareScrollWarm, hardwareScrollCount, hardwareScrollRuns)
		fixtureStart := time.Now()
		workload, err := measureHardwareScrollFixture()
		if err != nil {
			return err
		}
		fmt.Printf("setup common: video+device=%s fixture=%s\n", deviceSetup, time.Since(fixtureStart))
		b := hardwareScrollBenchmark{abi: abi, device: device, workload: workload}
		if err := b.validate(); err != nil {
			return err
		}
		return b.measure()
	})
	return err
}

func measureHardwareScrollFixture() (*scrollWorkload, error) {
	if !ttf.Init() {
		return nil, gpuFailure("initialize SDL_ttf for workload measurement", sdl.GetError())
	}
	defer ttf.Quit()
	var font gpuAtlasFont
	if err := font.open(goregular.TTF, workloadFont); err != nil {
		return nil, err
	}
	defer font.close()
	return newScrollWorkload(func(label, _ string, _ float32) (ui.Size, error) {
		var w, h int32
		if !ttf.GetStringSize(font.font, label, uint64(len(label)), &w, &h) {
			return ui.Size{}, gpuFailure("measure workload label", sdl.GetError())
		}
		return ui.Size{Width: float32(w), Height: float32(h)}, nil
	})
}

func (b hardwareScrollBenchmark) newSDL() (_ *cachedWorkloadSDL, _ *sdl.GPUTexture, err error) {
	// The offscreen GPU renderer documents RenderPresent as its frame submission
	// boundary. A window would tie that boundary to swapchain rules and extents.
	renderer := sdl.CreateGPURenderer(b.device, nil)
	if renderer == nil {
		return nil, nil, gpuFailure("create offscreen SDL GPU renderer", sdl.GetError())
	}
	defer func() {
		if err != nil {
			sdl.DestroyRenderer(renderer)
		}
	}()
	if name := sdl.GetRendererName(renderer); name != "gpu" || sdl.GetGPURendererDevice(renderer) != b.device {
		return nil, nil, fmt.Errorf("sdl3 workload: SDL renderer %q does not use the benchmark hardware GPU device", name)
	}
	var vsync int32
	if !sdl.GetRenderVSync(renderer, &vsync) {
		return nil, nil, gpuFailure("query offscreen SDL renderer vsync", sdl.GetError())
	}
	if vsync != 0 {
		return nil, nil, fmt.Errorf("sdl3 workload: require unpaced offscreen SDL rendering, got vsync=%d", vsync)
	}
	target := sdl.CreateTexture(renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessTarget, workloadWidth, workloadHeight)
	if target == nil || !sdl.SetRenderTarget(renderer, target) {
		return nil, nil, gpuFailure("select offscreen SDL RGBA8 target", sdl.GetError())
	}
	native := (*sdl.GPUTexture)(sdl.GetPointerProperty(sdl.GetTextureProperties(target), sdl.PropTextureGPUTexturePointer, nil))
	if native == nil {
		return nil, nil, errors.New("sdl3 workload: SDL renderer did not expose its GPU target texture")
	}
	baseline, err := prepareWorkloadSDLTarget(&Platform{renderer: renderer}, b.workload, target)
	if err != nil {
		return nil, nil, err
	}
	if err := b.waitIdle(); err != nil {
		baseline.close()
		return nil, nil, err
	}
	return baseline, native, nil
}

func (b hardwareScrollBenchmark) newGPU() (*gpuPaintRenderer, error) {
	frame, err := b.abi.frameAPI().newTarget(b.device, workloadWidth, workloadHeight, sdl.GPUTextureUsageColorTarget)
	if err != nil {
		return nil, err
	}
	return newGPUPaintRendererForFrame(b.abi, frame, nil)
}

func (b hardwareScrollBenchmark) waitIdle() error {
	if !b.abi.waitIdle(b.device) {
		return gpuFailure("wait for workload GPU completion", sdl.GetError())
	}
	return nil
}

func (b hardwareScrollBenchmark) drawSDL(baseline *cachedWorkloadSDL, offset int) error {
	if err := baseline.draw(offset); err != nil {
		return err
	}
	// The offscreen renderer borrows the device; its Platform does not own SDL.
	if !sdl.RenderPresent(baseline.platform.renderer) {
		return gpuFailure("present offscreen SDL GPU renderer", sdl.GetError())
	}
	return b.waitIdle()
}

func (b hardwareScrollBenchmark) drawGPU(r *gpuPaintRenderer, offset int) error {
	commands, err := b.workload.commands(offset)
	if err != nil {
		return err
	}
	draws, err := r.prepare(commands)
	if err != nil {
		return err
	}
	if err := r.withPaint(draws, bitmapFrame{}, sdl.FColor{}, func(record func(*sdl.GPUCommandBuffer) error) error {
		cmd := sdl.AcquireGPUCommandBuffer(b.device)
		if cmd == nil {
			return gpuFailure("acquire workload command buffer", sdl.GetError())
		}
		if err := record(cmd); err != nil {
			if !b.abi.cancel(cmd) {
				return errors.Join(err, gpuFailure("cancel workload command buffer", sdl.GetError()))
			}
			return err
		}
		if !sdl.SubmitGPUCommandBuffer(cmd) {
			return errors.Join(gpuFailure("submit workload command buffer", sdl.GetError()), b.waitIdle())
		}
		return b.waitIdle() // Keep SDL_ttf atlas slots alive until the GPU is done.
	}); err != nil {
		return err
	}
	if r.textStats != (gpuPaintTextStats{draws: 1, vertexUploads: 1, uploadedVertices: workloadLabels * 18}) {
		return fmt.Errorf("sdl3 workload: offset %d unexpected direct GPU text statistics: %+v", offset, r.textStats)
	}
	return nil
}

func (b hardwareScrollBenchmark) validate() error {
	baseline, native, err := b.newSDL()
	if err != nil {
		return err
	}
	defer sdl.DestroyRenderer(baseline.platform.renderer) // The renderer owns the texture.
	defer baseline.close()
	atlas, err := b.newGPU()
	if err != nil {
		return err
	}
	defer atlas.close()
	if err := atlas.frame.ensureTransfer(); err != nil {
		return err
	}
	// Download directly from both textures after submission and idle, without
	// calling SDL_RenderReadPixels, which could flush pending renderer work.
	sdlFrame := *atlas.frame
	sdlFrame.target = native
	var previous *image.RGBA
	for _, offset := range [...]int{0, 7, 19} {
		if err := b.drawSDL(baseline, offset); err != nil {
			return err
		}
		ref, err := sdlFrame.render(func(cmd *sdl.GPUCommandBuffer) error { return b.abi.recordDownload(cmd, &sdlFrame) })
		if err != nil {
			return err
		}
		if err := b.drawGPU(atlas, offset); err != nil {
			return err
		}
		got, err := atlas.frame.render(func(cmd *sdl.GPUCommandBuffer) error { return b.abi.recordDownload(cmd, atlas.frame) })
		if err != nil {
			return err
		}
		if err := compareHardwareScrollPixels(offset, ref, got); err != nil {
			return err
		}
		if previous != nil && bytes.Equal(previous.Pix, got.Pix) {
			return fmt.Errorf("sdl3 workload: offset %d did not scroll the source pixels", offset)
		}
		previous = got
	}
	return nil
}

func compareHardwareScrollPixels(offset int, ref, got *image.RGBA) error {
	bounds := image.Rect(0, 0, workloadWidth, workloadHeight)
	for _, img := range []*image.RGBA{ref, got} {
		if img == nil || img.Rect != bounds || img.Stride != workloadWidth*4 || len(img.Pix) != workloadWidth*workloadHeight*4 {
			return fmt.Errorf("sdl3 workload: offset %d unexpected source image layout", offset)
		}
	}
	clip := image.Rect(44, 44, 1833, 1025) // Independent intersection of fixture clips.
	black := color.RGBA{A: 255}
	var inkSDL, inkGPU, coverageDiff, deltaPixels, maxDelta, invalid int
	for y := range workloadHeight {
		for x := range workloadWidth {
			s, g := ref.RGBAAt(x, y), got.RGBAAt(x, y)
			sInk, gInk := s != black, g != black
			if sInk {
				inkSDL++
			}
			if gInk {
				inkGPU++
			}
			if sInk != gInk {
				coverageDiff++
			}
			if (sInk || gInk) && !image.Pt(x, y).In(clip) || s.A != 255 || g.A != 255 {
				invalid++
			}
			delta := gpuPaintPixelDelta(s, g)
			if delta != 0 {
				deltaPixels++
				maxDelta = max(maxDelta, delta)
			}
		}
	}
	fmt.Printf("pixel parity offset=%d ink_SDL=%d ink_GPU=%d coverage_diff=%d differing_pixels=%d max_channel_delta=%d clip_or_alpha_violations=%d\n",
		offset, inkSDL, inkGPU, coverageDiff, deltaPixels, maxDelta, invalid)
	if min(inkSDL, inkGPU) < 10_000 || coverageDiff != 0 || maxDelta > 2 || invalid != 0 {
		return fmt.Errorf("sdl3 workload: offset %d failed pixel parity (require substantial ink, exact coverage, opaque clipped output, max delta 2)", offset)
	}
	return nil
}

func (b hardwareScrollBenchmark) measure() error {
	// Fresh renderer and atlas resources, not a cold process/device/driver.
	start := time.Now()
	baseline, _, err := b.newSDL()
	if err != nil {
		return err
	}
	sdlSetup := time.Since(start)
	defer sdl.DestroyRenderer(baseline.platform.renderer)
	defer baseline.close()
	start = time.Now()
	atlas, err := b.newGPU()
	if err != nil {
		return err
	}
	defer atlas.close()
	fmt.Printf("setup per path: cached_SDL=%s (renderer/target/1000 prepared texts), direct_GPU=%s (target/pipelines/engine/buffers; first draw loads font/glyphs)\n",
		sdlSetup, time.Since(start))
	paths := [...]hardwareScrollPath{
		{name: "cached_SDL", draw: func(offset int) error { return b.drawSDL(baseline, offset) }},
		{name: "direct_GPU", draw: func(offset int) error { return b.drawGPU(atlas, offset) }},
	}
	for _, path := range paths {
		start := time.Now()
		if err := path.draw(0); err != nil {
			return fmt.Errorf("%s first draw: %w", path.name, err)
		}
		fmt.Printf("cold first draw with fresh path resources (device already initialized), %s: %s\n", path.name, time.Since(start))
	}
	for repeat := range hardwareScrollRuns {
		for i := range paths {
			path := paths[(repeat+i)%len(paths)]
			if err := path.measure(repeat + 1); err != nil {
				return fmt.Errorf("%s repeat %d: %w", path.name, repeat+1, err)
			}
		}
	}
	stats := atlas.textStats
	fmt.Printf("explicit application uploads/frame: cached_SDL=0 (SDL/SDL_ttf internal transfers uncounted), direct_GPU=%d vertex upload, %d vertices, %d bytes, %d text draw; SDL_ttf internal glyph transfers uncounted\n",
		stats.vertexUploads, stats.uploadedVertices, stats.uploadedVertices*int(gpuAtlasVertexSize), stats.draws)
	return nil
}

type hardwareScrollPath struct {
	name string
	draw func(int) error
}

func (p hardwareScrollPath) measure(repeat int) error {
	for i := range hardwareScrollWarm {
		if err := p.draw(i % workloadOffsets); err != nil {
			return fmt.Errorf("warmup frame %d: %w", i, err)
		}
	}
	var samples [hardwareScrollCount]time.Duration
	// The child does not run other tests during sampling. These counters are
	// process-wide Go heap allocations, not SDL, driver or native allocations.
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	wallStart := time.Now()
	for i := range samples {
		start := time.Now()
		if err := p.draw(i % workloadOffsets); err != nil {
			return fmt.Errorf("timed frame %d: %w", i, err)
		}
		samples[i] = time.Since(start)
	}
	wall := time.Since(wallStart)
	runtime.ReadMemStats(&after)
	slices.Sort(samples[:])
	pctl := func(p int) time.Duration { return samples[(p*len(samples)+99)/100-1] }
	fmt.Printf("warm repeat=%d path=%s n=%d p50=%s p95=%s p99=%s wall=%s serial_completed_fps=%.2f Go_allocs/frame=%.2f Go_bytes/frame=%.2f\n",
		repeat, p.name, len(samples), pctl(50), pctl(95), pctl(99), wall, float64(len(samples))/wall.Seconds(),
		float64(after.Mallocs-before.Mallocs)/float64(len(samples)), float64(after.TotalAlloc-before.TotalAlloc)/float64(len(samples)))
	return nil
}
