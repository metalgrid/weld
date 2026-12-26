# Native window runtime measurements (Linux/amd64)

For phase-by-phase process and DRM snapshots of a strict Vulkan window, use
[GPU memory accounting](gpu-memory-accounting.md) rather than the runtime targets.

Run from the repository root with the project's SDL3 and SDL_ttf libraries
installed. The test is opt-in. Run the targets sequentially (`-p=1`); don't
run other benchmarks, CPU/heap profiles, tracing or the race detector during
these measurements. `-count=1` disables test-result caching.

Headless SDL dummy video with the **software SDL renderer**:

```sh
WELD_RUNTIME_MEASURE=1 WELD_RUNTIME_MEASURE_MODE=dummy \
  go test -count=1 -p=1 -v -timeout=70s ./internal/window ./cmd/prism -run '^TestRuntimeMeasure$'
```

Real SDL window with the **strict Vulkan GPU backend**, in a working Wayland
session on a supported hardware adapter:

```sh
WELD_RUNTIME_MEASURE=1 WELD_RUNTIME_MEASURE_MODE=wayland \
  go test -count=1 -p=1 -v -timeout=70s ./internal/window ./cmd/prism -run '^TestRuntimeMeasure$'
```

There is no auto fallback. In Wayland mode, leave each window visible and
untouched; don't move, minimize, resize, or focus another window while it runs.
Record the revision, Go/SDL versions, hardware and driver, compositor, scaling,
refresh rate, and relevant environment (e.g. `GOMAXPROCS`, `GOGC`, `GOMEMLIMIT`)
when comparing runs. Dummy is useful for repeatable headless checks, not a
proxy for a compositor or GPU.

Each target runs on the startup OS thread in its own supervised child, with a
60s per-child deadline and a required completion marker. The harness disables
accessibility and points the child's bus addresses to nonexistent sockets.

## Workload

- **Retained window:** a fixed column with a label and a button at 480×240.
  Posts alternate two preexisting strings on the label through the real
  mailbox, triggering layout and paint. This measures the window runtime loop
  behind `weld.Run` through the existing internal `runWindow` entry point; it
  does **not** measure the public entry point, startup, build or teardown. The
  actual public API is exercised separately by the one-window sample and
  runtime/registry proofs.
- **Prism:** the default 960×684 light gallery with its real event loop, theme,
  native routing, text work, and painting. The fixture clears editor focus
  before the first frame so caret deadlines cannot interrupt idle. Establish
  a new baseline before comparing with runs that used a focused editor.
  SDL wakes invalidate it in the same
  way as other wake events. This is not the Prism smoke scenario, a scripted
  user interaction or a screenshot workload.

After an initial nonempty present and first blocking wait, the producer warms
with up to 30 paced invalidations and allows a half-second for settling. Next
come five seconds with **no** producer events and five seconds of scheduled
active invalidations (300 absolute slots at 60 Hz). The producer skips expired
slots instead of catching up in bursts. A slow backend can coalesce many
successfully issued invalidations into one native wake and draw; the report
separates slots, issued requests, observed wakes and wake-driven presents. The
test requires actual native blocking in idle and at least one successful,
nonempty, wake-driven present entirely inside the active interval. The default
run has no frame-rate, GC, allocation, or latency threshold beyond those
workload checks.

## Qualifying a timing baseline

For Prism and the retained window, add `WELD_RUNTIME_QUALIFY=1` to an
**unprofiled** run (leave `WELD_RUNTIME_PROFILE` and
`WELD_RUNTIME_PROFILE_DIR` unset). An empty value or `0` leaves qualification
disabled; any other value besides `1` is rejected. For example:

```sh
WELD_RUNTIME_MEASURE=1 WELD_RUNTIME_MEASURE_MODE=wayland WELD_RUNTIME_QUALIFY=1 \
  go test -count=1 -p=1 -v -timeout=70s ./internal/window ./cmd/prism -run '^TestRuntimeMeasure$'
```

In addition to the default workload checks, qualification requires:

- `idle_status=clean-blocking-idle`: one untimed native wait spans the full
  five-second idle interval with no draws, polls, retry waits, wakes or
  external events during idle.
- All 300 scheduled active slots issue an invalidation, with no missed slots.
  The final invalidation must return before the active deadline. An invalidation
  that returns at or after the deadline still counts as issued but prevents
  qualification.
- At least 285 nonempty wake-driven presents finish inside the active interval
  (95% of the **300 scheduled slots**, not 95% of however many were issued).

Use a successful run with `timing_qualification=passed` and the child completion
marker as a qualified baseline. Failures still report the measured counts and
latencies, but are not qualified. This gate checks that comparable work was
performed; it is not a latency or throughput guarantee, a GPU completion
measurement, or a way to make dummy and Wayland results comparable. Compare
like targets and backends under comparable conditions, retaining the raw logs.

## Profiling the active workload

