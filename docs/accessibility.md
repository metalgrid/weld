# Linux accessibility

Set `weld.Options.AccessibilityName` to opt in each window to AT-SPI in a
[Weld application](runtime.md). Use keyed `weld.Options` literals.

```go
options := weld.Options{
    Title:             "Preferences",
    Width:             640,
    Height:            480,
    AccessibilityName: "Example Settings",
}
```

An empty name disables Weld's accessibility bridge for that window. Weld does
not collect its bounds, publish its controls, or accept accessibility actions
for it. If no window opts in, Weld does not connect to the accessibility bus.
File pickers, tray items and notifications can still use the session bus.

**Window titles are not private.** On Wayland, GTK window decorations can
register a separate application with AT-SPI and expose window titles, even
when Weld's bridge is off. Do not put sensitive data in a title.

A nonempty name must use valid UTF-8 without NUL and contain at most 4096 bytes.
Weld rejects an invalid name before it opens the window. After it builds and
attaches the tree, Weld tries to register on Linux (excluding Android). If registration is unavailable or the platform is unsupported, Weld
reports it on stderr and continues without accessibility. It does not retry
registration.

## Application scope

A `RunApp` session opens at most one AT-SPI application. The first successfully
committed opted-in window pins its application name for the session, even if
registration fails. Later opted-in windows must use that same name; unnamed
windows remain excluded from the published application tree and do not reserve
or conflict with the name. Closing the last opted-in window does not disconnect
the application or cause a later window to reconnect.

Weld publishes one application containing the current window subtrees. Each opted-in window has a lifetime-scoped identity, so identical
local control IDs in different windows do not collide. Closing or replacing a
window retires its subtree and rejects queued or stale actions without closing
siblings. A successful `Window.SetRoot` retires the previous tree, including
its pending actions and object paths. Query the new tree for fresh references,
even for controls that kept their local ID. Other windows keep their paths.
Application shutdown publishes an empty tree and closes the transport
asynchronously; transport close errors are reported on stderr rather than
returned by `RunApp`. Bus loss after registration is not retried. In standalone
`Run`, accessibility errors during the run and transport teardown are returned
by `Run`. Application panics still propagate after cleanup in either entry
point.

While the application transport is active, it accepts at most 4096 opted-in
windows; later opted-in window creation fails. Each local accessibility tree,
including its synthetic window root, is limited to 4096 nodes. Local accessible
IDs are at most 256 bytes; application publication adds a lifetime prefix. Names
(including window titles) are at most 4096 bytes. IDs and names must be valid
UTF-8 without NUL. Exceeding a tree limit fails the window operation rather than
truncating the tree.

## Available controls

The bridge exposes queryable windows with visible, painted buttons, checkboxes,
switches, text fields, password fields, and explicitly named labels and tables.
Bounds are clipped, window-relative logical pixels from presented frames only. Hidden,
minimized, or otherwise zero-sized windows have no presented bounds. Geometry
changes discard the old frame until a new frame is presented.

The shared UI thread handles focus and activation requests after posted
callbacks. It checks visibility, enablement, permissions, the current frame,
and the window lifetime. Activation follows the normal keyboard
handler (Enter for buttons and Space for checkboxes and switches); it does not
synthesize a click or move focus. This is not a full screen-reader integration:
there are no accessibility events, text/value interfaces, screen coordinates,
hit testing, or scrolling, and other controls are not exposed.

## Exposed data

With accessibility enabled, Weld shares application and window names, window
titles, accessible labels, control identities, bounds, and state with clients on
the local accessibility bus. Do not put secrets in titles, labels, or IDs.
Built-in editors use only names explicitly assigned with `SetAccessibleName`;
text and password values, placeholder text, preedit, and masked display text are not shared.

Labels are omitted by default. Call `label.SetAccessibleName("Result: 42")` to
expose a visible, painted label as a noninteractive leaf. Weld does not use the
displayed text as a fallback, and `SetText` does not update the accessible name.
Update the name explicitly when the result changes, or set it to an empty string
to omit the label again. Clients can query the updated name after publication.
Labels cannot receive accessibility focus or actions and do not have a checked
state. Updates are published after processing or presentation; Weld does not
send change notifications or announce updates as a live region.

A table with an explicit, nonempty accessible name appears as a single object.
Its name stays the same as selection changes. The description reports
`No selection`, `Selected row 3`, or `Selected row 3, column 2` using one-based
positions. Weld does not expose row or cell contents, headers, or editor text,
nor does it expose row or cell objects. Clients can focus an enabled table,
but cannot activate it, change selection, sort, resize columns, or edit cells
through AT-SPI. Weld does not send selection change notifications.

## Custom controls

Custom controls can implement `ui.AccessibilityProvider` to report live metadata
for a supported role without mutating UI state. Use `ui.InputChildrenProvider`
on composites to register those controls and report their current visibility,
and call `PaintContext.ReportAccessibilityBounds` with the control's local
rectangle while painting it through the current clip. Keep IDs stable, unique,
and nonempty. Providers should report only the permissions the element supports,
expose disabled state through normal UI state metadata, and handle targeted
Enter or Space if they advertise activation. Custom editors and labels must use
an explicit, non-sensitive name, never one derived from their contents or ID.
Custom `ui.RoleLabel` metadata must have a nonempty name and must not advertise
focus, activation, or checked state. Return zero metadata to omit a custom label.
