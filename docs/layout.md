# Layout and sizing

Public layout is composed in Go with `ui` containers and constraints. Give
widgets typed constructor defaults or attach a [file theme](../README.md#file-themes)
and use ordinary `Layout`. When calling a widget's `LayoutResolved`, pass a
complete typed style for that call. Neither path turns public containers into
CSS layout containers.

The measured baseline below records executable observations of the original
public placement behavior. The proposed sizing contract and private placement
prototype are not a public CSS sizing API.

## Coordinates and measurement

`ui.Point`, `ui.Size`, and `ui.Rect` use logical UI units. `Layout` measures and
places elements; `Paint` records paint commands with translated logical
coordinates and clip rectangles. `HandleEvent` uses the recorded child
rectangles and translates pointer coordinates into child-local coordinates.

`ui.Coordinates` maps between a logical viewport and a physical pixel output.
Intersect clips in logical coordinates before using `PixelClip` to round outward
for rendering. Convert physical pointer positions back with `ToLogical` before
hit testing. Pixel coverage after rounding does not enlarge the logical hit
region.

## Measured baseline (historical evidence)

The focused specs in `ui/sizing_baseline_test.go` establish these observations:

- **Constraints.** `Size.Constrain` clamps each axis with
  `min(max(size, min), max)`. It does not validate that `Min <= Max` or reject
  negative, infinite, or NaN values. With minimum width 20 and maximum width
  10, the returned width is 10; the maximum wins because it is applied last.
- **Zero and tiny viewports.** A zero `Constraints.Max` clamps the returned
  container size to zero while the child still receives a zero maximum. The
  constraint-ignoring probe returns a 20x30 size in both the zero-maximum and
  5x1 cases, so the recorded child rectangles retain 20x30 dimensions. These
  are observations of that probe, not evidence that real elements ignore their
  constraints. With a real element that honors its constraints, overflow may be
  clipped during painting instead of shrinking every child rectangle.
- **Insets.** Each `Spaced` wrapper subtracts its own margin and padding from
  the child constraints, clamps those constraints at zero, and adds them back
  to the returned outer size. With two nested wrappers, each inset is applied
  once per wrapper, not repeatedly to the leaf. The final outer size is still
  constrained by the original parent constraints.
- **Painting and clipping.** `PaintContext` intersects nested clips in absolute
  coordinates. Disjoint rectangles produce a clip with zero width and height;
  the baseline checks emptiness rather than the origin of that empty rectangle.
  Paint commands retain their command rectangles; clipping controls rendering,
  not the stored rectangle.
- **Layout and hit agreement.** For an overflowing row using the
  constraint-ignoring probe, the paint clip and the container hit bounds use
  the constrained size, while the recorded child rectangle remains larger.
  Pointer routing rejects points outside the container and accepts points
  inside the recorded child rectangle. The right and bottom edges are
  exclusive, matching `Rect.Contains`.

## Proposed CSS sizing contract

The proposed implementation follows CSS border-box sizing rather than treating
the current content-plus-insets result as a complete CSS model.

For a specified CSS width or height, the border box includes padding and
borders but excludes margin. Outward shadows do not add to the CSS border box;
they remain visual overflow unless the layout contract explicitly reserves
space for them. Intrinsic sizing still measures content before applying the
specified border-box size. Constraints bound the final border box after margin
is accounted for, so a parent cannot be made larger than its hard bounds by a
child's intrinsic content.

### Explicit zero versus auto

An explicit `width: 0`, `height: 0`, `min-width: 0`, or `max-width: 0` is a real
value and must not be confused with an omitted declaration. It can produce a
zero border-box dimension even when content has a nonzero intrinsic size.

`auto` is a separate value. For example, an auto width participates in intrinsic
measurement or available-space distribution according to the layout policy; it
does not mean numeric zero. The current `Constraints` structure has only `Min`
and `Max` sizes, so it does not yet represent `auto`. The sizing implementation
must introduce that distinction explicitly rather than overloading zero.

### Parent bounds and overflow

The parent supplies hard min/max constraints. Children may report intrinsic
sizes larger than those bounds, but final layout must respect the parent bounds
and define overflow behavior. Retained rectangles from the constraint-ignoring
probe and paint-time clipping are observations of the current approach, not a
decision to freeze every overflow defect.

Clipping and hit testing must use the same final logical geometry. A point in a
clipped-away region must not activate a child merely because its unconstrained
rectangle contains that point. Empty and zero-sized rectangles contain no
points.

### Flex and alignment

Rows and columns currently provide simple sequential placement. The proposed
CSS work must define flex policy separately from intrinsic measurement: flex
factors, gaps, available-space distribution, shrinking, alignment, and stack
placement need explicit rules and tests. The existing `Grid` and `Container`
behavior should not be assumed to provide full CSS Flexbox semantics.

### DPI conversion

Layout remains in logical coordinates. At the platform boundary, one consistent
scale converts logical rectangles and points to physical pixels for clipping,
text rendering, input, and accessibility. The conversion must define rounding
for fractional sizes and origins and must be reapplied after display-scale
changes. Hit testing must convert the incoming physical pointer coordinate back
to the same logical coordinate space used by layout.

## Private styled placement

The package-private `newStyledContainer` opts a row, column, or stack into
placement with sizing records from `sizingFromStyle`. It does not parse CSS or
attach a file theme. `NewRow`, `NewColumn`, `NewStack`, `Grid`, `Element`, and
`Constraints` are unchanged. No production widget is opted in here.

- A leaf must implement `IntrinsicSize(*ui.LayoutContext) (ui.Size, error)`.
  Return finite, nonnegative, unconstrained **content** size, without padding,
  border, or margin, and do not mutate layout, paint, or event state. The
  context carries the text measurer. There is no
  fallback to `Layout` for children that do not implement this method.
- Natural row and column size sums child outer sizes and gaps on the main
  axis and takes the largest outer size on the cross axis. A stack takes the
  largest child outer size independently in each axis, without gaps. The
  container applies CSS sizing and its own insets, then applies the parent's
  hard bounds to its outer size, including margin.
- Rows and columns use one flex line in child order. A stack sizes each child
  independently at its bounded natural size: `justify-content` aligns it
  horizontally (as a singleton), `align-items` aligns it vertically, and
  `stretch` affects only auto/unset heights. Stack gaps and flex factors are
  ignored. Omitted alignment and overflow start at the start edge.
- Final leaf `Layout` runs once even for an empty allocation, with equal
  minimum and maximum constraints on the allocated content size. A returned
  size cannot change that allocation. A nested styled container supplies its
  own sizing record and reuses its pass's intrinsic measurements for final
  placement; it receives content space with its insets already accounted for.
  This measures each leaf once per pass without a persistent measurement cache.
- Placement rectangles are published only after all final layouts succeed.
  An error leaves the styled tree with no paint or event routes from that
  attempt or a prior one. This does not roll back widget state changed by a
  final `Layout` that already ran.
- Children paint and receive pointer hits only within their allocated content
  intersected with the container's content. Nested placement inherits ancestor
  clipping through traversal. Hit edges are half-open; empty intersections
  neither paint nor hit. Pointer events delivered through a styled container
  use container-local logical coordinates and are translated to the child's
  content origin. Stacks pick the last painted eligible child, with no
  fallthrough on an unhandled hit. A caller that sends directly to a descendant
  instead of routing through the tree bypasses ancestor hit testing.
- As a prototype limit, an outward shadow that would expand past the hard
  clip is omitted because shadow commands expand their clip at render time.
  Placement does not paint box decorations itself. There is no wrapping,
  width-dependent intrinsic measurement, CSS baseline alignment, or styled
  Grid. Use distinct element instances in the tree and perform layout, paint,
  and input on the usual UI thread.
