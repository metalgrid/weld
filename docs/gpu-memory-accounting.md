# Vulkan memory accounting on Linux/amd64

This opt-in test measures the Weld SDL GPU presentation path, not Prism, GTK4,
or a resource budget. It runs one window in a fresh child and checks the Linux
startup thread ID before initializing SDL. It requires real Vulkan hardware
(no SDL renderer or software Vulkan fallback), SDL 3.4+, SDL_ttf, Wayland,
readable `/proc/self/smaps_rollup`, and DRM fdinfo memory counters. The parent
imposes a 20-second deadline on the native run. Keep the raw verbose log:
only a successful test with `WELD_GPU_RESIDENCY_VALIDATED` completed all
stages and teardown.

## Run in private Weston

Use a private headless Weston instance with a renderer that supports the
client's Vulkan swapchain and a shell that allows window resizing. Do not use
a kiosk/fullscreen shell, attach to the native desktop, or enable other
workloads while sampling. The compositor's renderer is distinct from Weld's
strict hardware Vulkan device. In addition to `WELD_GPU_RESIDENCY=1`, opt in to
an explicit socket by setting `WELD_GPU_RESIDENCY_SOCKET` to the same custom
basename as `WAYLAND_DISPLAY`, inside the absolute `XDG_RUNTIME_DIR` you set
for private Weston. Conventional `wayland-*` names, paths, symlinks, and an
inherited `WAYLAND_SOCKET` (even if empty) are refused. This guards against
accidental use of the desktop; the caller must still verify that the named
socket belongs to the intended private compositor. The test child uses
nonexistent private session, system and accessibility bus addresses.

Example from the repository root (Bash, Weston 16, scale 1, all artifacts under
one private directory):

```bash
(
  set -euo pipefail
  out=$(mktemp -d)
  export XDG_RUNTIME_DIR="$out/xdg"
  install -d -m 700 "$XDG_RUNTIME_DIR"
  unset DISPLAY WAYLAND_DISPLAY WAYLAND_SOCKET
  export DBUS_SESSION_BUS_ADDRESS="unix:path=$out/absent-session"
  export DBUS_SYSTEM_BUS_ADDRESS="unix:path=$out/absent-system"
  export AT_SPI_BUS_ADDRESS="unix:path=$out/absent-atspi"
  weston --no-config --backend=headless --renderer=gl \
    --socket=weld-residency --width=1920 --height=1200 --scale=1 --idle-time=0 \
    --log="$out/weston.log" &
  weston_pid=$!
  trap 'kill "$weston_pid" 2>/dev/null || true; wait "$weston_pid" 2>/dev/null || true' EXIT
  export WAYLAND_DISPLAY=weld-residency SDL_VIDEODRIVER=wayland SDL_VIDEO_DRIVER=wayland
  for _ in {1..100}; do
    [[ -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]] && break
    sleep 0.05
  done
  [[ -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]]
  printf 'Raw logs: %s\n' "$out"
  for size in 480x240 960x684 1440x1050; do
    WELD_GPU_RESIDENCY=1 WELD_GPU_RESIDENCY_SOCKET=weld-residency WELD_GPU_RESIDENCY_SIZE="$size" \
      go test -count=1 -v -timeout=40s ./internal/sdl3 -run '^TestGPUResidency$' \
      | tee "$out/$size.log"
  done
  WELD_GPU_TEST=1 go test -count=1 -v -timeout=90s ./internal/sdl3 \
    -run '^TestGPU(Platform|Session)$' | tee "$out/pixels-and-lifetime.log"
)
```

`WELD_GPU_RESIDENCY_SIZE` is a requested **logical** size (default `960x684`).
Compare the recorded `drawable=WxH`, not the requested size. Repeat sizes in
alternating orders for comparisons and keep revision, kernel, Go, SDL,
SDL_ttf, GPU, Vulkan driver, compositor renderer, scale and refresh rate with
every run. Reconfigure the private compositor if two requested sizes produce
the same drawable. Unrequested tests skip. A missing socket or hardware,
missing or unusable counters during active phases, or a resize that does not
actually change the drawable fails; none counts as a zero or a pass.

The proc parser and startup/socket guard tests need no compositor or GPU:

```sh
go test -count=1 ./internal/sdl3 -run '^TestSDL3$' \
  -ginkgo.focus='GPU residency proc snapshots'
go test -count=1 ./internal/sdl3 \
  -run '^TestGPU(OffscreenInheritedChildEnvironment|ResidencyRejectsNonStartupThread|ResidencyWaylandGuard)$'
go test -c -o /tmp/weld-sdl3.test ./internal/sdl3
```

## Stages and counters

| Stage | What the child has done before sampling |
| --- | --- |
| `process-before-device` | No SDL session or GPU device yet. The Go test and native libraries may already be loaded. |
| `sdl-video-only` | Opened SDL/Wayland, with no Vulkan device. This is the baseline for attributing new DRM clients to startup. |
| `device-only` | Taken an extra lease on the production Vulkan device, before creating a window. An unobservable device-only client is reported as a gap. |
| `claimed-empty` | Opened a real GPU window and claimed the swapchain, but made no Weld presentation. Weld's source target starts at 1×1. |
| `first-clear` | Presented a clear-only frame at the actual drawable size. |
| `text-heavy` | Presented five frames of the same 48 short labels, with four logical font sizes in a compact block that also fits the smallest resized window. The fixture checks that the GPU path uploaded text vertices. |
| `resize-down` / `resize-up` | Requested half the original logical dimensions and then restored them. Presented the same text on each and checked the actual drawable, old source release and atlas identity. |
| `idle` | Waited 500 ms with no redraw request or event pumping after resize-up. This is GPU resource retention, not an event-loop or idle CPU test. |
| `window-released` | Closed the only window and its presenter but held the device open with the observation lease. |
| `device-released` | Dropped that final lease and verified device/ABI teardown. |
| `shutdown` | Closed the SDL/Wayland session and verified that SDL video shut down. |

