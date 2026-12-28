package sdl3

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

const (
	gpuSessionChild = "weld-gpu-session-child"
	gpuSessionPass  = "WELD_GPU_SESSION_VALIDATED"
)

var gpuSessionError error

func TestGPUSession(t *testing.T) {
	if !superviseGPU(t, gpuSessionChild, gpuSessionPass) {
		return
	}
	if gpuSessionError != nil {
		t.Fatal(gpuSessionError)
	}
	fmt.Println(gpuSessionPass)
}

func checkGPUSession() (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	session, err := OpenSession()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, session.Close()) }()
	renderer, err := session.NewPlatform("Weld shared session renderer", 180, 130, BackendRenderer)
	if err != nil {
		return err
	}
	if session.gpuDevice.device != nil || session.gpuDevice.leases != 0 {
		return errors.New("sdl3 gpu: opening the renderer eagerly allocated a Vulkan device")
	}
	if err := checkSessionRenderer(renderer); err != nil {
		return err
	}
	for _, closeFirst := range []bool{true, false} {
		if err := session.checkGPUPair(closeFirst); err != nil {
			return fmt.Errorf("sdl3 gpu: close first-opened window first = %t: %w", closeFirst, err)
		}
		if err := checkSessionRenderer(renderer); err != nil {
			return err
		}
	}

	reopened, err := session.NewPlatform("Weld final GPU window", 210, 135, BackendGPU)
	if err != nil {
		return err
	}
	if _, err := drawGPUPlatformFrame(reopened, nil, false); err != nil {
		return err
	}
	device := session.gpuDevice.device
	if err := session.checkGPUPresentationBudget(reopened); err != nil {
		return err
	}
	if err := session.Close(); err != nil {
		return err
	}
	if session.gpuDevice.device != nil || device.device != nil || device.abi != nil ||
		reopened.window != nil || reopened.gpu != nil || renderer.window != nil || sdl.GetCurrentVideoDriver() != "" {
		return errors.New("sdl3 gpu: mixed session shutdown left native resources alive")
	}
	return nil
}

func (s *Session) checkGPUPair(closeFirst bool) error {
	invalid, err := nativeRejectedFont()
	if err != nil {
		return err
	}
	first, err := s.NewPlatformWithOptions(PlatformOptions{Title: "Weld shared GPU first", Width: 240, Height: 150, Backend: BackendGPU, Fonts: map[string]ui.Font{"bad": invalid}})
	if err != nil {
		return err
	}
	device := s.gpuDevice.device
	second, err := s.NewPlatform("Weld shared GPU second", 260, 170, BackendAuto)
	if err != nil {
		return err
	}
	a, firstOK := first.gpu.(*platformGPUBackend)
	b, secondOK := second.gpu.(*platformGPUBackend)
	if !firstOK || !secondOK || second.FallbackReason() != nil || s.gpuDevice.device != device || s.gpuDevice.leases != 2 ||
		a.presenter.device != device.device || b.presenter.device != device.device || a.presenter.window == b.presenter.window ||
		a.presenter.paint.atlas == b.presenter.paint.atlas || a.presenter.paint.frame == b.presenter.paint.frame {
		return fmt.Errorf("sdl3 gpu: windows did not share exactly the device; auto fallback: %v", second.FallbackReason())
	}
	// A face rejected before submission must not poison either presenter.
	_, err = first.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{{Type: ui.PaintText, Text: "Bad", FontPath: "bad", FontSize: 16, Color: ui.Color{A: 255}}}, false)
	if !errors.Is(err, errApplicationFont) || errors.Is(err, ErrGPUDeviceFailed) {
		return fmt.Errorf("registered font rejection: %v", err)
	}
	firstLabel := gpuSessionLabel{text: "Alpha 17", fill: ui.Color{R: 224, G: 65, B: 18, A: 255}}
	secondLabel := gpuSessionLabel{text: "Bravo & violet", fill: ui.Color{R: 18, G: 65, B: 224, A: 255}}
	beforeA, err := firstLabel.checkFrame(first)
	if err != nil {
		return err
	}
	beforeB, err := secondLabel.checkFrame(second)
	if err != nil {
		return err
	}
	oldA, oldB := a.presenter.paint.frame, b.presenter.paint.frame
	atlasA, atlasB := a.presenter.paint.atlas, b.presenter.paint.atlas

	if !sdl.SetWindowSize(first.window, 340, 220) || !sdl.SyncWindow(first.window) {
		return gpuFailure("resize and sync first shared GPU window", sdl.GetError())
	}
	afterA, err := firstLabel.checkFrame(first)
	if err != nil {
		return err
	}
	afterB, err := secondLabel.checkFrame(second)
	if err != nil {
		return err
	}
	if afterA == beforeA || afterB != beforeB || a.presenter.paint.frame == oldA || oldA.target != nil || oldA.transfer != nil ||
		b.presenter.paint.frame != oldB || a.presenter.paint.atlas != atlasA || b.presenter.paint.atlas != atlasB {
		return errors.New("sdl3 gpu: resizing one window did not replace only its own target")
	}

	closing, survivor, survivorLabel := second, first, firstLabel
	closingBackend, survivingBackend := b, a
	if closeFirst {
		closing, survivor, survivorLabel = first, second, secondLabel
		closingBackend, survivingBackend = a, b
	}
	if err := closing.Close(); err != nil {
		return err
	}
	if closingBackend.presenter != nil || s.gpuDevice.device != device || device.abi == nil || s.gpuDevice.leases != 1 {
		return errors.New("sdl3 gpu: closing one window did not preserve the device for its sibling")
	}
	if _, err := survivorLabel.checkFrame(survivor); err != nil {
		return err
	}
	if err := survivor.Close(); err != nil {
		return err
	}
	if survivingBackend.presenter != nil || s.gpuDevice.device != nil || s.gpuDevice.leases != 0 || device.device != nil || device.abi != nil {
		return errors.New("sdl3 gpu: last GPU window did not release the session device and ABI")
	}
	return nil
}

