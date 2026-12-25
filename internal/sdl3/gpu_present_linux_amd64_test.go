package sdl3

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/goregular"
)

var _ = Describe("GPU presentation ownership", func() {
	DescribeTable("consumes each command at most once and never cancels a nonnil swapchain texture",
		func(failAt, diagnostic string, wantCalls []string) {
			var calls []string
			record := func(call string) bool {
				calls = append(calls, call)
				return call != failAt
			}
			cmd, target, swap, fence := new(sdl.GPUCommandBuffer), new(sdl.GPUTexture), new(sdl.GPUTexture), new(sdl.GPUFence)
			api := gpuFrameAPI{
				acquire: func(*sdl.GPUDevice) *sdl.GPUCommandBuffer {
					if !record("command") {
						return nil
					}
					return cmd
				},
				cancel: func(got *sdl.GPUCommandBuffer) bool {
					Expect(got).To(BeIdenticalTo(cmd))
					return record("cancel")
				},
				submit: func(got *sdl.GPUCommandBuffer) *sdl.GPUFence {
					Expect(got).To(BeIdenticalTo(cmd))
					if !record("submit") {
						return nil
					}
					return fence
				},
				wait: func(_ *sdl.GPUDevice, all bool, got **sdl.GPUFence, count uint32) bool {
					Expect(all).To(BeTrue())
					Expect(*got).To(BeIdenticalTo(fence))
					Expect(count).To(Equal(uint32(1)))
					return record("wait") && failAt != "idle"
				},
				releaseFence: func(_ *sdl.GPUDevice, got *sdl.GPUFence) {
					Expect(got).To(BeIdenticalTo(fence))
					record("release fence")
				},
				lastError: func() string { return "injected SDL error" },
			}
			const format = sdl.GPUTextureFormatB8G8R8A8Unorm
			p := gpuPresenter{window: new(sdl.Window), api: gpuPresentAPI{
				acquire: func(got *sdl.GPUCommandBuffer, window *sdl.Window, tex **sdl.GPUTexture, w, h *uint32) bool {
					Expect(got).To(BeIdenticalTo(cmd))
					Expect(window).NotTo(BeNil())
					if !record("swap") {
						return false
					}
					*w, *h = 233, 121
					if failAt != "nil" && failAt != "cancel" {
						*tex = swap
					}
					if failAt == "size" {
						*w = 0
					}
					return failAt != "nonnil failure"
				},
				format: func(*sdl.GPUDevice, *sdl.Window) sdl.GPUTextureFormat {
					if !record("format") {
						return sdl.GPUTextureFormatInvalid
					}
					return format
				},
				blit: func(got *sdl.GPUCommandBuffer, info *sdl.GPUBlitInfo) {
					Expect(got).To(BeIdenticalTo(cmd))
					Expect(*info).To(Equal(sdl.GPUBlitInfo{
						Source:      sdl.GPUBlitRegion{Texture: target, W: 128, H: 64},
						Destination: sdl.GPUBlitRegion{Texture: swap, W: 233, H: 121},
						LoadOp:      sdl.GPULoadOpDontCare,
						Filter:      sdl.GPUFilterNearest,
					}))
					record("blit")
				},
				idle: func(*sdl.GPUDevice) bool { return record("idle") },
			}}
			frame := gpuFrame{api: api, target: target, width: 128, height: 64}
			got, err := p.submitFrame(&frame, func(got *sdl.GPUCommandBuffer) error {
				Expect(got).To(BeIdenticalTo(cmd))
				if !record("paint") {
					return errors.New("injected paint recording failure")
				}
				return nil
			})
			Expect(calls).To(Equal(wantCalls))
			if diagnostic != "" {
				Expect(err).To(MatchError(ContainSubstring(diagnostic)))
			} else {
				Expect(err).NotTo(HaveOccurred())
			}
			if failAt == "" {
				Expect(got).To(Equal(gpuPresentation{width: 233, height: 121, format: format}))
			} else {
				Expect(got).To(Equal(gpuPresentation{}))
			}
		},
		Entry("command acquisition fails", "command", "acquire presentation command", []string{"command"}),
		Entry("recording fails before swapchain acquisition", "paint", "paint recording", []string{"command", "paint", "cancel"}),
		Entry("swapchain acquisition fails without texture", "swap", "acquire swapchain texture", []string{"command", "paint", "swap", "cancel"}),
		Entry("successful nil acquisition skips presentation", "nil", "", []string{"command", "paint", "swap", "cancel"}),
		Entry("skip cancellation fails without a second attempt", "cancel", "cancel presentation command", []string{"command", "paint", "swap", "cancel"}),
		Entry("acquisition fails but returns a texture", "nonnil failure", "acquire swapchain texture", []string{"command", "paint", "swap", "format", "submit", "wait", "release fence"}),
		Entry("acquired texture has unusable dimensions", "size", "unusable acquired swapchain", []string{"command", "paint", "swap", "format", "submit", "wait", "release fence"}),
		Entry("acquired format is invalid", "format", "unusable acquired swapchain", []string{"command", "paint", "swap", "format", "submit", "wait", "release fence"}),
		Entry("submission consumes the buffer even when it fails", "submit", "submit presentation", []string{"command", "paint", "swap", "format", "blit", "submit", "idle"}),
		Entry("a failed fence wait drains without retrying the submission", "wait", "wait for presentation fence", []string{"command", "paint", "swap", "format", "blit", "submit", "wait", "idle", "release fence"}),
		Entry("a failed drain is reported and the fence is released", "idle", "drain GPU", []string{"command", "paint", "swap", "format", "blit", "submit", "wait", "idle", "release fence"}),
		Entry("success uses the acquired dimensions and actual format", "", "", []string{"command", "paint", "swap", "format", "blit", "submit", "wait", "release fence"}),
	)

	It("releases paint resources before releasing a successful claim, and only once", func() {
		window := new(sdl.Window)
		var allowClaim bool
		var releases []string
		p := gpuPresenter{api: gpuPresentAPI{
			claim: func(*sdl.GPUDevice, *sdl.Window) bool { return allowClaim },
			release: func(_ *sdl.GPUDevice, got *sdl.Window) {
				Expect(got).To(BeIdenticalTo(window))
				releases = append(releases, "claim")
			},
		}}
		lastError := func() string { return "injected SDL error" }
		Expect(p.claimWindow(window, lastError)).To(MatchError(ContainSubstring("claim window")))
		p.close()
		Expect(releases).To(BeEmpty())
		allowClaim = true
		Expect(p.claimWindow(window, lastError)).To(Succeed())
		p.paint = &gpuPaintRenderer{frame: &gpuFrame{target: new(sdl.GPUTexture), api: gpuFrameAPI{
			releaseTexture: func(*sdl.GPUDevice, *sdl.GPUTexture) { releases = append(releases, "target") },
		}}}
		p.close()
		p.close()
		Expect(releases).To(Equal([]string{"target", "claim"}))
		_, err := p.present(nil, false)
		Expect(err).To(MatchError(ContainSubstring("presenter is closed")))
	})
})