- **Process:** `/proc/self/smaps_rollup` PSS and private clean/dirty are in
  Linux `kB` (1024 bytes; printed as `KiB`). `process_private_KiB` is clean plus
  dirty; private hugetlb is shown separately, or `unknown` if not exposed.
- **DRM:** `/proc/self/fdinfo` rows are per `(driver, PCI device if present,
  client ID, region)`. Duplicate descriptors are listed with that client,
  never summed; conflicting duplicate readings fail the sample. Total,
  resident and shared are separate fields with their kernel units (bare
  values are bytes). The legacy `drm-memory` key aliases resident, not
  total. A missing field is `unknown`, not `0`; `drm_clients=0` means no
  client is visible, not that GPU memory has been measured as zero. From
  `claimed-empty` through `idle`, the complete set of observed client IDs
  must stay unchanged, even if a newcomer has complete counters. All clients
  on the attributed PCI device, including preexisting or zero clients, must
  expose total/resident/shared for the same regions at every active sample.
- **Attribution:** Clients first seen after `sdl-video-only` must identify a
  single driver and PCI device. At claim, exactly one of those clients must
  report nonzero memory. If the `device-only` sample already identified a
  candidate, it must be the same one. Only that candidate can qualify the text
  phase, with positive total and resident bytes for a region; activity on a
  preexisting client cannot substitute, and nonzero memory on a second new
  client makes attribution ambiguous. Other observed rows remain in the raw
  log but are not added to the candidate's rows. This strict fixture can
  refuse multi-device or multi-client setups. It does not resolve a Vulkan
  handle to a DRM file or prove ownership of every buffer on the candidate;
  it uses startup ordering and stable membership to identify a candidate.
  The report does not aggregate across clients or regions: shared objects
  can appear in more than one client and placements can vary by driver.

Counters are point samples from the **child only**, not simultaneous snapshots
of the system. Separate them from compositor memory and from GPU-wide memory.
Do not add DRM residency to process RSS or PSS, especially on integrated
GPUs. The field definitions are in the kernel's
[DRM client usage stats](https://docs.kernel.org/gpu/drm-usage-stats.html).
No percentile or frame-rate conclusion follows from eight calls reporting
`FrameResult.Presented`. Skipped attempts and compositor frame counts are not
measured. `draw_wall` includes event pumping, retries and fence wait; it is
not GPU execution time or the time to display a compositor frame.
The companion `TestGPUPlatform` and `TestGPUSession` proofs test source pixels
and shared-device/presenter lifetimes separately; screenshots would allocate
readback resources and are deliberately absent from the memory run.

## Resource estimates, not residency

- **Weld source target:** one RGBA8 target, `width × height × 4` bytes of
  nominal texel payload (`target_payload_B`); a resize creates the new target
  before releasing the old one. The samples are after the resize draw, not
  at the transient allocation peak. Shared backing, driver padding and
  tiling are not measured by this formula.
- **Swapchain:** `swapchain_one_image_estimate_B` is the nominal payload of
  one four-byte texel image at the observed drawable, or `unknown` for an
  unhandled format. Multiply by image count only when separately known.
  SDL's default bound of two frames in flight is **not** the image count;
  Weld normally waits its presentation fence each draw and prefers mailbox
  in shared sessions when supported. Neither fact proves how many images
  the compositor/WSI keeps or whether they were resident. For example,
  three tight images at 1440×1050 would total 18,144,000 bytes, a scenario,
  not an observed allocation.
- **SDL_ttf atlas:** SDL_ttf `release-3.2.2` creates 1024² BGRA8 atlas textures
  on demand (`src/SDL_gpu_textengine.c`); one default page is 4,194,304
  nominal bytes. Texture page count and SDL_ttf's glyph staging/storage
  are unknown. Retained text objects or labels are not pages. Leave atlas
  settings unchanged when collecting this baseline.
- **Buffers:** the current maximum of 24,576 vertices at 32 bytes each
  requests 786,432 bytes for the vertex buffer and another 786,432 bytes
  for its upload transfer. `last_frame_vertex_payload_B` is bytes of
  vertices recorded on the last draw, not a second allocation or the
  driver footprint. Counters do not include a screenshot download buffer;
  the test checks that none was allocated. SDL_ttf's internal uploads and
  any staging or cycling copies in SDL/Vulkan are not individually visible.
- **Allocator policy and unknown bytes:** SDL `release-3.4.22`
  (`src/gpu/vulkan/SDL_gpu_vulkan.c`) uses 16 MiB blocks for non-dedicated
  memory requirements up to 2 MiB and 64 MiB increments for larger ones.
  This is a plausible contributor to step changes; Vulkan requirements
  need not equal the tight payload size. Driver allocation/pool or cache
  retention, pipeline/command backing, image metadata, compositor imports,
  and delayed retirement can all contribute. The fixture does not map GEM
  objects or allocation blocks to resources. Differences that are not
  explained by the nominal payloads remain unattributed; do not subtract
  those payloads from resident bytes and call the remainder a Weld leak.
