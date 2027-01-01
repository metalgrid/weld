# SDL3 GPU backend

For strict Vulkan process and DRM memory snapshots across startup, drawing,
resize and teardown, see [GPU memory accounting](../../docs/gpu-memory-accounting.md).

## Run the legacy demo

`cmd/demo` still defaults to the SDL renderer. `--backend renderer` makes
that choice explicit. `--backend gpu` requires Linux/amd64, a Wayland session,
SDL 3.4+ with SDL_ttf, and a hardware Vulkan device. `--backend auto` tries GPU
at startup and reports the reason on stderr if it falls back to the SDL
renderer. Explicit GPU mode refuses to start if its requirements are not met.
Neither mode switches backends after startup; unsupported GPU draws fail
rather than being omitted or drawn by the SDL renderer.

```sh
out=$(mktemp -d)
SDL_VIDEODRIVER=wayland go run ./cmd/demo --backend gpu --smoke-test
for theme in light dark; do
  for tab in buttons collections inputs typography dropdowns gallery; do
    SDL_VIDEODRIVER=wayland go run ./cmd/demo --backend gpu --theme "$theme" \
      --tab "$tab" --screenshot "$out/$theme-$tab.png"
  done
done
SDL_VIDEODRIVER=dummy go run ./cmd/demo --smoke-test
SDL_VIDEODRIVER=dummy go run ./cmd/demo --backend auto --smoke-test
# Expected to fail:
SDL_VIDEODRIVER=dummy go run ./cmd/demo --backend gpu --smoke-test
```

The GPU path lays out in logical window units and draws at the current
physical drawable size. `--width` and `--height` request the initial window
size, not the PNG dimensions; Wayland can configure a different size. The
demo pumps SDL events on the startup thread. It skips hidden, minimized, and
zero-size windows and retries skipped frames. A screenshot or each smoke step
requires a presented frame, with a five-second retry budget per frame; this
budget does not interrupt an SDL call blocked inside the driver. Screenshots
contain the rendered source before compositor processing, not compositor output
or display scanout.