Profiles are diagnostic follow-ups to timing runs. Use `WELD_RUNTIME_PROFILE=cpu`
**or** `WELD_RUNTIME_PROFILE=alloc` and set `WELD_RUNTIME_PROFILE_DIR` to an
existing, private output directory. Both variables are unset by default. Run
one target and one profile mode per command, with a fresh directory per run;
files are created with owner-only permissions and existing paths are never
overwritten. Keep artifacts only from successful runs with the child completion
marker; failures can leave incomplete output. Profiled runs print
`profile_mode=cpu` or `profile_mode=alloc` with `timing_baseline=not-qualified`.
The child rejects profiling combined with `WELD_RUNTIME_QUALIFY=1`.

For example, profile Prism in dummy mode (use `./internal/window` with the same
`-run` pattern for the retained window, or use `wayland` for the strict GPU
backend):

```sh
cpu_dir=$(mktemp -d)
WELD_RUNTIME_MEASURE=1 WELD_RUNTIME_MEASURE_MODE=dummy \
  WELD_RUNTIME_PROFILE=cpu WELD_RUNTIME_PROFILE_DIR="$cpu_dir" \
  go test -count=1 -v -timeout=70s ./cmd/prism -run '^TestRuntimeMeasure$'
go tool pprof -top "$cpu_dir/active.cpu.pprof"

alloc_dir=$(mktemp -d)
WELD_RUNTIME_MEASURE=1 WELD_RUNTIME_MEASURE_MODE=dummy \
  WELD_RUNTIME_PROFILE=alloc WELD_RUNTIME_PROFILE_DIR="$alloc_dir" \
  go test -count=1 -v -timeout=70s ./cmd/prism -run '^TestRuntimeMeasure$'
go tool pprof -top -sample_index=alloc_space \
  -base "$alloc_dir/active.alloc.before.pprof" "$alloc_dir/active.alloc.after.pprof"
```

- **CPU:** The real measurement child samples the whole Go process just before
  the active-start snapshot through the active-end snapshot. It includes the
  driver's adjacent snapshot work and can miss short-lived activity. It is not
  per-window CPU, wall time, detailed native driver attribution, or GPU time.
- **Go allocation:** Subtract the cumulative pre-active profile from the
  post-active profile with `-base`. Use `-sample_index=alloc_objects` for object
  counts instead of bytes. The child forces two GCs before each snapshot so
  allocation samples, which can lag by up to two collections, can catch up.
  The pre-active profile runs after idle; the post-active profile runs after
  the loop reaches its next untimed wait, before teardown. These collections
  are outside the timed counters but can affect the workload. The delta is
  sampled and process-wide: profiler overhead, background work and active work
  completing during the drain can appear. It is not a retained heap result,
  native allocation profile, or exact interval counter.

## Reading the report

- **Idle status:** `clean-blocking-idle` means a single native untimed wait
  covered the entire five seconds with no draws, polling, retries or events.
  `contaminated` is recorded if the loop did something else; don't compare
  that result to clean idle. `external_events` counts all dequeued non-wake
  SDL events (including events with no Weld mapping), not just user input.
  Event counts are attributed at return from the native call. Waits are
  counted in each phase they overlap; wait wall time and longest wait are
  clipped to that phase. Retry waits are counted separately and excluded from
  untimed wait wall time. Time in SDL's wait call is not a measurement of OS
  thread sleep or a claim that SDL consumed zero CPU.
- **Draws:** these are actual calls to SDL `Platform.DrawFrame`, attributed
  at entry, with `FrameResult.Presented`, skips and errors counted unchanged.
  A zero drawable can suspend the loop without calling the platform, so that
  isn't counted as a submitted draw or skip. A call crossing the phase end
  is an overrun. Active p50/p95 (nearest rank) and max are wall durations of
  successful nonempty native draws completed in the active interval after a
  wake, up to the next present for that wake. These samples include native
  rendering and present/submission work, not the preceding event routing,
  layout and paint-command generation, pacing delay, GPU completion or
  compositor scanout. They are not frame-to-frame or invalidation-to-screen
  latencies. The harness does not add GPU fences or screenshot readbacks.
- **Resources:** elapsed, user/system CPU (`RUSAGE_SELF`), Go allocated
  bytes/objects (`TotalAlloc`/`Mallocs`) and GC counters are whole-process
  deltas, including measurement overhead, not UI-thread-only costs. Go
  snapshots briefly stop the world at boundaries. Resource snapshots bracket
  the nominal windows and may extend slightly past the five-second deadlines
  due to scheduling and sampling. Pause total is the `PauseTotalNs` delta;
  maximum comes from the ring of completed cycles when the interval fits its
  256 entries. A cycle can straddle a boundary, and `0s` with no completed
  cycles is not evidence that the program never pauses. Per-cycle entries
  can sum more than one stop-the-world pause.
