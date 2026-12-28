package sdl3

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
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
					return record("wait") && failAt != "idle" && failAt != "stale wait"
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
			nativeSize := failAt == "stale" || failAt == "stale wait"
			got, err := p.submitFrame(&frame, nativeSize, func(got *sdl.GPUCommandBuffer) error {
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
		Entry("a native-size mismatch blits the prepared frame before submitting and returns no result", "stale", "", []string{"command", "paint", "swap", "format", "blit", "submit", "wait", "release fence"}),
		Entry("a fence failure still surfaces after blitting the fallback", "stale wait", "wait for presentation fence", []string{"command", "paint", "swap", "format", "blit", "submit", "wait", "idle", "release fence"}),
		Entry("success uses the acquired dimensions and actual format", "", "", []string{"command", "paint", "swap", "format", "blit", "submit", "wait", "release fence"}),
	)

	DescribeTable("selects the GPU present mode after claiming the window",
		func(session *Session, supported bool, failure string, wantCalls []string) {
			window, device := new(sdl.Window), new(sdl.GPUDevice)
			var calls []string
			p := gpuPresenter{device: device, api: gpuPresentAPI{
				claim: func(d *sdl.GPUDevice, w *sdl.Window) bool {
					Expect(d).To(BeIdenticalTo(device))
					Expect(w).To(BeIdenticalTo(window))
					calls = append(calls, "claim")
					return true
				},
				supportsMode: func(d *sdl.GPUDevice, w *sdl.Window, mode sdl.GPUPresentMode) bool {
					Expect(d).To(BeIdenticalTo(device))
					Expect(w).To(BeIdenticalTo(window))
					Expect(mode).To(Equal(sdl.GPUPresentModeMailbox))
					calls = append(calls, "query")
					return supported
				},
				setSwapchain: func(d *sdl.GPUDevice, w *sdl.Window, composition sdl.GPUSwapchainComposition, mode sdl.GPUPresentMode) bool {
					Expect(d).To(BeIdenticalTo(device))
					Expect(w).To(BeIdenticalTo(window))
					Expect(composition).To(Equal(sdl.GPUSwapchainCompositionSDR))
					Expect(mode).To(Equal(sdl.GPUPresentModeMailbox))
					calls = append(calls, "set")
					return failure == ""
				},
				release: func(d *sdl.GPUDevice, w *sdl.Window) {
					Expect(d).To(BeIdenticalTo(device))
					Expect(w).To(BeIdenticalTo(window))
					calls = append(calls, "release")
				},
			}}
			err := p.claimWindow(window, session, func() string {
				calls = append(calls, "error")
				return failure
			})
			if failure == "" {
				Expect(err).NotTo(HaveOccurred())
				Expect(p.window).To(BeIdenticalTo(window))
			} else {
				Expect(err).To(MatchError(ContainSubstring("configure mailbox swapchain")))
				Expect(err).To(MatchError(ContainSubstring(failure)))
				Expect(errors.Is(err, ErrGPUDeviceFailed)).To(Equal(failure == "VK_ERROR_DEVICE_LOST"))
				Expect(p.window).To(BeNil())
				Expect(calls).To(Equal(wantCalls))
			}
			p.close()
			p.close()
			Expect(calls).To(Equal(wantCalls))
		},
		Entry("prefers mailbox where supported in a shared session", new(Session), true, "", []string{"claim", "query", "set", "release"}),
		Entry("keeps default VSYNC where mailbox is unsupported", new(Session), false, "", []string{"claim", "query", "release"}),
		Entry("returns a startup error and releases a failed configuration", new(Session), true, "injected SDL error", []string{"claim", "query", "set", "error", "release"}),
		Entry("preserves terminal device loss and releases the claim", new(Session), true, "VK_ERROR_DEVICE_LOST", []string{"claim", "query", "set", "error", "release"}),
		Entry("keeps default VSYNC on a standalone platform", new(Session{standalone: true}), true, "", []string{"claim", "release"}),
		Entry("keeps default VSYNC on a standalone presenter proof", nil, true, "", []string{"claim", "release"}),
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
		Expect(p.claimWindow(window, nil, lastError)).To(MatchError(ContainSubstring("claim window")))
		p.close()
		Expect(releases).To(BeEmpty())
		allowClaim = true
		Expect(p.claimWindow(window, nil, lastError)).To(Succeed())
		p.paint = &gpuPaintRenderer{frame: &gpuFrame{target: new(sdl.GPUTexture), api: gpuFrameAPI{
			releaseTexture: func(*sdl.GPUDevice, *sdl.GPUTexture) { releases = append(releases, "target") },
		}}}
		p.close()
		p.close()
		Expect(releases).To(Equal([]string{"target", "claim"}))
		_, err := p.present(nil, false)
		Expect(err).To(MatchError(ContainSubstring("presenter is closed")))
		_, err = p.measureLogicalText("Ag", "", 17, nil)
		Expect(err).To(MatchError(ContainSubstring("presenter is closed")))
	})
})

