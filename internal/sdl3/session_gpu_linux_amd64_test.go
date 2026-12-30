package sdl3

import (
	"errors"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL session GPU ownership", func() {
	DescribeTable("keeps the device through the last presenter release and opens a fresh device later",
		func(closeFirst bool) {
			var session Session
			opened := 0
			open := func() (*hardwareGPU, gpuDeviceInfo, error) {
				opened++
				return new(hardwareGPU), gpuDeviceInfo{}, nil
			}
			device, err := session.gpuDevice.acquire(open)
			Expect(err).NotTo(HaveOccurred())
			borrowed, err := session.gpuDevice.acquire(open)
			Expect(err).NotTo(HaveOccurred())
			Expect(borrowed).To(BeIdenticalTo(device))
			Expect(opened).To(Equal(1))

			var released []int
			backends := [2]*platformGPUBackend{}
			windows := [2]*sdl.Window{new(sdl.Window), new(sdl.Window)}
			for i, window := range windows {
				backends[i] = &platformGPUBackend{session: &session, presenter: &gpuPresenter{
					window: window, api: gpuPresentAPI{release: func(*sdl.GPUDevice, *sdl.Window) {
						Expect(session.gpuDevice.device).To(BeIdenticalTo(device))
						released = append(released, i)
					}},
				}}
			}
			first, last := 1, 0
			if closeFirst {
				first, last = 0, 1
			}
			Expect(backends[first].close()).To(Succeed())
			Expect(backends[first].close()).To(Succeed())
			Expect(session.gpuDevice.device).To(BeIdenticalTo(device))
			Expect(released).To(Equal([]int{first}))
			Expect(backends[last].close()).To(Succeed())
			Expect(released).To(Equal([]int{first, last}))
			Expect(session.gpuDevice.device).To(BeNil())

			reopened, err := session.gpuDevice.acquire(open)
			Expect(err).NotTo(HaveOccurred())
			Expect(reopened).NotTo(BeIdenticalTo(device))
			Expect(opened).To(Equal(2))
			Expect(session.gpuDevice.release()).To(Succeed())
			Expect(session.gpuDevice.device).To(BeNil())
		},
		Entry("first window closes first", true),
		Entry("second window closes first", false),
	)

	It("rolls back a failed GPU startup before and after the first successful window", withSDLSession(func(session *Session) {
		wantErr := errors.New("test: presenter construction failed")
		var opened []*hardwareGPU
		open := func() (*hardwareGPU, gpuDeviceInfo, error) {
			device := new(hardwareGPU)
			opened = append(opened, device)
			return device, gpuDeviceInfo{}, nil
		}
		released := 0
		queueFailureEvents := false
		start := func(fail bool) func(*Platform, PlatformOptions) error {
			return func(p *Platform, options PlatformOptions) error {
				return p.startGPUWindow(options, open, func(title string, width, height int32, flags sdl.WindowFlags) *sdl.Window {
					const gpuFlags = sdl.WindowVulkan | sdl.WindowHighPixelDensity
					want := gpuFlags | sdl.WindowResizable
					if !fail {
						want |= sdl.WindowBorderless | sdl.WindowHidden | sdl.WindowFullscreen
					} else if options.Style.FixedSize {
						want = gpuFlags
					}
					Expect(flags).To(Equal(want))
					return sdl.CreateWindow(title, width, height, flags&^sdl.WindowVulkan)
				}, func(device *hardwareGPU, window *sdl.Window) (*gpuPresenter, error) {
					Expect(device).To(BeIdenticalTo(opened[len(opened)-1]))
					Expect(session.gpuDevice.device).To(BeIdenticalTo(device))
					Expect(session.gpuDevice.leases).To(Equal(len(session.platforms) + 1))
					Expect(sdl.GetWindows()).To(ContainElement(window))
					if fail {
						if queueFailureEvents {
							failedID := sdl.GetWindowID(window)
							Expect(failedID).NotTo(BeZero())
							pushSessionEvent(syntheticTargetedEvent(sdl.EventMouseMotion, failedID))
						}
						return nil, wantErr
					}
					Expect(sdl.GetWindowFlags(window) & sdl.WindowHidden).To(BeZero())
					var minWidth, minHeight int32
					Expect(sdl.GetWindowMinimumSize(window, &minWidth, &minHeight)).To(BeTrue())
					Expect(minWidth).To(Equal(int32(40)))
					Expect(minHeight).To(Equal(int32(30)))
					return &gpuPresenter{window: window, paint: &gpuPaintRenderer{}, api: gpuPresentAPI{
						release: func(*sdl.GPUDevice, *sdl.Window) { released++ },
					}}, nil
				})
			}
		}

		failed, err := session.newPlatform(PlatformOptions{Title: "first attempt", Width: 64, Height: 48, Backend: BackendGPU, Style: WindowStyle{FixedSize: true}}, start(true))
		Expect(failed).To(BeNil())
		Expect(err).To(MatchError(wantErr))
		Expect(opened).To(HaveLen(1))
		Expect(session.gpuDevice).To(BeZero())
		Expect(sdl.GetWindows()).To(BeEmpty())
		Expect(session.platforms).To(BeEmpty())

		const budget int64 = 1 << 30
		survivor, err := session.newPlatform(PlatformOptions{
			Title: "survivor", Width: 64, Height: 48, Backend: BackendGPU, ImageCacheBytes: budget,
			Style: WindowStyle{Frameless: true, Fullscreen: true, MinWidth: 40, MinHeight: 30},
		}, start(false))
		Expect(err).NotTo(HaveOccurred())
		Expect(survivor.gpu.(*platformGPUBackend).presenter.paint.imageCacheBytes).To(Equal(budget))
		Expect(opened).To(HaveLen(2))
		sdl.FlushEvents(sdl.EventFirst, sdl.EventLast)
		pushSessionEvent(syntheticTargetedEvent(sdl.EventMouseMotion, survivor.windowID))
		pushSessionGlobalEvent(sdl.EventQuit)
		queueFailureEvents = true
		failed, err = session.newPlatform(PlatformOptions{Title: "failed sibling", Width: 64, Height: 48, Backend: BackendGPU}, start(true))
		Expect(failed).To(BeNil())
		Expect(err).To(MatchError(wantErr))
		Expect(opened).To(HaveLen(2))
		Expect(session.gpuDevice.device).To(BeIdenticalTo(opened[1]))
		Expect(session.gpuDevice.leases).To(Equal(1))
		Expect(sdl.GetWindows()).To(ConsistOf(survivor.window))
		Expect(session.platforms).To(HaveLen(1))
		Expect(released).To(BeZero())
		// DestroyWindow can emit native lifecycle events; remove only those so
		// the targeted pointer and global quit assertions stay focused.
		sdl.FlushEvents(sdl.EventWindowFirst, sdl.EventWindowLast)
		var motions [2]sdl.Event
		Expect(sdl.PeepEvents(&motions[0], int32(len(motions)), sdl.GetEvent,
			sdl.EventMouseMotion, sdl.EventMouseMotion)).To(Equal(int32(1)))
		Expect(motions[0].Motion().WindowID).To(Equal(survivor.windowID))
		var quit [1]sdl.Event
		Expect(sdl.PeepEvents(&quit[0], 1, sdl.PeekEvent, sdl.EventQuit, sdl.EventQuit)).To(Equal(int32(1)))
		Expect(survivor.Close()).To(Succeed())
		Expect(released).To(Equal(1))
		Expect(session.gpuDevice).To(BeZero())
	}))

	DescribeTable("invalidates a sibling without releasing its claim until close",
		func(capture bool, diagnostic string) {
			withSDLSession(func(session *Session) {
				open := func() (*hardwareGPU, gpuDeviceInfo, error) { return new(hardwareGPU), gpuDeviceInfo{}, nil }
				device, err := session.gpuDevice.acquire(open)
				Expect(err).NotTo(HaveOccurred())
				_, err = session.gpuDevice.acquire(open)
				Expect(err).NotTo(HaveOccurred())
				// No explicit device-loss detail: a native presentation failure is
				// still terminal once the presenter has discarded its paint resources.
				viewport := func(_ *sdl.Window, w, h *int32) bool { *w, *h = 64, 48; return true }
				failed := &platformGPUBackend{session: session, presenter: &gpuPresenter{
					api: gpuPresentAPI{
						mainThread: func() bool { return true }, flags: func(*sdl.Window) sdl.WindowFlags { return 0 },
						logicalSize: viewport, drawableSize: viewport,
					},
					paint: &gpuPaintRenderer{atlas: new(gpuAtlasResources), frame: &gpuFrame{width: 64, height: 48, api: gpuFrameAPI{
						createTransfer: func(*sdl.GPUDevice, *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer { return nil },
						acquire:        func(*sdl.GPUDevice) *sdl.GPUCommandBuffer { return nil },
						lastError:      func() string { return "test: native failure" },
					}}},
				}}
				released := false
				sibling := &platformGPUBackend{session: session, presenter: &gpuPresenter{
					window: new(sdl.Window), api: gpuPresentAPI{release: func(*sdl.GPUDevice, *sdl.Window) { released = true }},
				}}
				Expect(failed.drawFrame(ui.Color{}, nil, false)).Error().To(MatchError(ContainSubstring("clear color must be opaque")))
				Expect(session.gpuError).To(BeNil())
				Expect(failed.drawFrame(ui.Color{A: 255}, []ui.PaintCommand{{Type: ui.PaintNineTile}}, capture)).Error().To(MatchError(ContainSubstring("unsupported paint type")))
				Expect(session.gpuError).To(BeNil())
				Expect(failed.presenter.paint).NotTo(BeNil())
				_, err = failed.drawFrame(ui.Color{A: 255}, nil, capture)
				Expect(err).To(MatchError(ErrGPUDeviceFailed))
				Expect(err).To(MatchError(ContainSubstring(diagnostic)))
				Expect(failed.presenter).To(BeNil())
				Expect(released).To(BeFalse())
				Expect(session.gpuDevice.device).To(BeIdenticalTo(device))
				Expect(sibling.drawFrame(ui.Color{A: 255}, nil, false)).Error().To(MatchError(ErrGPUDeviceFailed))
				Expect(sibling.measureText("sibling", "", 16)).Error().To(MatchError(ErrGPUDeviceFailed))
				Expect(sibling.shapeText("sibling", "", 16)).Error().To(MatchError(ErrGPUDeviceFailed))
				Expect(sibling.close()).To(Succeed())
				Expect(released).To(BeTrue())
				Expect(session.gpuDevice.device).To(BeNil())
				Expect(session.gpuError).To(MatchError(ErrGPUDeviceFailed))
				Expect(session.NewPlatform("must not reopen after last close", 64, 48, BackendAuto)).Error().To(MatchError(ErrGPUDeviceFailed))
			})()
		},
		Entry("frame submission cannot start", false, "acquire presentation command buffer"),
		Entry("late capture preparation cannot allocate a transfer buffer", true, "create readback transfer buffer"),
	)
})
