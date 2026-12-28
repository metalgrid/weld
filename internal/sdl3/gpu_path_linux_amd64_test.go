package sdl3

import (
	"testing"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU path pipeline", func() {
	It("packs premultiplied RGBA and exact integer controls into std140", func() {
		u := newGPUPathUniform(-17, ui.Color{R: 255, G: 51, B: 204, A: 128}, (1<<20)-1, true)
		alpha := float32(128) / 255
		Expect(u.premul).To(Equal([4]float32{alpha, float32(0.2) * alpha, float32(0.8) * alpha, alpha}))
		Expect(u.base).To(Equal(uint32((1 << 20) - 1)))
		Expect(u.clipY).To(Equal(int32(-17)))
		Expect(u.evenOdd).To(Equal(uint32(1)))
		Expect(newGPUPathUniform(0, ui.Color{}, 0, false).evenOdd).To(BeZero())
		Expect(unsafe.Offsetof(u.premul)).To(BeZero())
		Expect(unsafe.Offsetof(u.base)).To(Equal(uintptr(16)))
		Expect(unsafe.Offsetof(u.clipY)).To(Equal(uintptr(20)))
		Expect(unsafe.Offsetof(u.evenOdd)).To(Equal(uintptr(24)))
		Expect(unsafe.Sizeof(u)).To(Equal(uintptr(32)))
	})

	It("matches the SDL3 Linux amd64 storage and transfer ABI", func() {
		var dst sdl.GPUBufferRegion
		var src sdl.GPUTransferBufferLocation
		Expect(unsafe.Offsetof(dst.Buffer)).To(BeZero())
		Expect(unsafe.Offsetof(dst.Offset)).To(Equal(uintptr(8)))
		Expect(unsafe.Offsetof(dst.Size)).To(Equal(uintptr(12)))
		Expect(unsafe.Sizeof(dst)).To(Equal(uintptr(16)))
		Expect(unsafe.Offsetof(src.TransferBuffer)).To(BeZero())
		Expect(unsafe.Offsetof(src.Offset)).To(Equal(uintptr(8)))
		Expect(unsafe.Sizeof(src)).To(Equal(uintptr(16)))
	})

	It("copies staging input and reuses capacity without allocating", func() {
		p := &gpuPathPipeline{}
		data := [][4]float32{{3, 2, 0, 10}, {0, 0, 10, 4}, {10, 4, 7, 5}}
		Expect(p.stage(data)).To(Succeed())
		data[0][0] = 12
		Expect(p.data[0][0]).To(Equal(float32(3)))
		allocations := testing.AllocsPerRun(25, func() {
			if err := p.stage(data); err != nil {
				panic(err)
			}
		})
		Expect(allocations).To(BeZero())
		Expect(cap(p.data)).To(Equal(4))
		Expect(p.data).To(Equal(data))
	})

	It("accepts the exact data limit and clears stale staging on a rejected frame", func() {
		p := &gpuPathPipeline{}
		data := make([][4]float32, (1<<20)+1)
		Expect(p.stage(data[:1<<20])).To(Succeed())
		Expect(cap(p.data)).To(Equal(1 << 20))
		Expect(p.stage(data)).To(MatchError(ContainSubstring("limit is 1048576")))
		Expect(p.upload(nil)).To(Succeed()) // No SDL call on empty staging.
	})

	It("uploads only staged bytes in one copy pass without cycling either buffer", func() {
		s := &gpuPathBufferStub{}
		p := &gpuPathPipeline{api: s.api()}
		data := [][4]float32{{2, 1, 0, 10}, {0, 0, 0, 0}, {10, 0, 10, 8}}
		Expect(p.stage(data)).To(Succeed())
		Expect(s.calls).To(BeEmpty())
		Expect(p.upload(&s.cmd)).To(Succeed())
		Expect(s.calls).To(Equal([]string{"storage", "transfer", "map", "unmap", "begin", "copy", "end"}))
		Expect(s.storageInfo).To(Equal(sdl.GPUBufferCreateInfo{Usage: sdl.GPUBufferUsageGraphicsStorageRead, Size: 64}))
		Expect(s.transferInfo).To(Equal(sdl.GPUTransferBufferCreateInfo{Usage: sdl.GPUTransferBufferUsageUpload, Size: 64}))
		Expect(s.source).To(Equal(sdl.GPUTransferBufferLocation{TransferBuffer: p.transfer}))
		Expect(s.target).To(Equal(sdl.GPUBufferRegion{Buffer: p.storage, Size: 48}))
		Expect(s.mapped[:len(data)]).To(Equal(data))
		Expect(p.uploadCmd).To(BeIdenticalTo(&s.cmd))

		s.calls = nil
		Expect(p.stage(data[:1])).To(Succeed())
		Expect(p.uploadCmd).To(BeNil())
		Expect(p.upload(&s.cmd)).To(Succeed())
		Expect(s.calls).To(Equal([]string{"map", "unmap", "begin", "copy", "end"}))
		Expect(s.target.Size).To(Equal(uint32(16)))

		s.calls = nil
		Expect(p.stage(nil)).To(Succeed())
		Expect(p.upload(&s.cmd)).To(Succeed())
		Expect(p.uploadCmd).To(BeNil())
		Expect(s.calls).To(BeEmpty())
		p.close()
		p.close()
		Expect(s.calls).To(Equal([]string{"release transfer", "release storage"}))
	})

	It("grows both buffers together and preserves the previous pair if growth fails", func() {
		s := &gpuPathBufferStub{}
		p := &gpuPathPipeline{api: s.api()}
		DeferCleanup(p.close)
		Expect(p.stage(make([][4]float32, 1))).To(Succeed())
		Expect(p.upload(&s.cmd)).To(Succeed())
		oldStorage, oldTransfer := p.storage, p.transfer
		Expect(p.stage(make([][4]float32, 5))).To(Succeed())
		s.calls, s.fail = nil, "transfer"
		Expect(p.upload(&s.cmd)).To(MatchError(ContainSubstring("create path transfer buffer")))
		Expect(s.calls).To(Equal([]string{"storage", "transfer", "release storage"}))
		Expect(p.capacity).To(Equal(1))
		Expect(p.storage).To(BeIdenticalTo(oldStorage))
		Expect(p.transfer).To(BeIdenticalTo(oldTransfer))
		Expect(p.uploadCmd).To(BeNil())

		s.calls, s.fail = nil, ""
		Expect(p.upload(&s.cmd)).To(Succeed())
		Expect(s.calls).To(Equal([]string{"storage", "transfer", "release transfer", "release storage", "map", "unmap", "begin", "copy", "end"}))
		Expect(p.capacity).To(Equal(8))
		Expect(s.target.Size).To(Equal(uint32(80)))
	})

	DescribeTable("does not mark an unsuccessful upload ready for draw",
		func(fail, message string, calls []string) {
			s := &gpuPathBufferStub{fail: fail}
			p := &gpuPathPipeline{api: s.api()}
			DeferCleanup(p.close)
			Expect(p.stage([][4]float32{{}})).To(Succeed())
			Expect(p.upload(&s.cmd)).To(MatchError(ContainSubstring(message)))
			Expect(p.uploadCmd).To(BeNil())
			Expect(s.calls).To(Equal(calls))
		},
		Entry("storage", "storage", "create path storage buffer", []string{"storage"}),
		Entry("mapping", "map", "map path transfer buffer", []string{"storage", "transfer", "map"}),
		Entry("copy pass", "begin", "begin path upload pass", []string{"storage", "transfer", "map", "unmap", "begin"}),
	)
})

