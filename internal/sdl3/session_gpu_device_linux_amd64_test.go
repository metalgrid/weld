package sdl3

import (
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU device leases", func() {
	It("keeps no lease when device creation fails", func() {
		var owner sessionGPUDevice
		unavailable := errors.New("test: device unavailable")
		device, err := owner.acquire(func() (*hardwareGPU, gpuDeviceInfo, error) {
			return nil, gpuDeviceInfo{}, unavailable
		})
		Expect(device).To(BeNil())
		Expect(err).To(MatchError(unavailable))
		Expect(owner).To(BeZero())
	})
})
