package sdl3

import (
	"image/color"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("offscreen GPU readback lifetime", func() {
	DescribeTable("releases acquired resources and never reads an unfinished frame",
		func(failAt, diagnostic string, wantCalls []string, deviceLost bool) {
			var calls []string
			record := func(call string) bool {
				calls = append(calls, call)
				return call != failAt
			}
			api := gpuFrameAPI{
				createTexture: func(*sdl.GPUDevice, *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
					if !record("texture") {
						return nil
					}
					return new(sdl.GPUTexture)
				},
				releaseTexture: func(*sdl.GPUDevice, *sdl.GPUTexture) { record("release texture") },
				createTransfer: func(*sdl.GPUDevice, *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer {
					if !record("transfer") {
						return nil
					}
					return new(sdl.GPUTransferBuffer)
				},
				releaseTransfer: func(*sdl.GPUDevice, *sdl.GPUTransferBuffer) { record("release transfer") },
				acquire: func(*sdl.GPUDevice) *sdl.GPUCommandBuffer {
					if !record("command") {
						return nil
					}
					return new(sdl.GPUCommandBuffer)
				},
				cancel: func(*sdl.GPUCommandBuffer) bool { return record("cancel") },
				submit: func(*sdl.GPUCommandBuffer) *sdl.GPUFence {
					if !record("submit") {
						return nil
					}
					return new(sdl.GPUFence)
				},
				wait: func(_ *sdl.GPUDevice, all bool, fences **sdl.GPUFence, count uint32) bool {
					Expect(all).To(BeTrue())
					Expect(count).To(Equal(uint32(1)))
					Expect(*fences).NotTo(BeNil())
					return record("wait")
				},
				releaseFence: func(*sdl.GPUDevice, *sdl.GPUFence) { record("release fence") },
				lastError: func() string {
					if deviceLost {
						return "vkWaitForFences: VK_ERROR_DEVICE_LOST"
					}
					return "injected native error"
				},
			}
			var mapped [probeBytes]byte
			mapped[3] = 255
			api.mapTransfer = func(*sdl.GPUDevice, *sdl.GPUTransferBuffer, bool) unsafe.Pointer {
				if !record("map") {
					return nil
				}
				return unsafe.Pointer(&mapped[0])
			}
			api.unmapTransfer = func(*sdl.GPUDevice, *sdl.GPUTransferBuffer) {
				record("unmap")
				clear(mapped[:])
			}
			buf, err := api.newFrame(new(sdl.GPUDevice), probeWidth, probeHeight)
			if err != nil {
				Expect(err).To(MatchError(ContainSubstring(diagnostic)))
				Expect(calls).To(Equal(wantCalls))
				return
			}
			frame, err := buf.render(func(*sdl.GPUCommandBuffer) error {
				if !record("record") {
					return gpuFailure("begin texture download pass", "injected record failure")
				}
				return nil
			})
			buf.close()
			buf.close()
			if failAt != "" {
				Expect(frame).To(BeNil())
				Expect(err).To(MatchError(ContainSubstring(diagnostic)))
				if deviceLost {
					Expect(err).To(MatchError(ErrGPUDeviceFailed))
				}
			} else {
				Expect(err).NotTo(HaveOccurred())
				Expect(frame.RGBAAt(0, 0)).To(Equal(color.RGBA{A: 255}))
			}
			Expect(calls).To(Equal(wantCalls))
		},
		Entry("target allocation fails", "texture", "create offscreen RGBA8 target", []string{"texture"}, false),
		Entry("allocation fails after target creation", "transfer", "create readback transfer buffer",
			[]string{"texture", "transfer", "release texture"}, false),
		Entry("acquire fails after both allocations", "command", "acquire offscreen command buffer",
			[]string{"texture", "transfer", "command", "release transfer", "release texture"}, false),
		Entry("recording fails before submission", "record", "begin texture download pass",
			[]string{"texture", "transfer", "command", "record", "cancel", "release transfer", "release texture"}, false),
		Entry("submission fails and has consumed the command buffer", "submit", "submit offscreen command buffer",
			[]string{"texture", "transfer", "command", "record", "submit", "release transfer", "release texture"}, false),
		Entry("waiting detects device loss", "wait", "wait for offscreen readback fence",
			[]string{"texture", "transfer", "command", "record", "submit", "wait", "release fence", "release transfer", "release texture"}, true),
		Entry("mapping fails after a successful wait", "map", "map readback transfer buffer",
			[]string{"texture", "transfer", "command", "record", "submit", "wait", "map", "release fence", "release transfer", "release texture"}, false),
		Entry("mapping succeeds and copies pixels before unmapping", "", "",
			[]string{"texture", "transfer", "command", "record", "submit", "wait", "map", "unmap", "release fence", "release transfer", "release texture"}, false),
	)

	It("creates a sampler-capable target without allocating readback until requested", func() {
		var calls []string
		usage := sdl.GPUTextureUsageColorTarget | sdl.GPUTextureUsageSampler
		api := gpuFrameAPI{
			createTexture: func(_ *sdl.GPUDevice, info *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
				Expect(info.Format).To(Equal(probeFormat))
				Expect(info.Usage).To(Equal(usage))
				calls = append(calls, "target")
				return new(sdl.GPUTexture)
			},
			createTransfer: func(_ *sdl.GPUDevice, info *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer {
				Expect(info.Size).To(Equal(uint32(32)))
				calls = append(calls, "transfer")
				return new(sdl.GPUTransferBuffer)
			},
			releaseTransfer: func(*sdl.GPUDevice, *sdl.GPUTransferBuffer) { calls = append(calls, "release transfer") },
			releaseTexture:  func(*sdl.GPUDevice, *sdl.GPUTexture) { calls = append(calls, "release target") },
		}
		frame, err := api.newTarget(new(sdl.GPUDevice), 4, 2, usage)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal([]string{"target"}))
		Expect(frame.ensureTransfer()).To(Succeed())
		Expect(frame.ensureTransfer()).To(Succeed())
		frame.close()
		Expect(calls).To(Equal([]string{"target", "transfer", "release transfer", "release target"}))
	})

	DescribeTable("rejects dimensions SDL cannot represent before making native calls", func(w, h int) {
		_, err := (gpuFrameAPI{}).newFrame(nil, w, h)
		Expect(err).To(MatchError(ContainSubstring("invalid RGBA8 target dimensions")))
	},
		Entry("zero width", 0, 1),
		Entry("negative height", 1, -1),
		Entry("scissor overflow", int(math.MaxInt32)+1, 1),
		Entry("transfer size overflow", 32768, 32768),
	)
})
