# Linux accessibility

Set `weld.Options.AccessibilityName` to opt in to AT-SPI in a [Weld application](runtime.md).

Use keyed `weld.Options` literals; adding `AccessibilityName` changes the
number of fields in an unkeyed literal. To expose a window to local assistive
technology, set a nonempty application name:

```go
options := weld.Options{
    Title:             "Preferences",
    Width:             640,
    Height:            480,
    AccessibilityName: "Example Settings",
}
```

An empty name leaves accessibility off: no bus connection, action handoff,
bounds collection, or snapshot publication. The name must be valid UTF-8
without NUL and at most 4096 bytes; invalid names fail before SDL starts.
After build and successful tree attachment, Weld tries to register with AT-SPI
on Linux (excluding Android). If registration is unavailable or the platform
is unsupported, Weld reports it on stderr and continues without accessibility.
It does not retry registration. Once enabled, snapshot, input, and teardown
errors are returned by `Run`; application panics still propagate after cleanup.

## Available controls

The bridge exposes a queryable window with visible, painted buttons, checkboxes,
switches, text fields, password fields, and explicitly named labels. Bounds
are clipped, window-relative logical pixels from presented frames only.
Focus and activation requests go to
the window thread after posted callbacks, and are checked against the current
visibility, enablement, permissions, and frame. Activation follows the normal
keyboard handler (Enter for buttons and Space for checkboxes and switches); it
does not synthesize a click or move focus. This is not a full screen-reader
integration: there are no accessibility events, text/value interfaces, screen
coordinates, hit testing, or scrolling, and other controls are not exposed.

## Exposed data

Opting in shares the application name, window title, accessible labels,
control identities, bounds, and state with clients on the local accessibility
bus. Do not put secrets in titles, labels, or IDs. Built-in editors use only
names explicitly assigned with `SetAccessibleName`; text and password values,
placeholder text, preedit, and masked display text are not shared.

Labels are omitted by default. Call `label.SetAccessibleName("Result: 42")`
to expose a visible, painted label as a noninteractive leaf. Weld does not
use the displayed text as a fallback, and `SetText` does not update the
accessible name. Update the name explicitly when the result changes, or set
it to an empty string to omit the label again. Clients can query the updated
name after publication; Weld does not send change notifications or announce
updates as a live region. Labels cannot receive accessibility focus or actions
and do not have a checked state.

## Custom controls

Custom controls can implement `ui.AccessibilityProvider` to report live metadata
for a supported role without mutating UI state. Use `ui.InputChildrenProvider` on composites to
register those controls and report their current visibility, and call
`PaintContext.ReportAccessibilityBounds` with the control's local rectangle
while painting it through the current clip. Keep IDs stable, unique, nonempty,
and at most 256 bytes. Accessible names (including the window title) are at
most 4096 bytes. IDs and names must be valid UTF-8 without NUL. The tree is
limited to 4096 nodes including the window. Providers should report only the
permissions the element supports, expose disabled state through the normal
UI state metadata, and handle targeted Enter or Space if they advertise
activation. Custom editors and labels must use an explicit, non-sensitive
name, never one derived from their contents or ID. Custom `ui.RoleLabel`
metadata must have a nonempty name and must not advertise focus, activation,
or checked state. Return zero metadata to omit a custom label.