func (s *Session) checkGPUPresentationBudget(survivor *Platform) error {
	victim, err := s.NewPlatform("Weld late vertex limit", 210, 135, BackendGPU)
	if err != nil {
		return err
	}
	backend := victim.gpu.(*platformGPUBackend)
	// Let the command pass pre-validation, then exceed the limit when real
	// atlas glyphs are expanded into vertices during presentation preparation.
	backend.presenter.paint.geometry.maxVertices = 1
	commands := []ui.PaintCommand{{Type: ui.PaintText, Text: "Atlas", FontSize: 16, Color: ui.Color{A: 255}}}
	frame, err := drawGPUPlatformFrame(victim, commands, false)
	if frame != (FrameResult{}) || !errors.Is(err, ErrGPUDeviceFailed) || !strings.Contains(err.Error(), "expanded atlas vertex limit") {
		return fmt.Errorf("sdl3 gpu: late vertex limit did not invalidate the device: frame=%v, error=%v", frame, err)
	}
	if backend.presenter != nil || s.gpuDevice.leases != 1 {
		return errors.New("sdl3 gpu: late vertex limit did not release only the failed presenter")
	}
	if _, err := survivor.DrawFrame(platformGPUClear, nil, false); !errors.Is(err, ErrGPUDeviceFailed) {
		return fmt.Errorf("sdl3 gpu: sibling was not invalidated after late vertex limit: %v", err)
	}
	return nil
}

func checkSessionRenderer(p *Platform) error {
	_, err := p.MeasureText("renderer sibling", "", 16)
	if err != nil {
		return err
	}
	frame, err := p.DrawFrame(platformGPUClear, nil, false)
	if err != nil {
		return err
	}
	if !frame.Presented || p.Backend() != BackendRenderer || p.gpu != nil {
		return errors.New("sdl3 gpu: renderer sibling did not present with its original backend")
	}
	return nil
}

type gpuSessionLabel struct {
	text string
	fill ui.Color
}

func (l gpuSessionLabel) checkFrame(p *Platform) (image.Point, error) {
	commands := []ui.PaintCommand{
		{Type: ui.PaintRect, Rect: ui.Rect{Width: 8, Height: 8}, Color: l.fill},
		{Type: ui.PaintText, Rect: ui.Rect{X: 12, Y: 16}, Text: l.text, FontSize: 16, Color: l.fill},
	}
	frame, err := drawGPUPlatformFrame(p, commands, true)
	if err != nil {
		return image.Point{}, err
	}
	var w, h int32
	if !sdl.GetWindowSizeInPixels(p.window, &w, &h) {
		return image.Point{}, gpuFailure("query shared window drawable size", sdl.GetError())
	}
	want := image.Pt(int(w), int(h))
	if frame.Screenshot == nil || frame.Screenshot.Bounds().Size() != want || frame.Screenshot.RGBAAt(0, 0) != color.RGBA(l.fill) {
		return image.Point{}, fmt.Errorf("sdl3 gpu: window %d did not capture its own %v drawable and color", p.windowID, want)
	}
	logical, err := p.WindowSize()
	if err != nil {
		return image.Point{}, err
	}
	if logical.Width <= 0 || logical.Height <= 0 {
		return image.Point{}, fmt.Errorf("sdl3 gpu: window %d had no logical viewport", p.windowID)
	}
	sx, sy := float64(w)/float64(logical.Width), float64(h)/float64(logical.Height)
	cpu := image.NewRGBA(frame.Screenshot.Bounds())
	draw.Draw(cpu, cpu.Bounds(), image.NewUniform(color.RGBA(platformGPUClear)), image.Point{}, draw.Src)
	presenter := p.gpu.(*platformGPUBackend).presenter
	if err := checkNativeText(presenter, cpu, commands[1], sx, sy); err != nil {
		return image.Point{}, err
	}
	// Ignore the rectangle's rows. Compare the label against CPU rasterization
	// on the same clear color, including every pixel where no ink is expected.
	for y := int(math.Ceil(8 * sy)); y < want.Y; y++ {
		for x := range want.X {
			got, expected := frame.Screenshot.RGBAAt(x, y), cpu.RGBAAt(x, y)
			if got.A != 255 || gpuPaintPixelDelta(got, expected) > 2 {
				return image.Point{}, fmt.Errorf("sdl3 gpu: %q in window %d at (%d,%d) = %v; want %v", l.text, p.windowID, x, y, got, expected)
			}
		}
	}
	return want, nil
}