var _ = Describe("responsive GPU target", func() {
	It("keeps the scaled physical corner radius while preserving logical radius validation", func() {
		scale, err := newGPUPaintScale(ui.Size{Width: 200, Height: 200}, image.Pt(400, 400))
		Expect(err).NotTo(HaveOccurred())
		p := gpuPresenter{paint: &gpuPaintRenderer{frame: &gpuFrame{width: 200, height: 200}}}
		rounded := ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: ui.Rect{Width: 150, Height: 160}, RoundedRect: ui.RoundedRect{Radius: 64}}
		hidden := rounded
		hidden.Clip = new(ui.Rect{})
		ordinary := rounded
		ordinary.Type = ui.PaintRect
		draws, err := prepareGPUPaint([]ui.PaintCommand{hidden, rounded, ordinary}, 400, 400, &scale)
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(HaveLen(2))
		Expect(draws[0].index).To(Equal(1))
		Expect(draws[0].rect.uniform.shape[0]).To(Equal(float32(128)))
		Expect(draws[1].rect.uniform.shape[0]).To(BeZero())
		Expect(rounded.RoundedRect.Radius).To(Equal(float32(64)))

		rounded.Rect.Width = 80
		draws, err = prepareGPUPaint([]ui.PaintCommand{rounded}, 400, 400, &scale)
		Expect(err).NotTo(HaveOccurred())
		Expect(draws[0].rect.uniform.shape[0]).To(Equal(float32(80)), "only half the box extent limits the radius")
		hidden.RoundedRect.Radius = 65
		_, err = prepareGPUPaint([]ui.PaintCommand{hidden}, 400, 400, &scale)
		Expect(err).To(MatchError(ContainSubstring("radius must be between 0 and 64")))
		_, err = p.present([]ui.PaintCommand{hidden}, false)
		Expect(err).To(MatchError(ContainSubstring("radius must be between 0 and 64")))
	})

	It("keeps the previous target and transfer on allocation failure and replaces them on retry", func() {
		oldTexture, nextTexture := new(sdl.GPUTexture), new(sdl.GPUTexture)
		oldTransfer := new(sdl.GPUTransferBuffer)
		device := new(sdl.GPUDevice)
		var calls []string
		allow := false
		api := gpuFrameAPI{
			createTexture: func(d *sdl.GPUDevice, info *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
				Expect(d).To(BeIdenticalTo(device))
				Expect(info.Width).To(Equal(uint32(32)))
				Expect(info.Height).To(Equal(uint32(24)))
				Expect(info.Usage).To(Equal(sdl.GPUTextureUsageColorTarget | sdl.GPUTextureUsageSampler))
				calls = append(calls, "allocate")
				if !allow {
					return nil
				}
				return nextTexture
			},
			releaseTransfer: func(_ *sdl.GPUDevice, t *sdl.GPUTransferBuffer) {
				Expect(t).To(BeIdenticalTo(oldTransfer))
				calls = append(calls, "release transfer")
			},
			releaseTexture: func(_ *sdl.GPUDevice, t *sdl.GPUTexture) {
				Expect(t).To(BeIdenticalTo(oldTexture))
				calls = append(calls, "release target")
			},
			lastError: func() string { return "injected allocation failure" },
		}
		old := &gpuFrame{api: api, device: device, target: oldTexture, transfer: oldTransfer, width: 16, height: 12}
		paint := &gpuPaintRenderer{frame: old, rect: new(sdl.GPUGraphicsPipeline), atlas: new(gpuAtlasResources)}
		rect, atlas := paint.rect, paint.atlas
		p := gpuPresenter{paint: paint, api: gpuPresentAPI{
			mainThread: func() bool { return true },
			flags:      func(*sdl.Window) sdl.WindowFlags { return 0 },
			logicalSize: func(_ *sdl.Window, w, h *int32) bool {
				*w, *h = 16, 12
				return true
			},
			drawableSize: func(_ *sdl.Window, w, h *int32) bool {
				*w, *h = 32, 24
				return true
			},
		}}
		_, err := p.presentResponsive(ui.Color{A: 128}, nil, true)
		Expect(err).To(MatchError(ContainSubstring("clear color must be opaque")))
		_, err = p.presentResponsive(ui.Color{A: 255}, []ui.PaintCommand{{Type: ui.PaintText, FontSize: 0}}, false)
		Expect(err).To(MatchError(ContainSubstring("font size")))
		Expect(calls).To(BeEmpty())
		_, err = p.presentResponsive(ui.Color{A: 255}, nil, true)
		Expect(err).To(MatchError(ContainSubstring("injected allocation failure")))
		Expect(p.paint.frame).To(BeIdenticalTo(old))
		Expect(old.target).To(BeIdenticalTo(oldTexture))
		Expect(old.transfer).To(BeIdenticalTo(oldTransfer))
		allow = true
		Expect(p.resizeTarget(image.Pt(32, 24))).To(Succeed())
		Expect(p.resizeTarget(image.Pt(32, 24))).To(Succeed())
		Expect(p.paint.frame.target).To(BeIdenticalTo(nextTexture))
		Expect(p.paint.frame.transfer).To(BeNil())
		Expect(p.paint.rect).To(BeIdenticalTo(rect))
		Expect(p.paint.atlas).To(BeIdenticalTo(atlas))
		Expect(calls).To(Equal([]string{"allocate", "allocate", "release transfer", "release target"}))
	})

	DescribeTable("does not start a GPU frame for an unavailable or invalid viewport",
		func(mode, diagnostic string) {
			p := gpuPresenter{paint: &gpuPaintRenderer{frame: &gpuFrame{
				api: gpuFrameAPI{lastError: func() string { return "injected window failure" }},
			}}, api: gpuPresentAPI{
				mainThread: func() bool { return mode != "thread" },
				flags: func(*sdl.Window) sdl.WindowFlags {
					Expect(mode).NotTo(Equal("thread"))
					if mode == "minimized" {
						return sdl.WindowMinimized
					}
					return 0
				},
				logicalSize: func(_ *sdl.Window, w, h *int32) bool {
					Expect(mode).NotTo(Equal("minimized"))
					*w, *h = 16, 12
					if mode == "zero logical" {
						*w = 0
					}
					return mode != "logical failure"
				},
				drawableSize: func(_ *sdl.Window, w, h *int32) bool {
					Expect(mode).NotTo(Equal("logical failure"))
					*w, *h = 32, 24
					switch mode {
					case "zero drawable":
						*h = 0
					case "negative drawable":
						*h = -1
					}
					return mode != "drawable failure"
				},
			}}
			got, err := p.presentResponsive(ui.Color{A: 255}, nil, true)
			Expect(got).To(Equal(gpuPresentation{}))
			if diagnostic == "" {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(MatchError(ContainSubstring(diagnostic)))
			}
			size, err := p.measureLogicalText("Ag", "", 17, nil)
			Expect(size).To(BeZero())
			if diagnostic == "" {
				diagnostic = "without a drawable viewport"
			}
			Expect(err).To(MatchError(ContainSubstring(diagnostic)))
		},
		Entry("off-thread", "thread", "SDL main thread"),
		Entry("minimized", "minimized", ""),
		Entry("zero logical size", "zero logical", ""),
		Entry("zero drawable size", "zero drawable", ""),
		Entry("negative drawable dimensions", "negative drawable", "negative window dimensions"),
		Entry("logical query error", "logical failure", "query logical window size"),
		Entry("drawable query error", "drawable failure", "query window pixel size"),
	)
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
	initial, resized             gpuPresentation
	nativeInitial, nativeResized gpuPresentation
	nativeLogical                [2]image.Point
	maxDelta, nativeMaxDelta     int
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
	for _, frame := range []gpuPresentation{r.initial, r.resized, r.nativeInitial, r.nativeResized} {
		t.Logf("submitted %dx%d acquired pixels, SDL GPU format %d; %v RGBA8 source SHA-256 %x",
			frame.width, frame.height, frame.format, frame.source.Bounds().Size(), sha256.Sum256(frame.source.Pix))
	}
	t.Logf("fixed reference matched (max delta %d); responsive logical sizes %v and %v: regular/icon measurements and drawable pixels matched (max delta %d); no compositor pixels captured",
		r.maxDelta, r.nativeLogical[0], r.nativeLogical[1], r.nativeMaxDelta)
	fmt.Println(gpuPresentPass)
}

