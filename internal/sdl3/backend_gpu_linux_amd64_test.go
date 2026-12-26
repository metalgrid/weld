package sdl3

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	gpuPlatformChild = "weld-gpu-platform-child"
	gpuPlatformPass  = "WELD_GPU_PLATFORM_VALIDATED"
)

var (
	gpuPlatformFrame FrameResult
	gpuPlatformError error
)

var platformGPUClear = ui.Color{R: 23, G: 58, B: 91, A: 255}

func TestGPUPlatform(t *testing.T) {
	if !superviseGPU(t, gpuPlatformChild, gpuPlatformPass) {
		return
	}
	if gpuPlatformError != nil {
		t.Fatal(gpuPlatformError)
	}
	path := filepath.Join(t.TempDir(), "frame.png")
	if err := gpuPlatformFrame.WriteScreenshot(path); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pngFrame, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	bounds := gpuPlatformFrame.Screenshot.Bounds()
	if pngFrame.Bounds() != bounds || color.RGBAModel.Convert(pngFrame.At(bounds.Max.X-1, bounds.Max.Y-1)) != color.RGBA(platformGPUClear) {
		t.Fatal("PNG did not preserve the drawable bounds and opaque background")
	}
	fmt.Println(gpuPlatformPass)
}

func checkGPUPlatform() (_ FrameResult, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Exercise explicit startup and cleanup before selecting GPU through auto.
	explicit, err := NewPlatformWithBackend("Weld explicit GPU proof", 240, 150, BackendGPU)
	if err != nil {
		return FrameResult{}, err
	}
	selectionOK := explicit.Backend() == BackendGPU && explicit.FallbackReason() == nil && explicit.renderer == nil
	if err := explicit.Close(); err != nil {
		return FrameResult{}, err
	}
	if !selectionOK || sdl.GetCurrentVideoDriver() != "" {
		return FrameResult{}, errors.New("sdl3 gpu: explicit selection or shutdown did not exclusively own SDL")
	}
	p, err := NewPlatformWithBackend("Weld auto GPU proof", 240, 150, BackendAuto)
	if err != nil {
		return FrameResult{}, err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	b, ok := p.gpu.(*platformGPUBackend)
	if !ok || p.Backend() != BackendGPU || p.FallbackReason() != nil || p.renderer != nil || sdl.GetRenderer(p.window) != nil {
		return FrameResult{}, fmt.Errorf("sdl3 gpu: auto selected %q: %v", p.Backend(), p.FallbackReason())
	}
	windows := sdl.GetWindows()
	if len(windows) != 1 || windows[0] != p.window {
		return FrameResult{}, fmt.Errorf("sdl3 gpu: expected exactly one owned window, found %d", len(windows))
	}
	for _, err := range []error{p.Clear(0, 0, 0, 255), p.Render(nil), p.Present(), p.Screenshot("")} {
		if err == nil || !strings.Contains(err.Error(), "requires the SDL renderer") {
			return FrameResult{}, fmt.Errorf("sdl3 gpu: renderer-only call was not refused: %v", err)
		}
	}
	const text, fontSize = "Weld Aéj  ", 17.625
	commands := []ui.PaintCommand{
		{Type: ui.PaintRect, Rect: ui.Rect{Width: 8, Height: 8}, Color: ui.Color{R: 194, G: 35, B: 86, A: 255}},
		{Type: ui.PaintText, Rect: ui.Rect{X: 12, Y: 16}, Text: text, FontSize: fontSize, Color: ui.Color{R: 248, G: 223, B: 81, A: 255}},
	}
	if _, err := drawGPUPlatformFrame(p, commands, false); err != nil {
		return FrameResult{}, err
	}
	if b.presenter.paint.frame.transfer != nil {
		return FrameResult{}, errors.New("sdl3 gpu: uncaptured platform frame allocated a transfer buffer")
	}

	// Simulate SDL reporting a temporarily unavailable swapchain. The paint
	// and cancellation still use a real GPU command buffer.
	acquire := b.presenter.api.acquire
	b.presenter.api.acquire = func(*sdl.GPUCommandBuffer, *sdl.Window, **sdl.GPUTexture, *uint32, *uint32) bool { return true }
	skipped, err := p.DrawFrame(platformGPUClear, commands, true)
	b.presenter.api.acquire = acquire
	if err != nil || skipped != (FrameResult{}) {
		return FrameResult{}, fmt.Errorf("sdl3 gpu: platform skip = %v, %v; want zero result without error", skipped, err)
	}
	frame, err := drawGPUPlatformFrame(p, commands, true)
	if err != nil {
		return FrameResult{}, err
	}
	logical, err := p.WindowSize()
	if err != nil {
		return FrameResult{}, err
	}
	var dw, dh int32
	if logical.Width <= 0 || logical.Height <= 0 || !sdl.GetWindowSizeInPixels(p.window, &dw, &dh) || dw <= 0 || dh <= 0 {
		return FrameResult{}, errors.New("sdl3 gpu: platform viewport has no usable dimensions")
	}
	bounds := image.Rect(0, 0, int(dw), int(dh))
	if frame.Screenshot == nil || frame.Screenshot.Bounds() != bounds {
		return FrameResult{}, fmt.Errorf("sdl3 gpu: frame capture does not match drawable %v", bounds)
	}
	bg := color.RGBA(platformGPUClear)
	if frame.Screenshot.RGBAAt(int(dw)-1, int(dh)-1) != bg || frame.Screenshot.RGBAAt(0, 0) != color.RGBA(commands[0].Color) {
		return FrameResult{}, errors.New("sdl3 gpu: platform capture has incorrect background or rectangle pixels")
	}
	sx, sy := float64(dw)/float64(logical.Width), float64(dh)/float64(logical.Height)
	metrics, err := checkGPUPlatformText(p, commands[1], sx, sy)
	if err != nil {
		return FrameResult{}, err
	}
	ink := 0
	for y := int(12 * sy); y < int(dh); y++ {
		for x := range int(dw) {
			if frame.Screenshot.RGBAAt(x, y) != bg {
				ink++
			}
		}
	}
	if ink == 0 {
		return FrameResult{}, errors.New("sdl3 gpu: platform capture did not contain text ink")
	}
	gpu := p.session.gpuDevice.device
	props := sdl.GetGPUDeviceProperties(gpu.device)
	fmt.Printf("video=%s backend=%s physical=%q logical=%v drawable=%v text=%v (%d ink pixels)\n",
		sdl.GetCurrentVideoDriver(), sdl.GetGPUDeviceDriver(gpu.device), sdl.GetStringProperty(props, sdl.PropGPUDeviceNameString, ""),
		logical, bounds.Size(), metrics, ink)

	// A native failure closes the GPU device without starting an SDL renderer.
	b.presenter.api.acquire = func(*sdl.GPUCommandBuffer, *sdl.Window, **sdl.GPUTexture, *uint32, *uint32) bool { return false }
	failed, err := p.DrawFrame(platformGPUClear, commands, true)
	if !errors.Is(err, ErrGPUDeviceFailed) || !strings.Contains(err.Error(), "acquire swapchain texture") || failed != (FrameResult{}) ||
		p.session.gpuDevice.device != nil || gpu.device != nil || gpu.abi != nil || b.presenter != nil || p.renderer != nil ||
		p.Backend() != BackendGPU || p.FallbackReason() != nil {
		return FrameResult{}, fmt.Errorf("sdl3 gpu: platform did not tear down the failed GPU backend: %v, %v", failed, err)
	}
	if _, err := p.DrawFrame(platformGPUClear, commands, false); !errors.Is(err, ErrGPUDeviceFailed) {
		return FrameResult{}, fmt.Errorf("sdl3 gpu: platform silently retried a terminal backend: %v", err)
	}
	if _, err := p.ShapeText(text, "", fontSize); !errors.Is(err, ErrGPUDeviceFailed) {
		return FrameResult{}, fmt.Errorf("sdl3 gpu: platform shaped with a terminal backend: %v", err)
	}
	return frame, nil
}

func checkGPUPlatformText(p *Platform, cmd ui.PaintCommand, sx, sy float64) (ui.Size, error) {
	got, err := p.MeasureText(cmd.Text, cmd.FontPath, cmd.FontSize)
	if err != nil {
		return ui.Size{}, err
	}
	layout, err := p.ShapeText(cmd.Text, cmd.FontPath, cmd.FontSize)
	if err != nil {
		return ui.Size{}, err
	}
	if layout.Size != got {
		return ui.Size{}, fmt.Errorf("sdl3 gpu: shaped size %v differs from measured %v", layout.Size, got)
	}
	unsupported := strings.Repeat("a", gpuAtlasMaxUTF8+1)
	if _, err := p.ShapeText(unsupported, cmd.FontPath, cmd.FontSize); !errors.Is(err, ui.ErrTextShapeUnsupported) {
		return ui.Size{}, fmt.Errorf("sdl3 gpu: expected unsupported geometry beyond the atlas byte limit, got %v", err)
	}
	// Close the independent font before Platform tears down SDL_ttf.
	var cpu gpuAtlasFont
	defer cpu.close()
	if err := cpu.open(goregular.TTF, float32(float64(cmd.FontSize)*sy)); err != nil {
		return ui.Size{}, err
	}
	var w, h int32
	if !ttf.GetStringSize(cpu.font, cmd.Text, uint64(len(cmd.Text)), &w, &h) || w <= 0 || h <= 0 {
		return ui.Size{}, gpuFailure("measure independent CPU text", sdl.GetError())
	}
	want := ui.Size{Width: float32(float64(w) / sx), Height: float32(float64(h) / sy)}
	if got != want {
		return ui.Size{}, fmt.Errorf("sdl3 gpu: platform logical measurement %v; want %v", got, want)
	}
	native := ttf.CreateText(nil, cpu.font, cmd.Text, uint64(len(cmd.Text)))
	if native == nil {
		return ui.Size{}, gpuFailure("shape independent CPU text", sdl.GetError())
	}
	defer ttf.DestroyText(native)
	if len(layout.Clusters) == 0 {
		return ui.Size{}, errors.New("sdl3 gpu: expected shaped clusters")
	}
	for _, c := range layout.Clusters {
		var sub ttf.SubString
		if !ttf.GetTextSubString(native, int32(c.Start), &sub) {
			return ui.Size{}, gpuFailure("query independent CPU cluster", sdl.GetError())
		}
		want := ui.Rect{X: float32(float64(sub.Rect.X) / sx), Y: float32(float64(sub.Rect.Y) / sy),
			Width: float32(float64(sub.Rect.W) / sx), Height: float32(float64(sub.Rect.H) / sy)}
		if c.Bounds != want || c.End-c.Start != int(sub.Length) {
			return ui.Size{}, fmt.Errorf("sdl3 gpu: shaped cluster %v differs from scaled native cluster %v", c, want)
		}
	}
	var end ttf.SubString
	if !ttf.GetTextSubString(native, int32(len(cmd.Text)), &end) {
		return ui.Size{}, gpuFailure("query independent CPU endpoint", sdl.GetError())
	}
	caret, err := layout.CaretAt(len(cmd.Text))
	wantEnd := ui.Rect{X: float32(float64(end.Rect.X) / sx), Y: float32(float64(end.Rect.Y) / sy), Height: float32(float64(end.Rect.H) / sy)}
	if err != nil || caret != wantEnd || layout.HitTest(wantEnd.X) != len(cmd.Text) {
		return ui.Size{}, fmt.Errorf("sdl3 gpu: logical endpoint %v, %v; want %v", caret, err, wantEnd)
	}
	return got, nil
}

func drawGPUPlatformFrame(p *Platform, commands []ui.PaintCommand, capture bool) (FrameResult, error) {
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		sdl.PumpEvents()
		frame, err := p.DrawFrame(platformGPUClear, commands, capture)
		if err != nil || frame.Presented {
			return frame, err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return FrameResult{}, errors.New("sdl3 gpu: platform did not present a frame before deadline")
}
