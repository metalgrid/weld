# Draw shapes and paths

Use `ui.PaintContext` to mix shapes with text, images and widgets. All positions and widths use logical units.
The [Harbor Signal example](../examples/drawing/README.md) combines a tide chart with a reporting diagram.

```go
func drawWave(ctx *ui.PaintContext) error {
    stroke := ui.Stroke{
        Width: 3, Cap: ui.CapRound, Join: ui.JoinRound,
        Color: ui.Color{R: 12, G: 111, B: 98, A: 255},
    }
    var wave ui.Path
    wave.MoveTo(ui.Point{X: 8, Y: 40})
    wave.QuadTo(ui.Point{X: 48, Y: 4}, ui.Point{X: 88, Y: 40})
    wave.CubicTo(ui.Point{X: 108, Y: 58}, ui.Point{X: 144, Y: 58}, ui.Point{X: 164, Y: 40})
    return ctx.DrawPath(&wave, stroke)
}
```

For simple shapes, use `DrawLine`, `DrawPolyline`, `DrawCircle`, `FillCircle` or `DrawArc`.
For compound shapes, start with a zero-value `ui.Path`. Use `MoveTo` to start another contour.
`Close` connects the current endpoint back to the start and ends the contour.
`Arc` takes a center, positive radius, start angle and signed sweep. Positive angles run clockwise from the positive X axis.
A sweep must be nonzero and at most one full turn in either direction.
An arc starts a contour or connects the current point to its start with a line.

`DrawPath` and `FillPath` copy the path when you draw. Later builder calls cannot change a submitted command.
Use one builder per path. Do not copy a builder after first use or modify it concurrently.
The context applies its origin and current clip. `Append` replays commands in window coordinates.
Use keyed `ui.PaintCommand` literals. The new `Path` field changes the layout of the struct.

## Stroke and fill

- `ui.Stroke.Width` is the full width. It must be finite and positive.
- `CapButt` stops at the endpoint. `CapRound` adds a semicircle. `CapSquare` extends by half the width.
- `JoinMiter` extends the outer edges. `JoinRound` draws a circular corner. `JoinBevel` cuts the corner short.
- The default miter limit is 4 times the half-width. A longer miter becomes a bevel. Explicit limits must be at least 1.
- `FillPath` closes open contours for filling only. The default `FillNonZero` uses signed winding. Reverse the inner contour to make a hole.
- `FillEvenOdd` alternates inside and outside at each crossing, independent of direction.
- One path blends once at each covered sample, including where stroke segments overlap. Separate commands blend in submission order.

## Errors and limits

Builder methods defer validation until drawing. Invalid arguments return an error without adding a command.
If your widget must report these errors, prepare commands during layout and publish them only after a successful layout.

Each path accepts up to 4,096 verbs and 32,768 flattened samples, including duplicates. The backends check physical geometry before drawing.
They reject excessively complex frames instead of truncating curves. Physical contour coordinates must stay within ±1,048,576 pixels.
One path can emit at most 131,072 contour vertices. A frame allows 1,048,576 contour vertices and a separate 1,048,576 input and flattened point budget.

The backends group edges into eight-row bands. Each band accepts at most 4,096 edges.
A frame accepts at most 1,048,576 band headers and edge records combined.
The work limit is 134,217,728 units per frame. Each scissor pixel counts once. Each pixel in a band's horizontal span also counts once per edge.
A large mostly empty path can cost more than several paths with tight bounds.

The GPU uses a fragment shader for 8×8 sample coverage. The SDL renderer sorts edge crossings and draws small premultiplied tiles.
Neither backend requires another full-window render target for paths. Shader and software rounding can differ at sample boundaries.