func checkGPUPresentation() (gpuPresentTestResult, error) {
	var result gpuPresentTestResult
	info, err := withHardwareGPU(func(abi *gpuABI, device *sdl.GPUDevice) error {
		if err := result.check(abi, device); err != nil {
			return err
		}
		return result.checkResponsive(abi, device)
	})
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
	presenter, err := newGPUPresenter(abi, device, window, width, height, nil)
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
	plain, err := presentAtWindowSize(presenter, commands, false, gpuPresentation{}, presenter.present)
	if err != nil {
		return err
	}
	if plain.source != nil || presenter.paint.frame.transfer != nil {
		return errors.New("sdl3 gpu: normal presentation allocated source readback")
	}
	r.initial, err = presentAtWindowSize(presenter, commands, true, gpuPresentation{}, presenter.present)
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
	r.resized, err = presentAtWindowSize(presenter, commands, true, r.initial, presenter.present)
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

func (r *gpuPresentTestResult) checkResponsive(abi *gpuABI, device *sdl.GPUDevice) error {
	window := sdl.CreateWindow("Weld SDL responsive GPU presentation proof", 240, 150,
		sdl.WindowResizable|sdl.WindowVulkan|sdl.WindowHighPixelDensity)
	if window == nil {
		return gpuFailure("create responsive presentation window", sdl.GetError())
	}
	defer sdl.DestroyWindow(window)
	p, err := newGPUPresenter(abi, device, window, 1, 1, nil)
	if err != nil {
		return err
	}
	defer p.close()

	commands := []ui.PaintCommand{
		{Type: ui.PaintRect, Rect: ui.Rect{X: 2, Y: 4, Width: 30, Height: 20},
			Color: ui.Color{R: 32, G: 160, B: 192, A: 255},
			Clip:  new(ui.Rect{X: 3.25, Y: 5.75, Width: 19.25, Height: 12.5})},
		{Type: ui.PaintText, Rect: ui.Rect{X: 9.25, Y: 31.75}, Text: "Weld Agj", FontSize: 17.625,
			Color: ui.Color{R: 255, G: 228, B: 121, A: 255}},
		{Type: ui.PaintText, Rect: ui.Rect{X: 13.75, Y: 76.25}, Text: string(icons.IconSearch), FontPath: icons.FontIdentifier, FontSize: 21.375,
			Color: ui.Color{R: 114, G: 255, B: 178, A: 255}},
		{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 103.125, Y: 26.375, Width: 133.25, Height: 98.75},
			RoundedRect: ui.RoundedRect{Radius: 44.875}, Color: ui.Color{R: 225, G: 87, B: 146, A: 255}},
	}
	// Exercise a registered private-use face through resize and the stale
	// target retry. The CPU reference uses the original icon bytes.
	symbols, err := ui.LoadFontFS(fstest.MapFS{"icons.ttf": {Data: icons.FontTTF}}, "icons.ttf")
	if err != nil {
		return err
	}
	p.paint.preparation.fonts, err = snapshotFonts(map[string]ui.Font{"search": symbols}, 0)
	if err != nil {
		return err
	}
	commands[2].FontPath = "search"
	// Keep the source oracle unchanged while exercising an actual upload
	// across a swapchain resize. The bitmap pixel oracle checks visible ink.
	transparent, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 1)))
	if err != nil {
		return err
	}
	commands = append(commands, ui.PaintCommand{Type: ui.PaintImage, Rect: ui.Rect{Width: 12, Height: 6}, Image: &ui.ImageDraw{Image: transparent}})
	pipeline, atlas := p.paint.rect, p.paint.atlas
	present := func(commands []ui.PaintCommand, capture bool) (gpuPresentation, error) {
		return p.presentResponsive(ui.Color{A: 255}, commands, capture)
	}
	plain, err := presentAtWindowSize(p, commands, false, gpuPresentation{}, present)
	if err != nil {
		return err
	}
	if plain.source != nil || p.paint.frame.transfer != nil {
		return errors.New("sdl3 gpu: responsive presentation allocated an unrequested readback")
	}
	r.nativeInitial, err = presentAtWindowSize(p, commands, true, gpuPresentation{}, present)
	if err != nil {
		return err
	}
	if err := r.checkNativeSource(p, r.nativeInitial, commands, 0); err != nil {
		return err
	}
	initial := bytes.Clone(r.nativeInitial.source.Pix)
	old := p.paint.frame
	if p.paint.bitmaps.uploads != 1 || p.paint.bitmaps.bytes != 8 {
		return errors.New("sdl3 gpu: responsive bitmap did not upload exactly once")
	}

	if !sdl.SetWindowSize(window, 379, 213) || !sdl.SyncWindow(window) {
		return gpuFailure("resize and sync responsive window", sdl.GetError())
	}
	commands[0].Color = ui.Color{R: 224, G: 96, B: 64, A: 255}
	r.nativeResized, err = presentAtWindowSize(p, commands, true, r.nativeInitial, present)
	if err != nil {
		return err
	}
	if p.paint.frame == old || old.target != nil || old.transfer != nil || p.paint.rect != pipeline || p.paint.atlas != atlas {
		return errors.New("sdl3 gpu: resize did not replace only the frame resources")
	}
	if p.paint.bitmaps.uploads != 1 || p.paint.bitmaps.bytes != 8 {
		return errors.New("sdl3 gpu: resize discarded the cached bitmap")
	}
	if !bytes.Equal(initial, r.nativeInitial.source.Pix) {
		return errors.New("sdl3 gpu: resize modified the earlier native-size snapshot")
	}
	if err := r.checkNativeSource(p, r.nativeResized, commands, 1); err != nil {
		return err
	}
	if err := checkNativeResizeFallback(p, r.nativeResized); err != nil {
		return err
	}
	// The fallback left a 1×1 target. Measurement must use the live
	// drawable even before a retry has restored the native-size target.
	if err := r.checkNativeSource(p, r.nativeResized, commands, 1); err != nil {
		return fmt.Errorf("after stale responsive frame: %w", err)
	}
	retry, err := presentAtWindowSize(p, commands, true, gpuPresentation{}, present)
	if err != nil {
		return err
	}
	if retry.source == nil || retry.source.Bounds() != r.nativeResized.source.Bounds() ||
		!bytes.Equal(retry.source.Pix, r.nativeResized.source.Pix) {
		return errors.New("sdl3 gpu: responsive retry did not restore the validated native-size source")
	}
	return nil
}

