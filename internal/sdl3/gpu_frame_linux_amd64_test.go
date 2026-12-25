package sdl3

import (
	"image/color"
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
				record: func(*sdl.GPUCommandBuffer, *sdl.GPUGraphicsPipeline, *sdl.GPUTexture, *sdl.GPUTransferBuffer) error {
					if !record("record") {
						return gpuFailure("begin texture download pass", "injected record failure")
					}
					return nil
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
			frame, err := api.render(new(sdl.GPUDevice), new(sdl.GPUGraphicsPipeline))
			if failAt != "" {
				Expect(frame).To(BeNil())
				Expect(err).To(MatchError(ContainSubstring(diagnostic)))
				if deviceLost {
					Expect(err).To(MatchError(errGPUDeviceLost))
				}
			} else {
				Expect(err).NotTo(HaveOccurred())
				Expect(frame.RGBAAt(0, 0)).To(Equal(color.RGBA{A: 255}))
			}
			Expect(calls).To(Equal(wantCalls))
		},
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
})
