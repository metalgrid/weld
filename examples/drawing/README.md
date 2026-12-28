# Harbor Signal

A desktop field note from a fictional coastal observatory. The **Tide height**
chart shows seven hourly readings in meters, with the latest reading marked
at noon. **Buoy to bulletin** shows how a valid reading gets published and an
invalid one goes to resampling. All readings are illustrative, not tide
predictions. The example uses no network, data files, or external fonts.

From the repository root, with the [Weld runtime prerequisites](../../docs/runtime.md#requirements)
and a checkout that includes the public `ui.Path` drawing API:

```sh
go run ./examples/drawing
# Select the SDL renderer without probing the GPU:
go run ./examples/drawing -backend renderer
```

Resize the window to see the two panels move from side by side to stacked.
The chart rescales its axes and the flow diagram recomputes its node and arrow
positions. Chart tick density changes in shorter panels so labels stay
legible. Very small windows show an enlargement hint when there is room for it.

## Drawing with public APIs

- [`chart.go`](chart.go) builds a cubic tide trace and a separate closed area
  from the same readings. The latest point uses circles and an even-odd halo.
- [`flow.go`](flow.go) combines a closed decision diamond, quadratic node
  corners, line and polyline arrows, and a curved branch. Some strokes use
  rounded caps and joins; the diamond uses a bevel join.
- [`main.go`](main.go) measures labels with `LayoutContext.MeasureText` using
  the [embedded Go faces](../../docs/fonts.md#names-and-migration). Each panel
  records in its own clipped child `PaintContext`, with coordinates relative
  to that panel. `Layout` records the window-coordinate frame so measurement
  and drawing errors can be returned before `Paint` appends any commands.

Start with a zero-value `ui.Path`, call its builders on the pointer, and submit
it with `FillPath` or `DrawPath`. Arc angles are in radians: zero points along
the positive X axis, and positive sweeps turn clockwise. `Close` closes the
current contour; the chart fills its closed area but only strokes the open trace.

`go test ./examples/drawing` checks reflow, label bounds, and measurement-error
handling headlessly. It does not open a window or validate native rendering.
