# Motion Observatory

Run from the repository root:

```sh
go run ./examples/keyframes
```

Hover or Tab to **Signal** for two passes after a short delay; it returns to
normal paint when finished, and an unchanged rule does not restart it. Hover
or focus **Beacon** for a continuous loop. To remove an activation, move the
pointer away and move keyboard focus elsewhere. Holding either specimen also
cancels it; release while still hovered or focused to activate it again. The
specimen bounds and hit areas never animate.

Use **Motion** to cancel playback and enable reduced motion. Switching back
does not replay the cancelled animation: remove the activation and hover or
focus again. Start with `-reduced-motion` to suppress playback initially. Tab
moves focus and Enter toggles Motion; a focus border remains visible.

The scroll viewport follows the actual window constraints, including after
resizing. Try minimizing and restoring the window: playback resumes at elapsed
time rather than replaying hidden frames. Use `-backend renderer` or
`-backend gpu` to select a backend. The example uses only public Weld APIs;
the embedded theme owns the timing, with no application timer.
