# Native virtual-widget measurement (#196)

Linux/amd64 only. From the repository root, with SDL3 and SDL_ttf installed:

```sh
WELD_VIRTUAL_MEASURE=1 WELD_VIRTUAL_MEASURE_MODE=dummy \
  go test -count=1 -v -timeout=4m ./testdata/virtualmeasure -run '^TestVirtualMeasure$'
```

Dummy mode requires SDL's dummy video driver and software renderer; it does
not use the desktop. To measure strict Vulkan instead, use a **separate private
Wayland compositor** with supported hardware. Explicitly supply its canonical
mode-0700 runtime directory and non-default socket basename (not `wayland-*`).
Do not use the invoking session's runtime directory or a socket symlink:

```sh
WELD_VIRTUAL_MEASURE=1 WELD_VIRTUAL_MEASURE_MODE=wayland \
  WELD_VIRTUAL_MEASURE_WAYLAND_DIR=/absolute/private/runtime \
  WELD_VIRTUAL_MEASURE_WAYLAND_SOCKET=weld-measure \
  go test -count=1 -v -timeout=4m ./testdata/virtualmeasure -run '^TestVirtualMeasure$'
```

There is no backend fallback. Each of list/table × 100,000/1,000,000 rows runs
serially in a fresh child on its SDL startup thread, with a 45s child deadline
and a completion marker. Child environments omit inherited display, Wayland
FD, SDL/Vulkan tuning and bus settings. Bus addresses point to nonexistent
socket paths. The harness doesn't start a compositor, application runtime,
or accessibility bridge. `LD_LIBRARY_PATH`, `GOMAXPROCS`, `GOGC` and
`GOMEMLIMIT` are forwarded if set. Keep the Wayland window visible, untouched,
and at the requested size throughout the run.

## Workload and report

Each child opens one SDL platform and uses the same fixed 480×240 logical
viewport. Its model generates stable decimal IDs and short cell labels on
request, with no row population or index table. The table has three columns.
Every sample runs real widget layout with SDL text services, widget paint, and
native `DrawFrame` with capture disabled. The checks require an actual present
and inspect the submitted paint commands for the requested first visible row;
this is not a pixel readback.

- **`cold`:** one sample including widget construction and its first frame,
  after SDL startup and before any widget warmup.
- **`small_scroll`:** 24 one-row advances using `ScrollTo`, not input-device or
  event-router latency.
- **`far_jump`:** 24 `ScrollTo` operations, alternating between near the end
  and one quarter of the model, with distinct targets away from the end clamp.
- **Wall time:** nearest-rank p50/p95 and max from the operation through a
  successful present, including layout, paint and any retries. `native_draw`
  isolates time inside `DrawFrame`, summed over attempts in each sample. A
  skipped draw retries the same commands, pumping native events between
  attempts; skips are reported separately. These are CPU-side wall times, not
  GPU completion or scanout. Compare like backends, not dummy versus Wayland.
- **Go allocation and retention:** whole-child allocated bytes/object deltas
  (`TotalAlloc`, `Mallocs`) across each phase, including harness and synthetic
  string-generation overhead. The retained values are `HeapAlloc` after a
  forced GC with the widget and platform still live; the signed delta is from
  the post-SDL, pre-widget snapshot. Forced GCs are outside the timed samples.
  These values are not RSS, native allocations, GPU memory, or a leak test.
- **Bounded work:** each phase reports total and per-frame peak calls to all
  four model methods and the largest paint command count. The test rejects
  any frame exceeding the same viewport-derived call budget at either row
  count (64 `RowCount`, 128 `RowID`, 64 `IndexOf`, 128 `CellText` per column).
  The budget allows repeated calls and overscan but never scales with model
  size or jump distance. There are no timing or memory pass thresholds.

Record the raw verbose output along with the revision, backend, and (for
Wayland) the compositor, adapter, scale and refresh rate. Compare unprofiled
runs under comparable conditions; don't use the race detector for timing.
