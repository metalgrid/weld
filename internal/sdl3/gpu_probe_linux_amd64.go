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

var errGPUDeviceLost = errors.New("gpu device lost")

// SDL reports native errors as text. Treat every failed operation as terminal
// for this one-shot probe, even if a driver doesn't identify device loss.
func gpuFailure(operation, detail string) error {
	if strings.Contains(detail, "VK_ERROR_DEVICE_LOST") {
		return fmt.Errorf("sdl3 gpu: %s: %w (%s)", operation, errGPUDeviceLost, detail)
	}
	if detail == "" {
		detail = "SDL supplied no error detail"
	}
	return fmt.Errorf("sdl3 gpu: %s: %s", operation, detail)
}

type gpuProbeResult struct {
	version, video, backend, device, driver, driverVersion, driverInfo string
	first, second                                                      *image.RGBA
}

// probeRoundedGPU owns an isolated Vulkan device. Its caller must run on
// Linux's main thread for SDL video initialization; no window is claimed.
func probeRoundedGPU() (result gpuProbeResult, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if syscall.Gettid() != os.Getpid() {
		return result, errors.New("sdl3 gpu: the offscreen probe must run on the main OS thread")
	}

	major, minor, patch := sdl.GetVersion()
	result.version = fmt.Sprintf("%d.%d.%d", major, minor, patch)
	// Use a runtime that supports the device identity properties and honors
	// the Vulkan hardware-only device selection property.
	if major != 3 || minor < 4 {
		return result, fmt.Errorf("sdl3 gpu: SDL %s is unsupported; require SDL 3.4 or newer in the 3.x series", result.version)
	}
	abi, err := openGPUABI()
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, abi.close()) }()

	// The probe child owns SDL globally. Even failed initialization
	// requires final shutdown on the main thread.
	defer sdl.Quit()
	if !sdl.Init(sdl.InitVideo) {
		return result, gpuFailure("initialize SDL video for Vulkan", sdl.GetError())
	}
	result.video = sdl.GetCurrentVideoDriver()

	device, err := abi.createHardwareVulkanDevice()
	if err != nil {
		return result, err
	}
	defer sdl.DestroyGPUDevice(device)

	result.backend = sdl.GetGPUDeviceDriver(device)
	if result.backend != "vulkan" {
		return result, fmt.Errorf("sdl3 gpu: requested Vulkan, got backend %q", result.backend)
	}
	props := sdl.GetGPUDeviceProperties(device)
	if props == 0 {
		return result, gpuFailure("get Vulkan device properties", sdl.GetError())
	}
	result.device = sdl.GetStringProperty(props, sdl.PropGPUDeviceNameString, "")
	if result.device == "" {
		return result, errors.New("sdl3 gpu: SDL did not identify the selected Vulkan physical device")
	}
	result.driver = sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverNameString, "")
	result.driverVersion = sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverVersionString, "")
	result.driverInfo = sdl.GetStringProperty(props, sdl.PropGPUDeviceDriverInfoString, "")

	pipeline, err := newRoundedPipeline(device)
	if err != nil {
		return result, err
	}
	defer sdl.ReleaseGPUGraphicsPipeline(device, pipeline)

	frame := abi.frameAPI()
	first, err := frame.render(device, pipeline)
	if err != nil {
		return result, err
	}
	second, err := frame.render(device, pipeline)
	if err != nil {
		return result, err
	}
	result.first, result.second = first, second
	return result, nil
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

func newRoundedPipeline(device *sdl.GPUDevice) (*sdl.GPUGraphicsPipeline, error) {
	vertex, err := newProbeShader(device, probeVertex, sdl.GPUShaderStageVertex, "vertex")
	if err != nil {
		return nil, err
	}
	defer sdl.ReleaseGPUShader(device, vertex)
	fragment, err := newProbeShader(device, probeFragment, sdl.GPUShaderStageFragment, "fragment")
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
			ColorTargetDescriptions: new(sdl.GPUColorTargetDescription{Format: probeFormat}),
			NumColorTargets:         1,
		},
	}))
	if pipeline == nil {
		return nil, gpuFailure("create rounded graphics pipeline", sdl.GetError())
	}
	return pipeline, nil
}

func newProbeShader(device *sdl.GPUDevice, code []byte, stage sdl.GPUShaderStage, name string) (*sdl.GPUShader, error) {
	if len(code) < 20 || len(code)%4 != 0 {
		return nil, fmt.Errorf("sdl3 gpu: invalid embedded %s SPIR-V length: %d bytes", name, len(code))
	}
	// Vulkan consumes SPIR-V as aligned words. Embedded bytes have no
	// alignment guarantee, so copy them into word-aligned storage.
	words := make([]uint32, len(code)/4)
	aligned := (*byte)(unsafe.Pointer(&words[0]))
	copy(unsafe.Slice(aligned, len(code)), code)
	info := sdl.GPUShaderCreateInfo{
		CodeSize: uint64(len(code)),
		Code:     aligned,
		Format:   sdl.GPUShaderFormatSPIRV,
		Stage:    stage,
	}
	info.SetEntryPoint("main")
	shader := sdl.CreateGPUShader(device, &info)
	if shader == nil {
		return nil, gpuFailure("create rounded "+name+" SPIR-V shader", sdl.GetError())
	}
	return shader, nil
}
