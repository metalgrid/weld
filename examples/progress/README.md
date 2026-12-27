# Retained progress

Run `go run ./examples/progress` from the repository root. Start the
simulated export with **Ctrl+R**. Press **Esc** to cancel. Use **Switch
palette** during an export to check that the same bar keeps its value.
Run with `-fail` to simulate failure halfway through. No files are exported.

The worker reports 1,000 frame completions in bursts. Each operation has
one pending callback at most. The callback applies the latest report to
the existing `ProgressState` and status label on the window thread.

If the queue fills, later reports replace intermediate progress. The
worker retries the final result until the window accepts it or the run
ends. Canceling a run invalidates its queued work. Restarting creates a
new operation. After the window closes, the example cancels the worker
and waits for it to exit.

All worker coordination stays in this example. The widgets use public
Weld APIs and the CSS files in [theme](theme).
