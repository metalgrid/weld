package sdl3

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/purego-sdl3/sdl"
)

// gpuABI fills only the gaps in the pinned binding. The signatures and
// pointer argument layouts are checked against SDL_gpu.h in testdata/gpu.
type gpuABI struct {
	bitmapLimits vkBitmapFormat
	library      uintptr
	createDevice func(sdl.PropertiesID) *sdl.GPUDevice
	cancel       func(*sdl.GPUCommandBuffer) bool
	download     func(*sdl.GPUCopyPass, *sdl.GPUTextureRegion, *sdl.GPUTextureTransferInfo)
	submit       func(*sdl.GPUCommandBuffer) *sdl.GPUFence
	wait         func(*sdl.GPUDevice, bool, **sdl.GPUFence, uint32) bool
	releaseFence func(*sdl.GPUDevice, *sdl.GPUFence)
	waitIdle     func(*sdl.GPUDevice) bool

	// blit records a command outside any GPU pass. SDL reads but does not
	// modify the info, and the call neither submits nor returns a status.
	blit func(*sdl.GPUCommandBuffer, *sdl.GPUBlitInfo)
}

func openGPUABI() (*gpuABI, error) {
	// Match purego-sdl3's local-first lookup so SDL objects are never passed
	// to a second copy of the library.
	const name = "libSDL3.so.0"
	library, localErr := purego.Dlopen("./"+name, purego.RTLD_LAZY)
	if localErr != nil {
		var err error
		library, err = purego.Dlopen(name, purego.RTLD_LAZY)
		if err != nil {
			return nil, fmt.Errorf("sdl3 gpu: open %s: %w", name, errors.Join(err, localErr))
		}
	}
	abi := &gpuABI{library: library}
	for _, binding := range []struct {
		name string
		fn   any
	}{
		{"SDL_CreateGPUDeviceWithProperties", &abi.createDevice},
		{"SDL_CancelGPUCommandBuffer", &abi.cancel},
		{"SDL_DownloadFromGPUTexture", &abi.download},
		{"SDL_SubmitGPUCommandBufferAndAcquireFence", &abi.submit},
		{"SDL_WaitForGPUFences", &abi.wait},
		{"SDL_ReleaseGPUFence", &abi.releaseFence},
		{"SDL_WaitForGPUIdle", &abi.waitIdle},
		{"SDL_BlitGPUTexture", &abi.blit},
	} {
		address, err := purego.Dlsym(library, binding.name)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("sdl3 gpu: resolve %s: %w", binding.name, err), abi.close())
		}
		purego.RegisterFunc(binding.fn, address)
	}
	return abi, nil
}

func (a *gpuABI) close() error {
	if err := purego.Dlclose(a.library); err != nil {
		return fmt.Errorf("sdl3 gpu: close SDL library handle: %w", err)
	}
	return nil
}