type gpuPathBufferStub struct {
	calls        []string
	fail         string
	storage      sdl.GPUBuffer
	transfer     sdl.GPUTransferBuffer
	storageInfo  sdl.GPUBufferCreateInfo
	transferInfo sdl.GPUTransferBufferCreateInfo
	cmd          sdl.GPUCommandBuffer
	pass         sdl.GPUCopyPass
	mapped       [8][4]float32
	source       sdl.GPUTransferBufferLocation
	target       sdl.GPUBufferRegion
}

func (s *gpuPathBufferStub) api() gpuPathBufferAPI {
	return gpuPathBufferAPI{
		createBuffer: func(_ *sdl.GPUDevice, info *sdl.GPUBufferCreateInfo) *sdl.GPUBuffer {
			s.calls = append(s.calls, "storage")
			s.storageInfo = *info
			if s.fail == "storage" {
				return nil
			}
			return &s.storage
		},
		createTransfer: func(_ *sdl.GPUDevice, info *sdl.GPUTransferBufferCreateInfo) *sdl.GPUTransferBuffer {
			s.calls = append(s.calls, "transfer")
			s.transferInfo = *info
			if s.fail == "transfer" {
				return nil
			}
			return &s.transfer
		},
		releaseBuffer: func(*sdl.GPUDevice, *sdl.GPUBuffer) {
			s.calls = append(s.calls, "release storage")
		},
		releaseTransfer: func(*sdl.GPUDevice, *sdl.GPUTransferBuffer) {
			s.calls = append(s.calls, "release transfer")
		},
		mapTransfer: func(_ *sdl.GPUDevice, buffer *sdl.GPUTransferBuffer, cycle bool) unsafe.Pointer {
			s.calls = append(s.calls, "map")
			Expect(buffer).To(BeIdenticalTo(&s.transfer))
			Expect(cycle).To(BeFalse())
			if s.fail == "map" {
				return nil
			}
			return unsafe.Pointer(&s.mapped[0])
		},
		unmapTransfer: func(_ *sdl.GPUDevice, buffer *sdl.GPUTransferBuffer) {
			s.calls = append(s.calls, "unmap")
			Expect(buffer).To(BeIdenticalTo(&s.transfer))
		},
		begin: func(cmd *sdl.GPUCommandBuffer) *sdl.GPUCopyPass {
			s.calls = append(s.calls, "begin")
			Expect(cmd).To(BeIdenticalTo(&s.cmd))
			if s.fail == "begin" {
				return nil
			}
			return &s.pass
		},
		copy: func(pass *sdl.GPUCopyPass, src *sdl.GPUTransferBufferLocation, dst *sdl.GPUBufferRegion, cycle bool) {
			s.calls = append(s.calls, "copy")
			Expect(pass).To(BeIdenticalTo(&s.pass))
			Expect(cycle).To(BeFalse())
			s.source, s.target = *src, *dst
		},
		end: func(pass *sdl.GPUCopyPass) {
			s.calls = append(s.calls, "end")
			Expect(pass).To(BeIdenticalTo(&s.pass))
		},
		lastError: func() string { return "stub failure" },
	}
}