func checkNativeResizeFallback(p *gpuPresenter, native gpuPresentation) error {
	query, blit := p.api.drawableSize, p.api.blit
	defer func() { p.api.drawableSize, p.api.blit = query, blit }()
	// Force the size observation to lag the real swapchain. The blit and
	// submission below still use the real texture and its acquired extent.
	p.api.drawableSize = func(_ *sdl.Window, w, h *int32) bool {
		*w, *h = 1, 1
		return true
	}
	blits := 0
	var info sdl.GPUBlitInfo
	p.api.blit = func(cmd *sdl.GPUCommandBuffer, params *sdl.GPUBlitInfo) {
		blits++
		info = *params
		blit(cmd, params)
	}
	got, err := p.presentResponsive(ui.Color{A: 255}, nil, true)
	if err != nil {
		return err
	}
	if got != (gpuPresentation{}) {
		return errors.New("sdl3 gpu: responsive fallback reported success or a screenshot")
	}
	if blits != 1 || info.Source.W != 1 || info.Source.H != 1 || info.Destination.W != native.width || info.Destination.H != native.height {
		return fmt.Errorf("sdl3 gpu: fallback did not fill the acquired drawable: %d blits, %dx%d to %dx%d",
			blits, info.Source.W, info.Source.H, info.Destination.W, info.Destination.H)
	}
	return nil
}