- **Retained Go heap:** `HeapAlloc` after a forced GC before idle and after
  active (once the live loop is at an untimed wait). Forced collections are
  outside both measured intervals. This is a whole-process Go heap estimate,
  not RSS, native SDL or GPU memory, or a leak test. Startup, warmup, sample
  sorting and teardown are not part of the timed workloads.

## Timed redraws and cancellation (#146)

Use a private Wayland compositor with a hardware Vulkan device. For the
software renderer, set `WELD_RUNTIME_MEASURE_MODE=dummy` instead.
Leave the profiling and qualification variables unset.

```sh
WELD_RUNTIME_MEASURE=1 WELD_RUNTIME_MEASURE_MODE=wayland \
  go test -count=1 -v -timeout=70s ./internal/window -run '^TestTimingMeasure$'
```

One tile requests eight changes at 79 ms intervals. The other requests five at 137 ms intervals on the same window thread.
Each must change independently in successful `DrawFrame` submissions.
The test checks the submitted commands, not compositor output or scanout.
The last callbacks schedule work for 1.6 and 1.8 seconds after startup.
The scheduler cancels both requests at 1.2 seconds. One blocking wait must span both deadlines.
A separate observer requests closure after one second of blocking idle. The observer never draws.

Require `idle_status=clean-blocking-idle`, `window_idle_through_last_cancelled_deadline=true`
and `WELD_RUNTIME_MEASURE_COMPLETED`. The idle interval must contain no
polls, timed waits or draws. The single close wake belongs to teardown.
These checks verify scheduling and cancellation, not frame-rate targets.

## Multiwindow dispatcher (M11 #175, #176, #178)

The multiwindow dispatcher does not support active profiling or single-window
qualification. Leave `WELD_RUNTIME_PROFILE`, `WELD_RUNTIME_PROFILE_DIR`, and
`WELD_RUNTIME_QUALIFY` unset for this target.

```sh
WELD_RUNTIME_MEASURE=1 WELD_RUNTIME_MEASURE_MODE=dummy \
  go test -count=1 -p=1 -v -timeout=70s ./internal/window -run '^TestMultiwindowMeasure$'
```

For GPU evidence, change the mode to `wayland` and set `XDG_RUNTIME_DIR`
and `WAYLAND_DISPLAY` to a private Weston instance on the target machine.
Keep all windows visible and untouched, and record the compositor/adapter
alongside the raw `-v` output. This mode requires Vulkan; it does not fall
back to the SDL renderer. The dummy mode verifies SDL's software renderer.
The child uses one actual SDL session and dispatcher on the startup OS
thread. It does not configure accessibility or contact real buses.

The fixture opens identical 480×240 retained windows: first one, then two.
The pair must spend one second in a single untimed SDL wait, with no draws
or events. For the next five seconds the producer posts at 60 Hz to the
first window only. The run requires a present after a producer update and
no draw calls on the idle sibling, including during `two-drain-after-active`.
The drain starts at the active-end snapshot and ends at the next settled
baseline, which starts the second clean idle interval. No posts are added
during drain. The run then grows the settled set to four, removes the extra pair,
and closes and reopens the sibling twice. Close requests for the sibling go
through SDL's real event queue; stale handles must reject posts and close
harmlessly. A live set is settled after all its windows have presented and
the dispatcher has spent at least 500 ms in an untimed wait. A settled sample
is contaminated if that wait ends or the live set changes during the proc
reads. Contaminated samples, contaminated idle, and unexpected sibling redraws
fail the run with the observed counts.
There are no frame-rate or draw-latency pass thresholds.

- `native_events` counts all dequeued non-wake SDL events, including the
  test's native close requests and `unmapped_events`. Per-window counts are
  only for events SDL actually mapped to that window. `untimed_wait_entries`
  counts entries during the phase; it is zero when an already in-flight wait
  covers a clean idle interval.
- Draw wall p50/p95 (nearest rank) and max cover completed native `DrawFrame`
  calls, including any skips. Call entries and completions may differ at a
  phase boundary. `inflight_draw_wall` gives the full wall duration of a call
  that was still outstanding at the start of the phase and completed in it.
  A new window also reports its first call duration. These are not GPU
  completion times. Sizes are SDL logical and drawable sizes at the last
  successful present.
- `process_pss` is a whole-child `/proc/self/smaps_rollup` snapshot: at the
  settled counts and idle phases, and near the midpoint of the busy phase.
  It is not a per-window allocation or a leak measurement; later phases
  share process history, including allocator and driver caches. i915 memory
  fields, when available, are reported raw from each `/proc/self/fdinfo`
  entry with its client ID. Multiple descriptors may refer to the same
  client and allocations may be shared. Do not sum those fields across
  descriptors or add them to PSS. An unavailable metric is not zero.

Metric bookkeeping tests (no SDL window):

```sh
go test ./testdata/runtimemeasure
```
