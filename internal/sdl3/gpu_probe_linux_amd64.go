package sdl3

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

const (
	probeWidth  = 64
	probeHeight = 48
	probeStride = probeWidth * 4
	probeBytes  = probeStride * probeHeight
	probeFormat = sdl.GPUTextureFormatR8G8B8A8Unorm
)

//go:embed shaders/rounded.vert.spv
var probeVertex []byte

//go:embed shaders/rounded.frag.spv
var probeFragment []byte

// SDL reports native errors as text. Drivers may not identify device loss.
func gpuFailure(operation, detail string) error {
	if strings.Contains(detail, "VK_ERROR_DEVICE_LOST") {
		return fmt.Errorf("sdl3 gpu: %s: %w (%s)", operation, ErrGPUDeviceFailed, detail)
	}
	if detail == "" {
		detail = "SDL supplied no error detail"
	}
	return fmt.Errorf("sdl3 gpu: %s: %s", operation, detail)
}

type gpuDeviceInfo struct {
	version, video, backend, device, driver, driverVersion, driverInfo string
}

type gpuProbeResult struct {
	gpuDeviceInfo
	first, second *image.RGBA
}

// withHardwareGPU owns SDL and an isolated Vulkan device for run. Its caller
// must be on Linux's main thread; no window is claimed.
func withHardwareGPU(run func(*gpuABI, *sdl.GPUDevice) error) (result gpuDeviceInfo, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if syscall.Gettid() != os.Getpid() {
		return result, errors.New("sdl3 gpu: offscreen setup must run on the main OS thread")
	}

	// The probe child owns SDL globally. Even failed initialization
	// requires final shutdown on the main thread.
	defer sdl.Quit()
	if !sdl.Init(sdl.InitVideo) {
		return result, gpuFailure("initialize SDL video for Vulkan", sdl.GetError())
	}
	gpu, info, err := newHardwareGPU()
	if err != nil {
		return info, err
	}
	defer func() { err = errors.Join(err, gpu.close()) }()
	return info, run(gpu.abi, gpu.device)
}

// hardwareGPU owns the device and its ABI bindings, but not SDL video.
type hardwareGPU struct {
	abi    *gpuABI
	device *sdl.GPUDevice
}

// newHardwareGPU requires initialized SDL video on the owning thread.
func newHardwareGPU() (_ *hardwareGPU, info gpuDeviceInfo, err error) {
	major, minor, patch := sdl.GetVersion()
	info.version = fmt.Sprintf("%d.%d.%d", major, minor, patch)
	info.video = sdl.GetCurrentVideoDriver()
	// Use a runtime that supports the device identity properties and honors
	// the Vulkan hardware-only device selection property.
	if major != 3 || minor < 4 {
		return nil, info, fmt.Errorf("sdl3 gpu: SDL %s is unsupported; require SDL 3.4 or newer in the 3.x series", info.version)
	}
	gpu := new(hardwareGPU)
	gpu.abi, err = openGPUABI()
	if err != nil {
		return nil, info, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, gpu.close())
		}
	}()
	gpu.device, err = gpu.abi.createHardwareVulkanDevice()
	if err != nil {
		return nil, info, err
	}
	info.backend = sdl.GetGPUDeviceDriver(gpu.device)
	if info.backend != "vulkan" {
		return nil, info, fmt.Errorf("sdl3 gpu: requested Vulkan, got backend %q", info.backend)
	}
	props := sdl.GetGPUDeviceProperties(gpu.device)
	if props == 0 {
		return nil, info, gpuFailure("get Vulkan device properties", sdl.GetError())
	}
	info.device = sdl.GetStringProperty(props, sdl.PropGPUDeviceNameString, "")
	if info.device == "" {
		return nil, info, errors.New("sdl3 gpu: SDL did not identify the selected Vulkan physical device")
	}
	info.driver = sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverNameString, "")
	info.driverVersion = sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverVersionString, "")
	info.driverInfo = sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverInfoString, "")
	return gpu, info, nil
}

func (g *hardwareGPU) close() error {
	if g.device != nil {
		sdl.DestroyGPUDevice(g.device)
		g.device = nil
	}
	if g.abi != nil {
		err := g.abi.close()
		g.abi = nil
		return err
	}
	return nil
}