const (
	gpuPresentChild = "weld-gpu-present-child"
	gpuPresentPass  = "WELD_GPU_PRESENT_VALIDATED"
)

var (
	gpuPresentEvidence gpuPresentTestResult
	gpuPresentError    error
)

type gpuPresentTestResult struct {
	gpuDeviceInfo
	initial, resized gpuPresentation
	maxDelta         int
}

func TestGPUPresent(t *testing.T) {
	if !superviseGPU(t, gpuPresentChild, gpuPresentPass) {
		return
	}
	if gpuPresentError != nil {
		t.Fatal(gpuPresentError)
	}
	r := gpuPresentEvidence
	t.Logf("SDL %s video=%q backend=%q physical=%q driver=%q version=%q",
		r.version, r.video, r.backend, r.device, r.driver, r.driverVersion)
	for _, frame := range []gpuPresentation{r.initial, r.resized} {
		t.Logf("submitted %dx%d acquired pixels, SDL GPU format %d; %v RGBA8 source SHA-256 %x",
			frame.width, frame.height, frame.format, frame.source.Bounds().Size(), sha256.Sum256(frame.source.Pix))
	}
	t.Logf("independent source reference matched (max delta %d); no compositor pixels captured", r.maxDelta)
	fmt.Println(gpuPresentPass)
}

func checkGPUPresentation() (gpuPresentTestResult, error) {
	var result gpuPresentTestResult
	info, err := withHardwareGPU(result.check)
	result.gpuDeviceInfo = info
	return result, err
}

