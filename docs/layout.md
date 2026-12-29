# Layout and sizing

Public layout is composed in Go with `ui` containers and constraints. Give
widgets typed constructor defaults or attach a [file theme](styling.md#file-themes)
and use ordinary `Layout`. When calling a widget's `LayoutResolved`, pass a
complete typed style for that call. Neither path turns public containers into
CSS layout containers.

The measured baseline below records executable observations of the original
public placement behavior. The proposed sizing contract and private placement
prototype are not a public CSS sizing API.

## Wrapped display text

Use a paragraph when the parent can supply a width. Keep a Label for single-line captions.

```go
summary := widget.NewParagraph("summary", "Tide report\nLow water at dawn.", style)
summary.SetLineGap(3)
summary.SetMaxLines(4)
```

Layout takes the available width and reports the wrapped height within the
parent constraints. Each line uses the greater of the measured “Mg” height
and its tallest run. The gap adds logical pixels between lines only.
An explicit CSS height or parent limit clips the last visible line.
A positive line cap adds an ellipsis only when another line exists.
If the ellipsis cannot fit, that last line stays blank. Zero removes the cap.
Negative limits and negative or nonfinite gaps fail layout.

CRLF counts as one break. CR, LF, NEL, U+2028 and U+2029 also break lines.
Blank lines and trailing breaks count. Soft wrapping prefers whitespace
except nonbreaking spaces. It omits breakable spaces at the wrap.
Long words split at extended grapheme boundaries. A single overwide cluster
stays intact under the clip. Invalid bytes, NUL and clusters over 256 bytes
use a replacement glyph for display. This is not a full Unicode line-break
algorithm. Use left-to-right text and a face with the necessary glyphs.
There is no bidirectional reordering or font fallback. The renderer shapes
each run separately, so ligatures and kerning can change at run boundaries.

Each measurement and paint run fits the 256-byte GPU limit. The usual
frame limits still apply across all visible text. Use a bounded height for
long descriptions. Paint reuses the last successful layout, including
after a failed update. A new layout measures again because font metrics
and drawable scale can change. Call SetText on the UI thread, for example
inside Window.Post. The next layout uses the new content.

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

## Scrollable viewports

Use a `widget.ScrollView` for one document. The view owns the offsets.
The default direction is vertical.

```go
document := ui.NewColumn("document", heading, form, notes)
view := widget.NewScrollView("viewport", document, widget.DefaultStyle())
view.SetAxes(widget.ScrollBoth)
```

Use `widget.ScrollHorizontal`, `widget.ScrollVertical`, or `widget.ScrollBoth`.
Zero disables scrolling. Disabling an axis clears its offset.
Read `view.Offset()` in logical units. Use `view.SetOffset(ui.Point{Y: 120})`
after layout. Weld clamps each coordinate to the last measured range.
Use `view.ScrollIntoView(rect)` with document coordinates. An oversized
target aligns with the start of the viewport. Invalid or empty targets
have no effect. Use `Window.Post` for changes from another goroutine.

The viewport fills the available space unless CSS limits its size.
Tight parent constraints take priority. On an unbounded axis, set a CSS
size to constrain a nested view. Otherwise it fits the document.
`IntrinsicSize` returns zero without measuring the document. Give the
viewport an allocation in a styled parent. Scrollable children should return
their natural size on an unbounded axis, not the maximum constraint.

A [scrollbar](styling.md#scroll-views) takes space only on overflow.
A gutter can cause overflow on the other axis. Weld can call a custom
child's `Layout` more than once. Do not send notifications from layout.
Copy the parent layout context before replacing `Children` in custom
containers. This preserves the sizing pass across nested viewports.
Use keyed literals for `ui.LayoutContext` and `ui.PaintCommand`. Both
now contain private fields. A viewport clips its document, including
outward shadows. Its own shadow can extend beyond its border.

Tab visits an overflowing viewport before its children. The window reveals
a newly focused descendant from the inside out. It does not undo later
manual scrolling. Offscreen children stay eligible for focus. Inactive
panels do not. Custom parents need their own positioning logic to reveal
a specific descendant. Weld can reveal the whole custom parent instead.

- Wheel input goes to the child first. A view at its limit lets the parent
  try the event. A horizontal-only view also accepts vertical wheel input.
- Drag a thumb or click the track to move one page. A changed track or
  ancestor scroll position cancels the drag.
- Use unmodified arrows for steps. Page Up, Page Down, Home and End use the
  vertical axis, or the horizontal axis in a horizontal-only view.
  Focused controls and their shortcuts take priority over ancestor scrolling.
  The nearest view that can move handles the key before window shortcuts.

The view clips paint but does not virtualize document layout or drawing.

## Virtual lists and tables

Use `widget.NewVirtualList` or `widget.NewVirtualTable` for large collections.
Both return a `*widget.VirtualView`. The view owns vertical scrolling.
Give it a bounded area instead of wrapping it in another scroll view.

The application owns the data. Implement `widget.RowModel` with fast lookups
in both directions. For example, a generated collection needs no row array:

```go
type records int

func (m records) RowCount() int { return int(m) }
func (m records) RowID(i int) ui.ID { return ui.ID(strconv.Itoa(i)) }
func (m records) IndexOf(id ui.ID) (int, bool) {
    i, err := strconv.Atoi(string(id))
    return i, err == nil && i >= 0 && i < int(m) && m.RowID(i) == id
}
func (m records) CellText(i, column int) string {
    if column == 0 {
        return fmt.Sprintf("Record %d", i)
    }
    return "Available"
}
```

```go
view := widget.NewVirtualTable("results", []string{"Name", "Status"},
    records(1_000_000), widget.DefaultStyle(), func(id ui.ID) {
        log.Printf("Selected %s", id)
    })
```

This example uses immutable record numbers. For sortable data, use a stable
record key, not the current index. Keep a reverse index in the model.
IDs must be unique and nonempty. Weld checks visited IDs, not the whole model.
Do not block, change the view or change the model inside a lookup.

- The list reads column zero. The table reads every column of each visible row.
  Its equal-width columns have a fixed header. Each row uses the same font
  metrics and padding. The view requests no offscreen cell text.
- Supply single-line UTF-8 captions without NUL. The view fits text with an
  ellipsis and limits each run to 256 bytes at a rune boundary. Existing GPU
  frame limits still apply to the visible cells.
- Call `Select(id)` for a silent selection change. Use `Select("")` to clear it.
  `ScrollTo(id)` aligns the row to the top when space permits.
  Check the returned errors. Read the current ID with `Selected()`.
- Use the UI thread for changes. For example, update your model in a
  `Window.Post` callback. Call `Refresh()` before the callback returns.
  Keep the model stable until the next update. Correct invalid mappings
  before retrying a failed refresh.
- Refresh preserves the selected ID and the top visible ID when possible.
  A missing selection clears. A missing anchor uses the old index, clamped
  to the remaining range. Refresh cancels an active press or thumb drag.
- Tab focuses the view. Up and Down select rows and wrap. Home and End select
  the first and last rows. Enter calls the selection callback for the current
  ID. Page Up and Page Down scroll without changing selection.
- Rows have no individual widget IDs or AT-SPI action targets. A recycled
  position cannot acquire a previous row's accessibility action. These views
  do not yet expose row selection to assistive technology.

Use the existing `NewList` and `NewDataTable` for small in-memory collections.

## Interactive tables

Use `widget.NewTable` for two-axis scrolling, sortable headers, column resizing,
selection and optional inline editing. See the [data browser](../examples/databrowser).
The existing `DataTable` is display-only. The simple virtual table keeps
equal-width columns.

```go
columns := []widget.TableColumn{
    {ID: "item", Title: "Item", Width: 240, Sortable: true},
    {ID: "quantity", Title: "Quantity", Editable: true},
}
var table *widget.Table
table = widget.NewTable("stock", columns, model, widget.DefaultStyle(), widget.TableOptions{
    AccessibilityName: "Stock",
    OnSort: func(column ui.ID, descending bool) {
        model.sortBy(column, descending)
        if err := table.Refresh(); err != nil {
            log.Printf("Cannot refresh stock: %v", err)
        }
    },
    Commit: func(cell widget.TableCell, text string) error {
        return model.update(cell.Row, cell.Column, text)
    },
})
```

The application supplies the model and its sort and update functions.
Columns use stable, unique, nonempty IDs. Their original order determines
the column indices for `RowModel.CellText`. Widths use logical pixels.
The default width is 144, with a default minimum of 48.
Drag a header divider to resize. Use `ColumnWidth` and `SetColumnWidth`
to save and restore widths. Only user changes call `OnResize`.

Click a sortable heading to request ascending order. Click it again to
reverse the request. The application must sort and call `Refresh`.
Refresh tracks the selection and top visible record by row ID.
Keep `RowEnabled` fast and free of side effects. A nil callback enables all rows.
Refresh after changing which rows the application enables.

Click a cell to select it. Arrows move between cells, skipping disabled rows.
Home and End move to the first and last enabled rows. Page Up and Page Down
move by a page. Shift+Space selects the whole row. The `OnSelect` callback
receives a `TableCell` with an empty column ID for a whole row.
Use `Select` for a silent selection change, `Selected` to read it, and
`ScrollTo` to move without changing selection. A zero `TableCell` clears selection.

Enter or F2 opens an editable cell when the application supplies `Commit`.
The editor uses the table's keyboard focus. Request table focus for edits
that start with `BeginEdit`. Enter submits the draft after composition ends.
Validate before changing data. Return an error to keep the draft open.
The view shows a short version of the error. Do not include private data.
On success, Weld refreshes the model. An external refresh, selection change,
Escape, blur or disable cancels the draft. Applications can also call
`CommitEdit` and `CancelEdit`. The table rejects a changed original value.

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
  Placement does not paint box decorations itself. There is no flex line wrapping,
  width-dependent intrinsic measurement, CSS baseline alignment, or styled
  Grid. Use distinct element instances in the tree and perform layout, paint,
  and input on the usual UI thread.
