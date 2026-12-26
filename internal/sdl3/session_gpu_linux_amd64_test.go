package sdl3

import (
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

			// Roll back the lease for a failed third window. No sibling is released.
			_, err = session.gpuDevice.acquire(open)
			Expect(err).NotTo(HaveOccurred())
			Expect(session.gpuDevice.release()).To(Succeed())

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
			Expect(session.gpuDevice.release()).To(Succeed(), "the first GPU window can also fail after acquisition")
			Expect(session.gpuDevice.device).To(BeNil())
		},
		Entry("first window closes first", true),
		Entry("second window closes first", false),
	)

	It("invalidates a sibling without releasing its claim until close", withSDLSession(func(session *Session) {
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
				acquire:   func(*sdl.GPUDevice) *sdl.GPUCommandBuffer { return nil },
				lastError: func() string { return "test: native failure" },
			}}},
		}}
		released := false
		sibling := &platformGPUBackend{session: session, presenter: &gpuPresenter{
			window: new(sdl.Window), api: gpuPresentAPI{release: func(*sdl.GPUDevice, *sdl.Window) { released = true }},
		}}
		Expect(failed.drawFrame(ui.Color{}, nil, false)).Error().To(MatchError(ContainSubstring("clear color must be opaque")))
		Expect(session.gpuError).To(BeNil())
		_, err = failed.drawFrame(ui.Color{A: 255}, nil, false)
		Expect(err).To(MatchError(ErrGPUDeviceFailed))
		Expect(err).To(MatchError(ContainSubstring("acquire presentation command buffer")))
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
	}))
})