func (r *gpuPresentTestResult) check(abi *gpuABI, device *sdl.GPUDevice) error {
	if video := sdl.GetCurrentVideoDriver(); video != "wayland" {
		return fmt.Errorf("sdl3 gpu: presentation proof requires Wayland, got %q", video)
	}
	const width, height = 128, 64
	window := sdl.CreateWindow("Weld SDL GPU presentation proof", 240, 150,
		sdl.WindowResizable|sdl.WindowVulkan|sdl.WindowHighPixelDensity)
	if window == nil {
		return gpuFailure("create resizable presentation window", sdl.GetError())
	}
	defer sdl.DestroyWindow(window)
	presenter, err := newGPUPresenter(abi, device, window, width, height)
	if err != nil {
		return err
	}
	defer presenter.close()

	var font gpuAtlasFont
	defer font.close()
	if err := font.open(goregular.TTF, 20); err != nil {
		return err
	}
	bounds := image.Rect(0, 0, width, height)
	left := image.Rect(4, 2, 77, 42)
	text := gpuAtlasRun{text: "Weld Agj", origin: image.Pt(12, 8), tint: color.NRGBA{R: 248, G: 223, B: 81, A: 255}}
	commands := []ui.PaintCommand{
		{Type: ui.PaintRect, Rect: ui.Rect{X: 4, Y: 2, Width: 73, Height: 40}, Color: ui.Color{R: 194, G: 35, B: 86, A: 255}},
		{Type: ui.PaintText, Rect: ui.Rect{X: 12, Y: 8}, Text: text.text, FontSize: 20, Color: ui.Color{R: 248, G: 223, B: 81, A: 255}},
		{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 87, Y: 24, Width: 37, Height: 34}, RoundedRect: ui.RoundedRect{Radius: 8}, Color: ui.Color{R: 22, G: 150, B: 204, A: 255}},
	}
	plain, err := presentAtWindowSize(presenter, commands, false, gpuPresentation{})
	if err != nil {
		return err
	}
	if plain.source != nil || presenter.paint.frame.transfer != nil {
		return errors.New("sdl3 gpu: normal presentation allocated source readback")
	}
	r.initial, err = presentAtWindowSize(presenter, commands, true, gpuPresentation{})
	if err != nil {
		return err
	}
	if err := r.checkSource(r.initial.source, bounds, left, &font, text, commands); err != nil {
		return err
	}
	initial := bytes.Clone(r.initial.source.Pix)

	if !sdl.SetWindowSize(window, 379, 213) || !sdl.SyncWindow(window) {
		return gpuFailure("resize and sync presentation window", sdl.GetError())
	}
	commands[2].Color = ui.Color{R: 26, G: 213, B: 96, A: 255}
	r.resized, err = presentAtWindowSize(presenter, commands, true, r.initial)
	if err != nil {
		return err
	}
	if err := r.checkSource(r.resized.source, bounds, left, &font, text, commands); err != nil {
		return err
	}
	if !bytes.Equal(initial, r.initial.source.Pix) || bytes.Equal(initial, r.resized.source.Pix) {
		return errors.New("sdl3 gpu: resized source did not preserve independent screenshots")
	}
	return nil
}

func presentAtWindowSize(p *gpuPresenter, commands []ui.PaintCommand, screenshot bool, previous gpuPresentation) (gpuPresentation, error) {
	deadline := time.Now().Add(3 * time.Second)
	var got gpuPresentation
	var w, h int32
	for time.Now().Before(deadline) {
		sdl.PumpEvents()
		if !sdl.GetWindowSizeInPixels(p.window, &w, &h) {
			return gpuPresentation{}, gpuFailure("query window pixel size", sdl.GetError())
		}
		if w > 0 && h > 0 && (uint32(w) != previous.width || uint32(h) != previous.height) {
			var err error
			got, err = p.present(commands, screenshot)
			if err != nil {
				return gpuPresentation{}, err
			}
			if got.width == uint32(w) && got.height == uint32(h) && got.format != sdl.GPUTextureFormatInvalid {
				return got, nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return gpuPresentation{}, fmt.Errorf("sdl3 gpu: no matching presentation before deadline: acquired %dx%d format %d, window %dx%d, previous %dx%d",
		got.width, got.height, got.format, w, h, previous.width, previous.height)
}

func (r *gpuPresentTestResult) checkSource(got *image.RGBA, bounds, left image.Rectangle, font *gpuAtlasFont, text gpuAtlasRun, commands []ui.PaintCommand) error {
	if got == nil || got.Bounds() != bounds || got.Stride != 4*bounds.Dx() {
		return errors.New("sdl3 gpu: missing or malformed source screenshot")
	}
	want := image.NewRGBA(bounds)
	draw.Draw(want, bounds, image.NewUniform(color.RGBA{A: 255}), image.Point{}, draw.Src)
	c := commands[0].Color
	draw.Draw(want, left, image.NewUniform(color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}), image.Point{}, draw.Src)
	visible, _, err := referenceGPUAtlasRun(want, font.font, text)
	if err != nil {
		return err
	}
	if visible == 0 {
		return errors.New("sdl3 gpu: source screenshot fixture has no reference ink")
	}
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			if px, _ := referenceGPURectPixel(commands[2:], x, y); px[3] != 0 {
				want.SetRGBA(x, y, color.RGBA{R: px[0], G: px[1], B: px[2], A: px[3]})
			}
			gp, wp := got.RGBAAt(x, y), want.RGBAAt(x, y)
			delta := gpuPaintPixelDelta(gp, wp)
			r.maxDelta = max(r.maxDelta, delta)
			if gp.A != 255 || delta > 2 {
				return fmt.Errorf("sdl3 gpu: source pixel (%d,%d) = %v; want opaque %v (delta %d)", x, y, gp, wp, delta)
			}
		}
	}
	return nil
}
