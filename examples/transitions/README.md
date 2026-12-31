# Signal Studio

Run from the repository root:

```sh
go run ./examples/transitions
```

- **Spectrum** morphs its corner radius, text color, and two gradient stops.
  Sweep the pointer in and out before the color settles: the return starts
  from what is on screen, not from either endpoint.
- **Afterglow** changes its solid fill and shadow color. Hold the mouse
  button down, then release or move off and release. Its shadow geometry
  and corner radius stay fixed.
- **Tab** through the controls to see the focus border. **Enter** activates
  the focused button. The button bounds stay the same as the paint changes.
- **Palette** swaps Tide and Ember without replacing the buttons. Press
  **Enter** twice quickly on this control to reverse a palette transition.
- **Motion** toggles reduced motion on the running window. Turn it on during
  a palette change to finish the transition immediately. Subsequent state
  changes snap until you switch back. Use `-reduced-motion` to start that way.

The viewport scrolls when the window is too short to show all the controls.
The [embedded themes](theme) set explicit endpoints and keep the transition
lists in the base selectors, so the same rules apply in both directions.
No timers, image skins, or layout animations are used: the demo only sets
the palette and the window's reduced-motion preference.

Run the headless layout and interaction checks with
`go test ./examples/transitions`. Use the live window to inspect the
intermediate colors, focus border, and reduced-motion snap.