func (r *gpuPresentTestResult) checkNativeSource(p *gpuPresenter, frame gpuPresentation, commands []ui.PaintCommand, phase int) error {
	var w, h, dw, dh int32
	if !sdl.GetWindowSize(p.window, &w, &h) || w <= 0 || h <= 0 ||
		!sdl.GetWindowSizeInPixels(p.window, &dw, &dh) || dw <= 0 || dh <= 0 {
		return gpuFailure("query viewport for native source reference", sdl.GetError())
	}
	r.nativeLogical[phase] = image.Pt(int(w), int(h))
	width, height := int(dw), int(dh)
	bounds := image.Rect(0, 0, width, height)
	if frame.width != uint32(dw) || frame.height != uint32(dh) ||
		frame.source == nil || frame.source.Bounds() != bounds || frame.source.Stride != width*4 {
		return errors.New("sdl3 gpu: source screenshot does not match the acquired drawable")
	}
	sx, sy := float64(dw)/float64(w), float64(dh)/float64(h)
	text := image.NewRGBA(bounds)
	for _, cmd := range commands[1:3] {
		if err := checkNativeText(p, text, cmd, sx, sy); err != nil {
			return err
		}
	}

	// The first rectangle contains the clip; its quarter-point edges let
	// the reference calculate outward-rounded clip edges with integers.
	lw, lh := int(w)*4, int(h)*4
	clip := image.Rect(13*width/lw, 23*height/lh, (90*width+lw-1)/lw, (73*height+lh-1)/lh)
	if clip.Empty() || !clip.In(bounds) {
		return fmt.Errorf("sdl3 gpu: native source fixture has unusable reference clip %v", clip)
	}
	rounded := commands[3]
	rounded.Rect = ui.Rect{
		X: float32(float64(rounded.Rect.X) * sx), Y: float32(float64(rounded.Rect.Y) * sy),
		Width: float32(float64(rounded.Rect.Width) * sx), Height: float32(float64(rounded.Rect.Height) * sy),
	}
	rounded.RoundedRect.Radius = float32(float64(rounded.RoundedRect.Radius) * min(sx, sy))
	roundedPixels := 0
	for y := range height {
		for x := range width {
			want := color.RGBA{A: 255}
			if image.Pt(x, y).In(clip) {
				want = color.RGBA(commands[0].Color)
			}
			tolerance := 0
			if px, _ := referenceGPURectPixel([]ui.PaintCommand{rounded}, x, y); px[3] != 0 {
				// This shape is over the opaque black clear, not a transparent target.
				want = color.RGBA{R: px[0], G: px[1], B: px[2], A: 255}
				if px[3] < 255 {
					tolerance = 1
				}
				roundedPixels++
			}
			if ink := text.RGBAAt(x, y); ink.A != 0 {
				if want != (color.RGBA{A: 255}) {
					return fmt.Errorf("sdl3 gpu: native text reference overlaps a shape at (%d,%d)", x, y)
				}
				want = color.RGBA{R: ink.R, G: ink.G, B: ink.B, A: 255}
				tolerance = 2
			}
			got := frame.source.RGBAAt(x, y)
			delta := gpuPaintPixelDelta(got, want)
			r.nativeMaxDelta = max(r.nativeMaxDelta, delta)
			if got.A != 255 || delta > tolerance || (got == (color.RGBA{A: 255})) != (want == (color.RGBA{A: 255})) {
				return fmt.Errorf("sdl3 gpu: native source pixel (%d,%d) = %v; want %v (delta %d, tolerance %d)", x, y, got, want, delta, tolerance)
			}
		}
	}
	if roundedPixels == 0 {
		return errors.New("sdl3 gpu: native source fixture has no rounded rectangle pixels")
	}
	return nil
}

