package sdl3

import (
	"image"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU bitmap primitives", func() {
	It("keeps unclipped physical bounds and absolute source edges and a rounded mask in four std140 vectors", func() {
		bounds := gpuRectBounds{-2.25, 4.5, 16.25, 20.5}
		rect := gpuRectUniform{bounds: bounds, stop: [4]float32{1, 2, 31, 42}, shape: [4]float32{7}}
		u := newGPUBitmapUniform(rect, image.Rect(2, 5, 11, 6))
		Expect(u.bounds).To(Equal(bounds))
		Expect(u.source).To(Equal([4]float32{2, 5, 11, 6}))
		Expect(unsafe.Offsetof(u.bounds)).To(BeZero())
		Expect(unsafe.Offsetof(u.source)).To(Equal(uintptr(16)))
		Expect(u.mask).To(Equal(rect.stop))
		Expect(u.shape).To(Equal(rect.shape))
		Expect(unsafe.Offsetof(u.mask)).To(Equal(uintptr(32)))
		Expect(unsafe.Offsetof(u.shape)).To(Equal(uintptr(48)))
		Expect(unsafe.Sizeof(u)).To(Equal(uintptr(64)))
	})

	It("blends premultiplied samples without multiplying RGB by alpha again", func() {
		blend := gpuBitmapBlendState()
		Expect(blend.EnableBlend).To(BeTrue())
		Expect(blend.SrcColorBlendFactor).To(Equal(sdl.GPUBlendFactorOne))
		Expect(blend.SrcAlphaBlendFactor).To(Equal(sdl.GPUBlendFactorOne))
		Expect(blend.DstColorBlendFactor).To(Equal(sdl.GPUBlendFactorOneMinusSrcAlpha))
		Expect(blend.DstAlphaBlendFactor).To(Equal(sdl.GPUBlendFactorOneMinusSrcAlpha))
		Expect(blend.ColorBlendOp).To(Equal(sdl.GPUBlendOpAdd))
		Expect(blend.AlphaBlendOp).To(Equal(sdl.GPUBlendOpAdd))
	})

	DescribeTable("rejects malformed RGBA uploads before calling SDL",
		func(width, height, size int, message string) {
			texture, err := (gpuBitmapUploadAPI{}).upload(nil, width, height, make([]byte, size))
			Expect(texture).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("zero width", 0, 1, 0, "dimensions"),
		Entry("negative height", 1, -1, 0, "dimensions"),
		Entry("dimension overflow", math.MaxInt, 1, 0, "dimensions"),
		Entry("byte count overflow", 32768, 32768, 0, "dimensions"),
		Entry("short input", 2, 1, 7, "RGBA bitmap data"),
		Entry("padded input", 2, 1, 9, "RGBA bitmap data"),
	)

	It("copies tight RGBA8 and waits on a private upload fence before returning the texture", func() {
		u := &gpuBitmapUploadStub{}
		texture, err := u.api().upload(nil, 2, 1, u.pixels())
		Expect(err).NotTo(HaveOccurred())
		Expect(texture).To(BeIdenticalTo(&u.texture))
		Expect(u.calls).To(Equal([]string{"texture", "transfer", "map", "unmap", "acquire", "begin", "upload", "end", "submit", "wait", "release fence", "release transfer"}))
	})

	It("distinguishes a refused texture from device loss", func() {
		u := &gpuBitmapUploadStub{fail: "texture"}
		api := u.api()
		_, err := api.upload(nil, 2, 1, u.pixels())
		Expect(err).To(MatchError(errBitmapTexture))
		api.lastError = func() string { return "VK_ERROR_DEVICE_LOST" }
		_, err = api.upload(nil, 2, 1, u.pixels())
		Expect(err).To(MatchError(ErrGPUDeviceFailed))
		Expect(err).NotTo(MatchError(errBitmapTexture))
	})

	DescribeTable("fails closed and releases only acquired SDL handles",
		func(fail, message string, cleanup ...string) {
			u := &gpuBitmapUploadStub{fail: fail}
			texture, err := u.api().upload(nil, 2, 1, u.pixels())
			Expect(texture).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(u.calls[len(u.calls)-len(cleanup):]).To(Equal(cleanup))
		},
		Entry("texture creation", "texture", "create RGBA bitmap texture", "texture"),
		Entry("transfer creation", "transfer", "create bitmap upload buffer", "transfer", "release texture"),
		Entry("map", "map", "map bitmap upload buffer", "map", "release transfer", "release texture"),
		Entry("acquire", "acquire", "acquire bitmap upload command buffer", "acquire", "release transfer", "release texture"),
		Entry("begin", "begin", "begin bitmap upload pass", "begin", "cancel", "release transfer", "release texture"),
		Entry("cancel", "cancel", "cancel bitmap upload command buffer", "begin", "cancel", "release transfer", "release texture"),
		Entry("submit", "submit", "submit bitmap upload command buffer", "submit", "release transfer", "release texture"),
		Entry("wait", "wait", "wait for bitmap upload fence", "wait", "release fence", "release transfer", "release texture"),
	)
})

