package sdl3

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/purego-sdl3/sdl"
)

// SDL 3.4 exposes the adapter name but not its texture extent limit. Query
// the same Vulkan loader only above the portable 2D minimum. One gpuABI
// serves one device on the UI thread, including all its sibling windows.
func (a *gpuABI) checkBitmapSize(device *sdl.GPUDevice, src bitmapSource) error {
	if src.width <= 4096 && src.height <= 4096 {
		return nil
	}
	if a.bitmapLimits.width == 0 {
		props := sdl.GetGPUDeviceProperties(device)
		if props == 0 {
			return gpuFailure("get image device properties", sdl.GetError())
		}
		name := sdl.GetStringProperty(props, sdl.PropGPUDeviceNameString, "")
		if name == "" {
			return errors.New("sdl3 gpu: cannot identify the image device")
		}
		limits, err := a.queryBitmapLimits(name)
		if err != nil {
			return err
		}
		a.bitmapLimits = limits
	}
	l := a.bitmapLimits
	if !l.supports(src.width, src.height, uint64(len(src.rgba))) {
		return fmt.Errorf("sdl3 gpu: image %dx%d exceeds Vulkan RGBA limits (%dx%d, %d bytes)", src.width, src.height, l.width, l.height, l.resourceBytes)
	}
	return nil
}

// Vulkan 1.0, Linux amd64. Only the name field of VkPhysicalDeviceProperties
// is needed. Reserve aligned storage for the UUID, limits and sparse properties.
type vkBitmapProperties struct {
	_    [5]uint32
	name [256]byte
	_    [80]uint64
}

type vkBitmapInstanceInfo struct {
	sType          uint32
	next           uintptr
	flags          uint32
	application    uintptr
	layerCount     uint32
	layers         uintptr
	extensionCount uint32
	extensions     **byte
}

// VkImageFormatProperties for an optimal, sampled RGBA8 2D texture.
type vkBitmapFormat struct {
	width, height, depth                 uint32
	mipLevels, arrayLayers, sampleCounts uint32
	resourceBytes                        uint64
}

func (l vkBitmapFormat) supports(w, h int, n uint64) bool {
	return w <= int(l.width) && h <= int(l.height) && n <= l.resourceBytes
}

// A device name need not be unique. Accept only sizes all matches support.
func (l *vkBitmapFormat) include(other vkBitmapFormat) {
	if l.width == 0 {
		*l = other
		return
	}
	l.width = min(l.width, other.width)
	l.height = min(l.height, other.height)
	l.resourceBytes = min(l.resourceBytes, other.resourceBytes)
}

func (a *gpuABI) queryBitmapLimits(name string) (vkBitmapFormat, error) {
	var none vkBitmapFormat
	address, err := purego.Dlsym(a.library, "SDL_Vulkan_GetVkGetInstanceProcAddr")
	if err != nil {
		return none, fmt.Errorf("sdl3 gpu: locate Vulkan loader: %w", err)
	}
	var loader func() uintptr
	purego.RegisterFunc(&loader, address)
	proc := loader()
	if proc == 0 {
		return none, gpuFailure("get Vulkan loader", sdl.GetError())
	}
	var getProc func(uintptr, string) uintptr
	purego.RegisterFunc(&getProc, proc)
	var instance uintptr
	bind := func(symbol string, target any) error {
		ptr := getProc(instance, symbol)
		if ptr == 0 {
			return fmt.Errorf("sdl3 gpu: missing Vulkan entry point %s", symbol)
		}
		purego.RegisterFunc(target, ptr)
		return nil
	}
	var create func(*vkBitmapInstanceInfo, uintptr, *uintptr) int32
	if err := bind("vkCreateInstance", &create); err != nil {
		return none, err
	}
	// Request the same portability adapters as SDL. Older loaders can
	// reject this extension, in which case neither instance enumerates them.
	const extensionNotPresent = -7 // VK_ERROR_EXTENSION_NOT_PRESENT
	extension := []byte("VK_KHR_portability_enumeration\x00")
	first := &extension[0]
	info := vkBitmapInstanceInfo{sType: 1, flags: 1, extensionCount: 1, extensions: &first}
	result := create(&info, 0, &instance)
	if result == extensionNotPresent {
		result = create(&vkBitmapInstanceInfo{sType: 1}, 0, &instance)
	}
	if result != 0 {
		return none, fmt.Errorf("sdl3 gpu: create Vulkan capability instance: %d", result)
	}
	var destroy func(uintptr, uintptr)
	if err := bind("vkDestroyInstance", &destroy); err != nil {
		return none, err
	}
	defer destroy(instance, 0)
	var enumerate func(uintptr, *uint32, *uintptr) int32
	var properties func(uintptr, *vkBitmapProperties)
	var format func(uintptr, uint32, uint32, uint32, uint32, uint32, *vkBitmapFormat) int32
	if err := bind("vkEnumeratePhysicalDevices", &enumerate); err != nil {
		return none, err
	}
	if err := bind("vkGetPhysicalDeviceProperties", &properties); err != nil {
		return none, err
	}
	if err := bind("vkGetPhysicalDeviceImageFormatProperties", &format); err != nil {
		return none, err
	}
	var count uint32
	if result := enumerate(instance, &count, nil); result != 0 || count == 0 {
		return none, fmt.Errorf("sdl3 gpu: count Vulkan adapters: %d (count %d)", result, count)
	}
	devices := make([]uintptr, count)
	if result := enumerate(instance, &count, &devices[0]); result != 0 {
		return none, fmt.Errorf("sdl3 gpu: enumerate Vulkan adapters: %d", result)
	}
	var limits vkBitmapFormat
	for _, dev := range devices[:count] {
		var props vkBitmapProperties
		properties(dev, &props)
		end := bytes.IndexByte(props.name[:], 0)
		if end < 0 || string(props.name[:end]) != name {
			continue
		}
		// Match SDL's VK_FORMAT_R8G8B8A8_UNORM, VK_IMAGE_TYPE_2D, optimal
		// tiling, transfer source, transfer destination and sampled usage.
		var candidate vkBitmapFormat
		if result := format(dev, 37, 1, 0, 1|2|4, 0, &candidate); result != 0 || candidate.width == 0 || candidate.height == 0 || candidate.resourceBytes == 0 {
			return none, fmt.Errorf("sdl3 gpu: query Vulkan RGBA limits for %q: %d", name, result)
		}
		limits.include(candidate)
	}
	if limits.width == 0 {
		return none, fmt.Errorf("sdl3 gpu: cannot match Vulkan adapter %q", name)
	}
	return limits, nil
}