func checkNativeText(p *gpuPresenter, dst *image.RGBA, cmd ui.PaintCommand, sx, sy float64) error {
	var cpu gpuAtlasFont
	defer cpu.close()
	data := goregular.TTF
	if cmd.FontPath == "search" {
		data = icons.FontTTF
	}
	// The CPU opens the raw scaled request independently of paint keys and
	// uses SDL_ttf's native metrics and CPU surface rasterizer.
	size := float32(float64(cmd.FontSize) * sy)
	if err := cpu.open(data, size); err != nil {
		return err
	}
	var w, h int32
	if !ttf.GetStringSize(cpu.font, cmd.Text, uint64(len(cmd.Text)), &w, &h) {
		return gpuFailure("measure independent native-size CPU text", sdl.GetError())
	}
	got, err := p.measureLogicalText(cmd.Text, cmd.FontPath, cmd.FontSize, nil)
	if err != nil {
		return err
	}
	want := ui.Size{Width: float32(float64(w) / sx), Height: float32(float64(h) / sy)}
	if w <= 0 || h <= 0 || got != want {
		return fmt.Errorf("sdl3 gpu: %q at %g px logical measurement %v; want %v (native %dx%d)", cmd.Text, size, got, want, w, h)
	}
	origin := image.Pt(int(math.Round(float64(cmd.Rect.X)*sx)), int(math.Round(float64(cmd.Rect.Y)*sy)))
	visible, _, err := referenceGPUAtlasRun(dst, cpu.font, gpuAtlasRun{text: cmd.Text, origin: origin, tint: color.NRGBA(cmd.Color)})
	if err != nil {
		return err
	}
	if visible == 0 {
		return fmt.Errorf("sdl3 gpu: %q at %g px produced no CPU reference ink", cmd.Text, size)
	}
	return nil
}

func presentAtWindowSize(p *gpuPresenter, commands []ui.PaintCommand, screenshot bool, previous gpuPresentation, present func([]ui.PaintCommand, bool) (gpuPresentation, error)) (gpuPresentation, error) {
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
			got, err = present(commands, screenshot)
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
				// The rounded edge can partially cover a glyph.
				draw.Draw(want, image.Rect(x, y, x+1, y+1), image.NewUniform(color.RGBA{
					R: px[0], G: px[1], B: px[2], A: px[3],
				}), image.Point{}, draw.Over)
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