type gpuBitmapUploadStub struct {
	fail     string
	calls    []string
	mapped   [8]byte
	texture  sdl.GPUTexture
	transfer sdl.GPUTransferBuffer
	cmd      sdl.GPUCommandBuffer
	pass     sdl.GPUCopyPass
	fence    sdl.GPUFence
}

func (u *gpuBitmapUploadStub) pixels() []byte {
	return []byte{63, 24, 42, 127, 3, 5, 11, 11}
}

func (u *gpuBitmapUploadStub) step(name string) bool {
	u.calls = append(u.calls, name)
	return u.fail != name
}

func (u *gpuBitmapUploadStub) api() gpuBitmapUploadAPI {
	return gpuBitmapUploadAPI{
		gpuFrameAPI: gpuFrameAPI{
			createTexture: func(_ *sdl.GPUDevice, info *sdl.GPUTextureCreateInfo) *sdl.GPUTexture {
				Expect(*info).To(Equal(sdl.GPUTextureCreateInfo{
					Type: sdl.GPUTextureType2D, Format: sdl.GPUTextureFormatR8G8B8A8Unorm, Usage: sdl.GPUTextureUsageSampler,
					Width: 2, Height: 1, LayerCountOrDepth: 1, NumLevels: 1,
				}))
				if !u.step("texture") {
					return nil
				}
				return &u.texture
			},
			releaseTexture: func(_ *sdl.GPUDevice, texture *sdl.GPUTexture) {
				Expect(texture).To(BeIdenticalTo(&u.texture))
				u.step("release texture")
			},
			createTransfer: func(_ *sdl.GPUDevice, info *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer {
				Expect(*info).To(Equal(sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPUTransferBufferUsageUpload, Size: 8}))
				if !u.step("transfer") {
					return nil
				}
				return &u.transfer
			},
			releaseTransfer: func(_ *sdl.GPUDevice, transfer *sdl.GPUTransferBuffer) {
				Expect(transfer).To(BeIdenticalTo(&u.transfer))
				u.step("release transfer")
			},
			mapTransfer: func(_ *sdl.GPUDevice, transfer *sdl.GPUTransferBuffer, cycle bool) unsafe.Pointer {
				Expect(transfer).To(BeIdenticalTo(&u.transfer))
				Expect(cycle).To(BeFalse())
				if !u.step("map") {
					return nil
				}
				return unsafe.Pointer(&u.mapped[0])
			},
			unmapTransfer: func(_ *sdl.GPUDevice, transfer *sdl.GPUTransferBuffer) {
				Expect(transfer).To(BeIdenticalTo(&u.transfer))
				Expect(u.mapped[:]).To(Equal(u.pixels()))
				u.step("unmap")
			},
			acquire: func(*sdl.GPUDevice) *sdl.GPUCommandBuffer {
				if !u.step("acquire") {
					return nil
				}
				return &u.cmd
			},
			cancel: func(cmd *sdl.GPUCommandBuffer) bool {
				Expect(cmd).To(BeIdenticalTo(&u.cmd))
				return u.step("cancel")
			},
			submit: func(cmd *sdl.GPUCommandBuffer) *sdl.GPUFence {
				Expect(cmd).To(BeIdenticalTo(&u.cmd))
				if !u.step("submit") {
					return nil
				}
				return &u.fence
			},
			wait: func(_ *sdl.GPUDevice, all bool, fences **sdl.GPUFence, count uint32) bool {
				Expect(all).To(BeTrue())
				Expect(count).To(BeNumerically("==", 1))
				Expect(*fences).To(BeIdenticalTo(&u.fence))
				return u.step("wait")
			},
			releaseFence: func(_ *sdl.GPUDevice, fence *sdl.GPUFence) {
				Expect(fence).To(BeIdenticalTo(&u.fence))
				u.step("release fence")
			},
			lastError: func() string { return "stub failure" },
		},
		begin: func(cmd *sdl.GPUCommandBuffer) *sdl.GPUCopyPass {
			Expect(cmd).To(BeIdenticalTo(&u.cmd))
			if !u.step("begin") || u.fail == "cancel" {
				return nil
			}
			return &u.pass
		},
		copy: func(pass *sdl.GPUCopyPass, source *sdl.GPUTextureTransferInfo, dest *sdl.GPUTextureRegion, cycle bool) {
			Expect(pass).To(BeIdenticalTo(&u.pass))
			Expect(*source).To(Equal(sdl.GPUTextureTransferInfo{TransferBuffer: &u.transfer, PixelsPerRow: 2, RowsPerLayer: 1}))
			Expect(*dest).To(Equal(sdl.GPUTextureRegion{Texture: &u.texture, W: 2, H: 1, D: 1}))
			Expect(cycle).To(BeFalse())
			u.step("upload")
		},
		end: func(pass *sdl.GPUCopyPass) {
			Expect(pass).To(BeIdenticalTo(&u.pass))
			u.step("end")
		},
	}
}