GPU paint supports clipped solid and rounded rectangles, two-stop gradients,
layered outward shadows, [paths](../../docs/drawing.md), [RGBA images](../../docs/images.md), and embedded Go Regular, Go Mono, and Font Awesome
Free Solid icon text. Both backends support [registered fonts](../../docs/fonts.md).
[Nine-slice skins](../../docs/images.md#nine-slice-skins) share one cached image across cells.
GPU paint does not support legacy file-based `PaintNineTile` commands. See T07d and T07m below for text budgets and effect limits.

On 2026-12-25 the legacy demo smoke test passed on Wayland/Vulkan with SDL
3.4.22 and SDL_ttf 3.2.2 (Hyprland, Intel Iris Xe, Mesa 26.3.3), including a
frame with the resized Go Mono preview. The six tabs in both themes produced
12 distinct 1407×1677 source PNGs. The dummy driver passed renderer and auto
smoke, and refused explicit GPU mode. These runs do not establish renderer
pixel parity or compositor output.

## T04: SDL3 Vulkan offscreen proof

This private Linux/amd64 probe is independent of demo backend selection.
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
adapter fills gaps in that binding from the same SDL shared library:
create-with-properties, cancel, download, submit-with-fence, fence wait and
release, blit, and GPU idle wait.
To check the C signatures and layouts against the installed headers and the Go
layouts against the same expectations:

```sh
cc -std=c11 -Wall -Wextra -Werror $(pkg-config --cflags sdl3) \
  -fsyntax-only internal/sdl3/testdata/gpu/abi.c
go test ./internal/sdl3 -run '^TestGPU(Readback|Blit)ABI$' -count=1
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
the unclipped box. The GPU aligns the box to the cells selected by the
pixel-center rule. It clamps the radius to half the shorter side before
and after alignment. This keeps the arc tangent to each sharp straight edge.
Both backends sample curved boundaries on a 16×16 grid per target pixel.
The SDL renderer computes one corner on the CPU and reflects its coverage.
It draws partial pixels and solid spans in one mesh per layer. The radius
limit bounds the reusable mesh independently of window size. Neither backend
supersamples the whole window. Unsupported paint types and invalid geometry
fail before command buffer acquisition. The fragment uniform block packs
bounds, straight RGBA, shape data and the far gradient stop into four std140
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

## T07c: offscreen SDL_ttf GPU atlas proof

The private Linux/amd64 proof creates an SDL_ttf GPU text engine on the same
hardware-only Vulkan device used by T04 and T07b. It loads the embedded Go
Regular (20 pt) and Prism's Font Awesome Free Solid (18 pt) from pinned memory
streams. Each frame clears a reusable RGBA8 target to transparent black, draws
tinted text at integer pixel origins with half-open integer scissors, and
returns a fresh Go-owned image through the existing fenced download. The
pipeline samples alpha with linear filtering and blends source-over into
premultiplied RGBA. SDL_ttf supplies positions with Y up relative to the text
origin; the proof maps them into the Y-down target without changing the UVs
fed to the sampler.

The pinned binding (`8523da70a041`) exposes the required SDL_ttf calls directly;
there is no extra dynamic adapter. The installed SDL_ttf 3.2.2 header and the
Go binding agree on the 56-byte, 8-byte-aligned `TTF_GPUAtlasDrawSequence`:
atlas, XY, UV, vertex count, indices, index count, image type and next are at
bytes 0, 8, 16, 24, 32, 40, 44 and 48. Points are two floats and indices/counts
are signed 32-bit. Check the C signatures, member types and layouts against the
headers and the Go layouts against the same expectations:

```sh
cc -std=c11 -Wall -Wextra -Werror $(pkg-config --cflags sdl3 sdl3-ttf) \
  -fsyntax-only internal/sdl3/testdata/gpu/atlas_abi.c
go test ./internal/sdl3 -run '^TestGPUAtlasABI$' -count=1
```

The SDL_ttf getter returns the current text's engine data, not a caller-owned
allocation. The sequence, XY/UV and index arrays are borrowed from the text's
GPU representation; an update or destruction can invalidate them. The proof
copies geometry immediately and never frees those arrays or releases the
atlas texture itself. It keeps all texts unchanged and alive through the
render/readback fence so glyph slots remain held. Texts are destroyed before
the engine, the engine before the device, and fonts before closing and
unpinning their streams. After a native frame failure the renderer closes
and its owner tears down the device; there is no retry.

Only `TTF_IMAGE_ALPHA` is supported; color, SDF and unknown kinds fail closed.
Native traversal is capped at 32 nodes per run, with pointer, count, index
and coordinate checks, and at 6,144 expanded triangle vertices per frame.
This is a fixed-size 1× proof for at most 16 short single-line UTF-8 runs
(256 bytes each). Empty or whitespace-only runs and empty clips do not draw.
This standalone fixture does not exercise production routing, mixed paint,
wrapped layout, HiDPI, swapchain presentation or recovery. It leaves texts
uncached and does not force allocation across multiple atlas pages.
The mixed and responsive production paths are described below.

Run all three proofs through the existing guarded main-thread child and
20-second deadline. The atlas test does not write a PNG.

```sh
WELD_GPU_TEST=1 go test -v ./internal/sdl3 \
  -run '^TestGPUOffscreen(Rects|Atlas)?$' -count=1 -timeout=40s
```

The atlas child compares every pixel against independent
`TTF_RenderText_Blended` CPU rasterization, positioned, clipped and blended
on the CPU without using atlas geometry. Ink bounds and clear pixels must
match exactly; ink channels allow up to two RGBA8 steps for sampling and
fixed-function blend rounding. The fixture verifies both font runs, partial
glyph clipping and a fully disjoint clip. It checks that later frames cannot
change earlier Go readbacks, that replay matches the first frame bit-for-bit,
and that closing returns SDL_ttf's initialization count to its starting value.

### Captured atlas evidence

2026-12-25, SDL 3.4.22 and SDL_ttf 3.2.2 on Wayland/Vulkan with the Intel Iris
Xe and Mesa 26.3.3 driver listed above: all 36,864 pixels across four 128×72
frames passed (`WELD_GPU_ATLAS_VALIDATED`).

| Frame | Reference ink pixels | Max channel delta | Render + readback | Raw RGBA8 SHA-256 |
| --- | ---: | ---: | ---: | --- |
| First text and search icon | 802 | 1 | 13.925 ms | `514ae8f135ab07aac92a6c2da7121cb2743a2dbb21a3a9a91507196811b63925` |
| Changed, clipped text and check icon | 382 | 1 | 3.138 ms | `b0f31dc6cd1f2a72554420d692a3d0cd73777d5640a57b87f63dc3ad42317923` |
| Clear only | 0 | 0 | 2.214 ms | `1c0273095382988333e2f2b5ae487cea460737ed9be65cbad9c5de537f95bf75` |
| Replay of first | 802 | 1 | 0.923 ms | Same as first |

The times are single-run wall-clock observations including text creation,
uploads, fence wait, readback and frame text destruction, not benchmarks.
`TTF_GetTextSize` on GPU-engine texts matched `TTF_GetStringSize` exactly:
`Weld Agj` at 81×24 and the search icon U+F002 at 19×20. T04 and T07b also
passed unchanged; a separate opt-in run under Go's race detector passed all
three proofs.

## T07d: shared mixed paint and offscreen proof

The responsive GPU `Platform` and the fixed-size offscreen proof share mixed
paint preparation, pipelines and text caching. The offscreen constructor
`newGPUPaintRenderer(abi, device, width, height)` borrows the hardware Vulkan
device on its owning thread and owns a fixed RGBA8 target and download buffer.
Both paths preflight the entire list, even clipped-out commands, before
preparing SDL_ttf texts or acquiring a paint command buffer. Supported operations:

- `PaintRect` and `PaintRoundedRect`, with the T07b coverage rules.
  The 1× path rejects radii outside `[0, 64]` before clamping to the box.
- `PaintGradient` and `PaintShadow`, using the same shape pipeline (see T07m).
- `PaintImage`, using a separate premultiplied pipeline and per-window texture cache.
  The shader clamps samples to the source region. Preflight checks the visible
  working set before resize. A texture allocation refusal does not establish
  device loss. A reported Vulkan device loss still invalidates the session.
- `PaintPath` with an immutable snapshot. The CPU flattens curves and expands strokes before resizing the target.
  The renderer groups directed edges by eight-row bands and uploads one storage buffer before the paint pass.
  The fragment shader evaluates nonzero or even-odd winding and applies premultiplied color once.
  Each window allocates its pipeline on first use. Storage and transfer buffers grow to powers of two, up to 16 MiB each.
  Those sizes are requested payloads, not driver residency. The previous submission fence protects reuse.
- `PaintText` with `FontPath == ""` or `"go-regular"` (embedded Go Regular),
  `"go-mono"` (embedded Go Mono), or `"prism-icons"` (embedded Font Awesome
  Free Solid), or a registered window font name. Icons use `PaintText` with an
  icon glyph, not a separate paint type. The allowed size is 6–512 physical
  pixels inclusive, checked after vertical drawable scaling and before
  rounding. For example, 100 logical units at 4× uses a 400 px native font.
  No face or size is substituted.
  `Rect.X/Y` are integer pixel origins; `Rect.Width/Height` do not clip glyphs.

Fonts are keyed by face and effective size, rounded to the nearest 1/64 px
at SDL_ttf's default 72 DPI. The cache holds up to 16 face/size pairs and
reserves all visible frame keys before creating any text. Eviction happens
between text batches and discards the atlas engine before closing a font, so a
reused native font pointer cannot hit the evicted font's glyph entries.
`measureText` uses the same cache and size key and returns SDL_ttf string
width and height in physical pixels without creating an atlas text. It can
populate or evict cached fonts and is not allowed during paint.

Mixed paint accepts up to 1,024 text commands per frame, including hidden ones,
and 16 distinct face/size pairs among drawable text commands. Each run is limited
to 256 UTF-8 bytes with no NUL or line breaks. Only alpha atlas images are
supported, with up to 32 sequence nodes per run and 24,576 expanded text vertices
per mixed frame. The standalone atlas proof retains its 16-run and 6,144-vertex
limits. Both pipelines respect `RenderClip` and the target at half-open pixel
centers. Empty or whitespace-only text, transparent text, empty scissors, and
runs for which SDL_ttf successfully returns no ink do not draw.

Mixed paint reuses CPU vertex storage and one fixed GPU upload buffer and one
fixed GPU vertex buffer (768 KiB each). All expanded text vertices are staged
together in one upload when there is text geometry; there is no vertex upload
without it. SDL_ttf manages its own glyph texture uploads. Paint clears once
and draws in list order in one render pass. Adjacent text draws with contiguous
vertex ranges coalesce only when their atlas texture and scissor match. A visible
shape or effect draw breaks the batch; no textures or scissors are sorted. The
offscreen proof clears to transparent black and downloads once, returning a
fresh Go-owned image of premultiplied RGBA8 pixels. Preflight validation errors
do not close the renderer; a native preparation or frame failure is terminal
and requires device teardown.

### Retained GPU text

Mixed paint retains immutable `TTF_Text` objects per atlas engine, keyed by the
live font handle (face and effective size) and exact UTF-8 bytes. The LRU is
bounded by 1,024 entries, 64 KiB of key text, and 49,152 expanded vertices worth
of retained geometry (8,192 glyph quads). These are accounting limits, not a
bound on native memory or atlas texture bytes, and do not replace the per-frame
limits above. Entries already used in a frame cannot be evicted during it. A
text that cannot fit without evicting one of those entries is frame-local. Both
kinds keep their glyph slots alive through GPU completion on a successful frame;
frame-local texts are then destroyed. Retained texts are destroyed before their
engine on close or font eviction, before any native font handle can be recycled.
A target-only resize keeps the cache; a new effective font size uses a different
key.

No borrowed draw sequences or expanded vertex data are cached. For each draw,
the renderer uses the current origin, tint, clip and viewport. It rebuilds and
uploads the frame's vertices even when every ink-bearing run is a cache hit.

```sh
WELD_GPU_TEST=1 go test -v ./internal/sdl3 \
  -run '^TestGPUOffscreen(Rects|Atlas|Paint)?$' -count=1 -timeout=40s
```

The supervised mixed child tests a translucent rectangle–text–rounded rectangle
overlap, two icon runs, fractional partial clips, a fully disjoint clip, reversed
order, a clear frame, and byte-identical replay without aliasing earlier readbacks.
The CPU reference uses independent corner-circle masks and standalone SDL_ttf
rasterization, followed by ordered source-over compositing into RGBA8. Clear
pixels and the coverage footprint must match exactly. Covered channels allow
one RGBA8 step per contributing blend, plus one per atlas layer for sampling;
the test verifies that reversal changes pixels in the triple overlap by more
than the combined forward and reverse tolerance.

2026-12-25, SDL 3.4.22 and SDL_ttf 3.2.2 on Wayland/Vulkan with the Intel Iris Xe
and Mesa 26.3.3 driver listed above: 32,768 pixels across four 128×64 frames
passed (`WELD_GPU_PAINT_VALIDATED`), with maximum channel delta 1 and 344
order-sensitive triple-overlap pixels. All three standalone hardware proofs
also passed. The current mixed proof additionally checks sized text and icons
against CPU rasters and native metrics, including a 512 px Go Mono clock. It
exercises cache pressure and eviction and checks repeated-font commands and
the vertex budget. This offscreen test exercises shared production paint code
without driving the demo or a window. It does not guarantee multipage coverage
or establish performance or broader driver compatibility.

## T07f: Wayland/Vulkan presentation

On Linux/amd64, `newGPUPresenter(abi, device, window, sourceWidth, sourceHeight, session)`
claims a Wayland window on its locked SDL main thread. The window need not be
resizable. The caller owns SDL, the hardware Vulkan device and the window; it
pumps window events, uses `present(commands, screenshot)` serially, and calls
`close()` before destroying its window or device. The presenter releases its paint resources and then the
window claim. The child destroys the window, destroys the device, quits SDL and
closes the adapter. The GPU `Platform` uses this same presenter in responsive
mode and borrows SDL_ttf from the session. The fixed-size test path passes a nil
session and owns a separate SDL_ttf reference.

`present` interprets the T07d mixed list at 1× and keeps the fixed constructor
source size; the blit can stretch it on resize. `presentResponsive` instead
queries the current logical window size and drawable pixel extent on each call.
It skips minimized and zero-size windows. It uses independent X/Y scales for
rectangle geometry, maps explicit clips outward to whole pixels within the
drawable, rounds text origins to the nearest integer pixel (ties away from zero),
and rasterizes fonts at the vertically scaled size. Rounded corners stay
circular: the logical radius must still be in `[0, 64]`, then it is multiplied
by the smaller axis scale and clamped to half the shorter physical side. A valid
scaled radius can exceed 64 px. The shared preflight uses the intended drawable
extent before allocating a target. A resize replaces only the target and its
optional transfer; a failed replacement leaves the previous frame resources
intact. The pipelines, font cache and retained texts survive resize.

`measureLogicalText` uses the same current viewport query, vertical font scale,
and native size key as responsive paint. It converts native width and height
back to logical units on their respective axes, with no integer rounding. It
requires a usable drawable viewport and does not size or submit a frame. A later
viewport change can invalidate the result; measure again for the new viewport.

Both modes render into an RGBA8 source created for color-target and sampler
usage. The fixed-size proof clears to opaque black; responsive callers can
supply any opaque clear color. After render/copy passes end, the presenter
acquires the swapchain texture, queries the actual format, and blits over the
entire acquired extent with nearest filtering and no flip. Standalone windows
and presenter proofs keep SDL's default SDR/VSYNC swapchain. Shared session
windows use the present-mode policy below. SDL manages resizing in all cases.
If a responsive frame races a resize and the acquired extent differs, the
presenter still fills it with the prepared opaque source and submits, but
reports a skipped frame with no screenshot. The caller pumps events and retries
to re-query and rerasterize at the new extent. Each submission is fenced, even
without a readback, to keep text objects and atlas slots alive until the GPU is
done using them.

Normal presentation allocates no download buffer and records no download. With
`screenshot=true`, the presenter lazily allocates a transfer buffer, records a
source-target download, and returns a fresh Go-owned image only after a
successful submission and fence wait. The swapchain texture is write-only and
is never read or released by the caller. A successful nil acquisition skips the
frame (zero result, no screenshot) and cancels that command buffer. A nonnil
acquisition must be submitted even when its reported metadata is unusable;
submission consumes the buffer even on failure. Input validation and target
sizing precede presentation preparation; their errors do not close the
presenter unless SDL reports device loss. Once preparation starts, any error
in preparation, submission, or readback is terminal and returns no pixels. This includes late atlas vertex-budget errors
from expanding shaped text, even before a GPU command is submitted. On a
submission or fence failure the presenter attempts a GPU idle wait before
destroying texts; a failure to drain is reported and only terminal teardown
remains. Explicit Vulkan device loss is terminal even before preparation. The
unit tests inject preparation, command acquisition, recording, swapchain
acquisition, cancellation, submission and wait failures and check cleanup order.

Run the presentation test and all four previous proofs, uncached, in a real
Wayland session with hardware Vulkan:

```sh
SDL_VIDEODRIVER=wayland WELD_GPU_TEST=1 go test -v ./internal/sdl3 \
  -run '^(TestGPUOffscreen(Rects|Atlas|Paint)?|TestGPUPresent)$' -count=1 -timeout=40s
```

The presentation test uses the same guarded main-thread child and 20-second
parent deadline. It checks both modes with no unrequested readback, and verifies
that a resize changes the acquired extent without modifying earlier screenshots.
The fixed path compares its 128×64 source snapshots to independent CPU geometry
and SDL_ttf rasterization. The responsive path validates every pixel at the true
initial and resized drawable extents, including a clipped solid rectangle, a
rounded rectangle, and variable-size regular text and an icon. The reference
opens separate CPU fonts at the independently calculated physical sizes and
checks the presenter's logical metrics against native SDL_ttf metrics. Shapes,
coverage and clear pixels must match exactly; covered text channels allow two
RGBA8 steps for sampling and blend rounding. The test also injects a stale size
query while acquiring, blitting, and submitting to the real swapchain. It
checks that measurement still uses the live viewport and that retry restores
the validated native-size source. A compositor can constrain or deny resize requests: the test requires a changed
pixel extent, not the exact logical size requested. Targeted tests separately
exercise 1.25× and 1.5× scaling and unequal axes.

On 2026-12-25, SDL 3.4.22 and SDL_ttf 3.2.2 on Wayland/Vulkan (Hyprland, Intel
Iris Xe, Mesa 26.3.3) submitted responsive frames at logical **844×1006** →
drawable **1407×1677** and logical **835×1002** → drawable **1392×1670**. Both
acquired textures were `SDL_GPU_TEXTUREFORMAT_B8G8R8A8_UNORM` (12); all source
pixels matched exactly and regular/icon metrics matched before and after the
resize (`WELD_GPU_PRESENT_VALIDATED`). All four offscreen hardware proofs also
passed. This verifies native-size source rendering and SDL submission, not
compositor output, display scanout, frame pacing, color accuracy, performance,
or device recovery.

## Native window style

Renderer and Vulkan windows use the same style settings: frameless omits
native decoration, fixed-size disables user resizing, and initial fullscreen
uses desktop fullscreen rather than an exclusive display mode. `BackendAuto`
retains these options on renderer fallback. Windows with size bounds start
hidden and set the limits in logical client units before being shown. For
Vulkan this occurs before the presenter claims the swapchain. With no style
settings, windows are shown, decorated and resizable as before.

Fullscreen requests do not wait for compositor confirmation. SDL enter/leave
events prompt the caller to reread the live window flags and recheck geometry
before drawing. The compositor can deny a fullscreen request; a request's
success alone does not establish a state change.

## GPU devices shared by session windows

A session opens one hardware Vulkan device on demand for GPU windows. Renderer
windows neither create it nor keep it alive. Each GPU window has its own
swapchain, source target, pipelines, and text caches. Each frame waits on its
own fence; window close releases the paint resources before unclaiming the
swapchain. The last
GPU window releases the device and adapter; a later GPU window can open a fresh
one without restarting SDL or the renderer windows.

A terminal failure invalidates every GPU window in the session. The application
must unwind rather than open another window or fall back to the renderer. An
ordinary GPU startup failure still permits `BackendAuto` to use the renderer.

After claiming each shared session window, Weld checks whether its Wayland/Vulkan
swapchain supports MAILBOX and selects it when available, keeping SDR composition.
A blocked VSYNC acquisition can delay work for every window on the shared loop.
If MAILBOX is unsupported, the window keeps the default VSYNC and remains exposed
to those stalls. If SDL advertises MAILBOX but setting it fails, Weld releases
the claim and rolls back GPU startup rather than using a potentially changed
swapchain. The existing backend policy applies: ordinary errors allow
`BackendAuto` to fall back; device loss does not.

MAILBOX allows a newer frame to replace a pending one before refresh. The
compositor may discard superseded frames, so successful submissions do not
count displayed frames. In one Wayland/Vulkan diagnostic run with one busy and
one idle window, the VSYNC baseline recorded 19 driven submissions from 300 posts
and up to about 859 ms spent in a single acquisition. A MAILBOX trial recorded
300 driven submissions for 300 posts with a maximum draw time of about 8.3 ms.
These are application-side measurements, not guarantees of nonblocking
acquisition or end-to-end latency.

In a hardware Vulkan Wayland session, run the supervised two-window proof:

```sh
SDL_VIDEODRIVER=wayland WELD_GPU_TEST=1 go test -v ./internal/sdl3 \
  -run '^TestGPUSession$' -count=1 -timeout=40s
```

The child uses the actual SDL `Session` on its main thread. It compares each
window's distinct label against independent CPU rasterization, including after
resizing one window without resizing its sibling and after either close order.
It also checks reclamation and reopen while a renderer window stays live, a
terminal error while expanding real glyphs past the vertex budget, and mixed
session shutdown. This is a correctness test; it does not measure GPU residency
or compositor output.

## T07h: 1,000 scrolling labels

`TestGPUOffscreenPaint` also renders the unchanged `newScrollWorkload` paint
list at 1920×1080, 1×. It compares all 10,368,000 pixels across offsets 0, 7,
and 19, an unclipped offset-0 control, and a clipped offset-0 replay. The CPU
reference uses separately opened SDL_ttf fonts and standalone CPU rasters,
composites them over opaque black, and applies the independently calculated
intersection `[44, 1833) × [44, 1025)`. Ink coverage, black pixels, and alpha
must match exactly; ink channels allow up to two RGBA8 steps. The unclipped
control must match the clipped render byte-for-byte inside the intersection
and reveal the exact reference count outside it. Replay must match the first
readback byte-for-byte without modifying it.

On 2026-12-25, SDL 3.4.22 and SDL_ttf 3.2.2 on Wayland/Vulkan (Intel Iris Xe,
Mesa 26.3.3) matched all workload pixels exactly. The clips removed 9,973,
10,077, and 10,342 ink pixels at offsets 0, 7, and 19 respectively. Each of the
five frames recorded one atlas draw and one vertex upload (18,000 vertices,
576,000 bytes), plus the background draw and one readback. The empty-frame
fixture recorded no vertex uploads. These counts predate retained text: the
current mixed path can reuse the same label text across offsets but still
uploads frame geometry. The fixture covers one face and size, one atlas
texture, and an offscreen target; it does not exercise multipage atlases,
workload presentation or HiDPI.

### Same-device workload benchmark

From the repository root in a live Wayland session on Linux/amd64 with hardware
Vulkan and SDL3/SDL_ttf installed:

```sh
SDL_VIDEODRIVER=wayland WELD_GPU_WORKLOAD_BENCH=1 go test -v ./internal/sdl3 \
  -run '^TestGPUWorkloadBenchmark$' -count=1 -timeout=150s
```

Look for `WELD_HARDWARE_SCROLL_BENCH_COMPLETED`. The command measures the
current checkout. The historical comparison below predates changes to font
identifiers and text geometry. The baseline did not retain text. The second
build combined retained text and GPU effects. The current build does not
reproduce those snapshots.

The cached SDL `gpu` renderer prepares 1,000 SDL_ttf texts and calls offscreen
`RenderPresent`; direct `SDL_GPU` paints and submits on the same device. Both
wait for GPU idle each frame. Each of five alternating-order repeats uses 120
warmup and 600 timed frames per path, cycling 20 scroll offsets at 1920×1080,
1× RGBA8, with 1,000 labels at 14 px. Separate pre-timing readbacks matched
pixel-for-pixel at offsets 0, 7 and 19 in both captures.

Captured on 2026-12-25: SDL 3.4.22, SDL_ttf 3.2.2, Wayland/Vulkan, Intel Iris Xe
(RPL-P), Mesa 26.3.3, Go 1.27.5 (`nodwarf5`), `GOMAXPROCS=20`. Each cell below is
the median of five repeat results, not a percentile pooled across repeats.
Allocation columns are process-wide Go heap allocations per timed frame.

| Capture | Path | p50 (ms) | p95 (ms) | p99 (ms) | Allocs/frame | Bytes/frame |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Before | Cached SDL | 2.079 | 4.636 | 5.969 | 11,019.00 | 621,539.20 |
| Before | Direct GPU | 4.819 | 7.404 | 8.580 | 18,077.01 | 1,305,341.41 |
| After | Cached SDL | 1.909 | 4.056 | 5.308 | 11,019.00 | 621,537.92 |
| After | Direct GPU | 2.050 | 4.378 | 5.574 | 5,077.01 | 498,299.17 |

Both captures recorded zero explicit application uploads per frame for cached
SDL and one direct vertex upload (18,000 vertices, 576,000 bytes) and one text
draw per frame for direct GPU. Those counts exclude SDL/SDL_ttf internal
transfers, including glyph uploads; Go counters exclude native allocations.
Direct GPU was closer to cached SDL in the later capture, but cached SDL also
got faster between runs; these are revision comparisons, not a cache-only
experiment. Warm timings exclude setup, first draw and readback. This is one
serial offscreen workload on one device, not a window, swapchain, vsync,
compositor, scanout or interactive frame-pacing benchmark.

## Text shaping geometry and IME scope

Both `Platform` backends offer optional `ShapeText` geometry to layout callers.
It uses SDL_ttf with the same font as ordinary measurement, returning logical
bounds for UTF-8 byte clusters and an end caret. GPU uses the current drawable
scale and effective font size. Geometry is limited to one unwrapped LTR line:
printable ASCII, Latin letters, U+0300–U+036F combining marks, private-use
characters (including icons), and U+2022 for password masking. The input limit
is 4,096 UTF-8 bytes on SDL and 256 on GPU. Cluster stops are not grapheme
editing boundaries; this is not bidi, general-script or multiline layout.

When geometry is unavailable, the optional layout API can report
`ui.ErrTextShapeUnsupported` rather than guessing cluster stops. Ordinary
measure and paint paths stay available within each backend's own limits;
this is not a backend switch. Tests cover preedit and forwarding clipped
text-input geometry to SDL, not live IME composition or compositor placement of
a candidate window.

## T07m: gradients and outward shadows

Mixed paint, including the GPU `Platform` backend, uses the rectangle pipeline
for both effects. A two-stop gradient interpolates straight RGBA at pixel
centers from top to bottom or left to right across the original rectangle; a
clip does not move its stops. Its rounded corners use the same coverage as a
solid rounded rectangle. Blending applies source alpha once and accumulates
premultiplied RGBA in paint-list order.

Widgets can paint a rounded base immediately before a gradient with identical
bounds, radius and scissor. Each backend adjusts the base alpha at partially covered
pixels so the pair covers the curved edge once. Separate shapes, different clips
and shadow layers retain their own coverage. This does not change hit bounds,
layout, font rasterization or the original T04 probe.

An outward shadow uses the SDL renderer's nested rounded layers, outermost
first: one spread-and-offset layer at zero blur, or `ceil(blur)+1` layers with
shared alpha at nonzero blur. `RenderClip` expands the element clip before the
renderer intersects it with the target. Responsive paint forms the layers in
logical coordinates before converting their offsets, spread and blur geometry
on each axis; radii use the smaller scale and stay circular. Explicit clips
map outward to whole pixels after shadow expansion. Scaling changes neither
the layer count nor its alpha, and does not bypass logical validation. The
existing `[0, 64]` limits for radius, spread and blur and `[-128, 128]` limit
for each offset still apply. Unsupported payloads fail preflight even when
the command would draw no target pixels.

The opt-in effects comparison runs inside the supervised `TestGPUOffscreenPaint`
child. To run it and the other five hardware proofs under the race detector:

```sh
SDL_VIDEODRIVER=wayland WELD_GPU_TEST=1 go test -race -v ./internal/sdl3 \
  -run '^(TestGPUOffscreen(Rects|Atlas|Paint)?|TestGPUPresent|TestGPUPlatform)$' \
  -count=1 -timeout=90s
```

On 2026-12-25, SDL 3.4.22 and SDL_ttf 3.2.2 on Wayland/Vulkan with Intel Iris
Xe and Mesa 26.3.3 passed all six proofs under the race detector. The effects
child compared 32,768 pixels across four 128×64 frames (forward and reversed
at 1× and 1.6× X / 2× Y). It used CPU corner-circle masks, interpolation and
source-over compositing plus independent SDL_ttf CPU text rasterization. The
coverage footprint matched exactly and the maximum channel delta was one
RGBA8 step. The fixture detects a changed shadow radius and reversed order,
and verifies that the effects between the two text draws break batching.

The effect fixtures compare offscreen readbacks, not compositor output. The
Platform and presenter proofs exercise the shared draw path and swapchain; the
demo also exercises effects in its themed controls. A shadow uses up to 65
draws; these checks do not benchmark shadow throughput or establish parity with
the SDL renderer's tessellated corner edges.
