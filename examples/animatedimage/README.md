# Motion study

Two independent players share one decoded animation. The left controls do not
change the right player. Use Tab to move between controls and Enter to activate
them. Play resumes or restarts, Pause holds, and Stop rewinds. Speed changes
between 1× and 2×; Loop switches between the current pass and infinite looping.
Motion changes the window preference for both players. Reduced motion shows the
first frame until motion is restored; it does not override an explicit pause or
stop. The GIF itself loops indefinitely and uses four unequal delays.

From the repository root, build or run with:

```sh
go build ./examples/animatedimage
go run ./examples/animatedimage -backend renderer
# Optional: start with reduced motion.
go run ./examples/animatedimage -reduced-motion
```

The original, unbranded `assets/orbit.gif` is generated entirely with Go's
standard library. To reproduce it from this directory:

```sh
go run ./generate
```

The generator writes `assets/orbit.gif`. The example uses only public Weld APIs;
Weld schedules playback and selects frames. See [Images](../../docs/images.md)
for formats, limits, and ownership.
