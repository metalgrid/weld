# T04: SDL3 Vulkan offscreen proof

This private Linux/amd64 probe does not select or replace the demo's renderer.
It requires SDL 3.4+, a Vulkan-capable SDL video driver, and Vulkan hardware.
It creates no window or swapchain. SDL is asked explicitly for Vulkan, SPIR-V,
and hardware acceleration; there is no software or renderer fallback.

From the repository root:

```sh
gpu_dir=$(mktemp -d)
WELD_GPU_TEST=1 WELD_GPU_PNG="$gpu_dir/weld-rounded.png" \
  go test -v ./internal/sdl3 -run '^TestGPUOffscreen$' -count=1 -timeout=40s
```

`WELD_GPU_PNG` is optional and saves the real readback only after the pixel
checks pass. Use a fresh, unique destination in a directory you control.
The file is created exclusively with mode 0600; existing files and symlinks
are refused. Unrequested runs skip the hardware test. With `WELD_GPU_TEST=1`,
unsupported platforms fail with a Go test diagnostic (or a Go build diagnostic
if the SDL binding does not build). Native SDL failures include SDL error
details when available. Use a Vulkan-capable video session (Wayland was used
below), not `SDL_VIDEODRIVER=dummy`. The hardware test runs in a child test
process, on its locked main OS thread, with a 20-second parent deadline for
native initialization, work and teardown.

The vertex stage draws one full-target triangle; the fragment stage leaves clear
pixels outside a rounded 40×24 control. Each of two submissions creates a 64×48
RGBA8 target, records a draw and download, acquires a fence, waits, then copies
mapped bytes into Go memory before unmapping. The test checks byte-for-byte
repeatability and every pixel against independent CPU geometry. Regenerate or
validate the embedded binaries using [shaders/README.md](shaders/README.md).

## Adapter and failure checks

The pinned binding supplies the render API and GPU types. The private dynamic
adapter adds only six missing calls (create-with-properties, cancel, download,
submit-with-fence, wait, release fence) from the same SDL shared library.
To check the C signatures and layouts against the installed headers and the Go
layouts against the same expectations:

```sh
cc -std=c11 -Wall -Wextra -Werror $(pkg-config --cflags sdl3) \
  -fsyntax-only internal/sdl3/testdata/gpu/abi.c
go test ./internal/sdl3 -run '^TestGPUReadbackABI$' -count=1
```

The regular SDL test suite injects native-stage failures and checks reverse
cleanup order, cancellation only before submission, and no mapping after a
failed fence wait. A failed wait leaves the pixels unverified; the probe does
not map or validate them. The probe treats a native failure as terminal and
tears its device down; `VK_ERROR_DEVICE_LOST` is identified in the diagnostic.
Actual hardware loss was not induced, and there is no device recreation logic.
An opt-in `SDL_VIDEODRIVER=dummy` run was also checked: it failed at Vulkan
device creation, with `SDL_HINT_GPU_DRIVER vulkan unsupported!`. The same
failure was reproduced with `VK_DRIVER_FILES` restricted to a local Lavapipe
ICD: `vulkaninfo --summary` enumerated only `PHYSICAL_DEVICE_TYPE_CPU`,
`llvmpipe (LLVM 21.1.8, 256 bits)`, Mesa 26.2.8. A local C control using
`SDL_CreateGPUDevice(SDL_GPU_SHADERFORMAT_SPIRV, false, "vulkan")` opened that
same software device with the default hardware restriction disabled. To repeat
the negative check, set `VK_DRIVER_FILES` to an available software-only manifest and use the same
uncached hardware command above; it must fail at Vulkan device creation.

## Captured hardware evidence

2026-12-25, Linux 7.3.10-arch1-1 x86_64, Go 1.27.5, SDL 3.4.22:

- SDL selected `video="wayland"`, `backend="vulkan"`, physical device
  `Intel(R) Iris(R) Xe Graphics (RPL-P)`, driver `Intel open-source Mesa driver`,
  version `26.3.3`, info `Mesa 26.3.3-arch1.1`.
- `vulkaninfo --summary` independently reported the same device and driver,
  `PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU`, `DRIVER_ID_INTEL_OPEN_SOURCE_MESA`,
  vendor `0x8086`, device `0xa7a0`, Vulkan API `1.4.363`.
- `lspci -nnk -s 00:02.0` reported Intel Raptor Lake-P Iris Xe `[8086:a7a0]`
  with kernel driver `i915`. `/dev/dri/by-path/pci-0000:00:02.0-render` pointed
  to `renderD128`.
- The 3,072 pixels matched exactly: 920 fill and 2,152 clear. Both submissions
  had raw RGBA8 SHA-256
  `78538b0ba41f0d0f70a78b87ec2cfeaf8a8346c1643254e30bc3b802a7eeda8d`.
- [Captured PNG](testdata/gpu/rounded-intel-iris-xe.png) SHA-256:
  `92f4a87da282e16cff1c4047ee9d1fa8f961d74d83ea4316a67d404471f4c1ee`.

![64 by 48 pixel GPU readback of a cyan rounded control on a dark background](testdata/gpu/rounded-intel-iris-xe.png)

This proves offscreen draw and readback on the recorded device and driver,
not swapchain behavior, recovery, rendering performance, or general driver
compatibility.

## T07b: ordered offscreen rectangle paint

`newGPURectRenderer(abi, device, width, height)` borrows the initialized
hardware Vulkan device and creates one pipeline, RGBA8 target, and download
buffer. Use `render([]ui.PaintCommand)` and `close()` serially on the owning
thread, before tearing down the device. The supervised test uses the same
locked-main-thread device setup as T04. The target size is fixed per renderer.

Each frame clears to transparent black and draws `ui.PaintRect` and
`ui.PaintRoundedRect` in list order at 1×. The scissor includes only pixel
centers in the half-open intersection of the command bounds, `RenderClip`,
and the target. An empty intersection does not draw. Rounded corners use
unclipped geometry, clamp the radius to half the shorter side, and use a
hard pixel-center mask (no antialiasing). Unsupported paint types and invalid
geometry are rejected before acquiring a command buffer. The fragment uniform
block packs bounds, straight RGBA, and radius/padding into three std140
`vec4`s at set 3, binding 0. See the [offline shader commands](shaders/README.md).

The shader emits straight RGBA, and fixed-function source-over accumulates
premultiplied RGBA in the target. The synchronous readback returns a fresh
Go-owned `*image.RGBA` after fence wait and copy, before the next submission
can reuse the buffers. A native frame failure closes the renderer; its owner
must tear down the device rather than retry. No window swapchain, text, other
paint types, HiDPI scaling, or recovery is implemented. The SDL renderer is
unchanged. This is a correctness slice, not a performance result.

Run both supervised hardware tests (no PNG is needed for the rectangle test):

```sh
WELD_GPU_TEST=1 go test -v ./internal/sdl3 \
  -run '^TestGPUOffscreen(Rects)?$' -count=1 -timeout=40s
```

The rectangle child checks all pixels in four 37×23 frames on one renderer:
ordered translucent overlaps, reversed overlap order, changed geometry, and
an empty frame. The test includes solid fills, rounded corners, and fractional
and empty clips, and checks that later frames do not modify earlier readbacks.
On 2026-12-25, SDL 3.4.22 on Wayland/Vulkan with the Intel Iris Xe and Mesa
26.3.3 driver listed above validated all 3,404 pixels with zero channel delta
against the CPU reference (`WELD_GPU_RECT_VALIDATED`). The existing T04 test
also passed with its original pixel counts and hash.