func probeRoundedGPU() (gpuProbeResult, error) {
	var result gpuProbeResult
	info, err := withHardwareGPU(func(abi *gpuABI, device *sdl.GPUDevice) error {
		pipeline, err := newOffscreenPipeline(device, "rounded", probeFragment, shaderBindings{}, sdl.GPUColorTargetBlendState{})
		if err != nil {
			return err
		}
		defer sdl.ReleaseGPUGraphicsPipeline(device, pipeline)

		result.first, err = abi.renderRoundedProbe(device, pipeline)
		if err != nil {
			return err
		}
		result.second, err = abi.renderRoundedProbe(device, pipeline)
		return err
	})
	result.gpuDeviceInfo = info
	return result, err
}

func (a *gpuABI) createHardwareVulkanDevice() (*sdl.GPUDevice, error) {
	props := sdl.CreateProperties()
	if props == 0 {
		return nil, gpuFailure("create Vulkan device properties", sdl.GetError())
	}
	defer sdl.DestroyProperties(props)
	if !sdl.SetStringProperty(props, sdl.PropGPUDeviceCreateNameString, "vulkan") ||
		!sdl.SetBooleanProperty(props, sdl.PropGPUDeviceCreateShadersSpirvBoolean, true) ||
		!sdl.SetBooleanProperty(props, sdl.PropGPUDeviceCreateVulkanRequireHardwareAccelerationBoolean, true) {
		return nil, gpuFailure("request hardware Vulkan with SPIR-V", sdl.GetError())
	}
	device := a.createDevice(props)
	if device == nil {
		return nil, gpuFailure("create hardware Vulkan device with SPIR-V", sdl.GetError())
	}
	return device, nil
}

type shaderBindings struct{ uniforms, samplers, storage uint32 }

func newOffscreenPipeline(device *sdl.GPUDevice, name string, fragmentCode []byte, bindings shaderBindings, blend sdl.GPUColorTargetBlendState) (*sdl.GPUGraphicsPipeline, error) {
	vertex, err := newOffscreenShader(device, probeVertex, sdl.GPUShaderStageVertex, "offscreen vertex", shaderBindings{})
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, vertex)
	fragment, err := newOffscreenShader(device, fragmentCode, sdl.GPUShaderStageFragment, name+" fragment", bindings)
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, fragment)

	pipeline := sdl.CreateGPUGraphicsPipeline(device, new(sdl.GPUGraphicsPipelineCreateInfo{
		VertexShader:   vertex,
		FragmentShader: fragment,
		PrimitiveType:  sdl.GPUPrimitiveTypeTrianglelist,
		RasterizerState: sdl.GPURasterizerState{
			EnableDepthClip: true,
		},
		TargetInfo: sdl.GPUGraphicsPipelineTargetInfo{
			ColorTargetDescriptions: new(sdl.GPUColorTargetDescription{Format: probeFormat, BlendState: blend}),
			NumColorTargets:         1,
		},
	}))
	if pipeline == nil {
		return nil, gpuFailure("create "+name+" graphics pipeline", sdl.GetError())
	}
	return pipeline, nil
}

func newOffscreenShader(device *sdl.GPUDevice, code []byte, stage sdl.GPUShaderStage, name string, bindings shaderBindings) (*sdl.GPUShader, error) {
	if len(code) < 20 || len(code)%4 != 0 {
		return nil, fmt.Errorf("sdl3 gpu: invalid embedded %s SPIR-V length: %d bytes", name, len(code))
	}
	// Vulkan consumes SPIR-V as aligned words. Embedded bytes have no
	// alignment guarantee, so copy them into word-aligned storage.
	words := make([]uint32, len(code)/4)
	aligned := (*byte)(unsafe.Pointer(&words[0]))
	copy(unsafe.Slice(aligned, len(code)), code)
	info := sdl.GPUShaderCreateInfo{
		CodeSize:          uint64(len(code)),
		Code:              aligned,
		Format:            sdl.GPUShaderFormatSPIRV,
		Stage:             stage,
		NumUniformBuffers: bindings.uniforms,
		NumSamplers:       bindings.samplers,
		NumStorageBuffers: bindings.storage,
	}
	info.SetEntryPoint("main")
	shader := sdl.CreateGPUShader(device, &info)
	if shader == nil {
		return nil, gpuFailure("create "+name+" SPIR-V shader", sdl.GetError())
	}
	return shader, nil
}
