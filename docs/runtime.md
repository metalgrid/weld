# Build a Weld application

Weld runs retained element trees in SDL3 windows. Use `weld.Run` for one window
or `weld.RunApp` for an application with multiple windows. The Demo and Prism
galleries have their own runtimes.

[Run one window](#run-one-window) · [Update widgets](#update-widgets) · [Keyboard shortcuts](#keyboard-shortcuts) · [Linux accessibility](accessibility.md) · [Widget styles](styling.md)

## Requirements

- Go 1.27.5 or newer.
- SDL3 3.4+, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

The `purego-sdl3` binding uses dynamic loading and does not require cgo. The
pinned binding loads the shared libraries and locks the startup goroutine during
package initialization; a missing or incompatible library can prevent the
program from reaching `main`. Weld adds no package initialization of its own.

## Run one window

Call `weld.Run(options, build)` directly from `main`:

```go
package main

import (
    "fmt"
    "runtime"

    "github.com/metalgrid/weld"
    "github.com/metalgrid/weld/ui"
    "github.com/metalgrid/weld/ui/widget"
)

func init() { runtime.LockOSThread() }

func main() {
    err := weld.Run(weld.Options{
        Title:  "Counter",
        Width:  320,
        Height: 120,
    }, func(w *weld.Window) (ui.Element, error) {
        count := 0
        label := widget.NewLabel("count", "0 clicks", widget.DefaultStyle())
        button := widget.NewButton("increment", "Add a click", widget.DefaultStyle(), func() {
            count++
            label.SetText(fmt.Sprintf("%d clicks", count))
        })
        return ui.NewColumn("root", label, button), nil
    })
    if err != nil {
        panic(err)
    }
}
```

`Run` returns after its only window closes or the runtime fails. The
[OneWindow example](../examples/onewindow/main.go) also demonstrates compiled
and file themes.

## Window size, decorations and fullscreen

Windows normally open decorated, resizable and windowed. Set these options
before calling `Run` or `Application.NewWindow`:

```go
options := weld.Options{
    Title: "Preview", Width: 1100, Height: 720,
    MinWidth: 640, MinHeight: 580,
}
```

- `Frameless` requests no native decorations. Provide your own close action.
- `FixedSize` disables user resizing. Do not combine it with size limits.
- `MinWidth`, `MinHeight`, `MaxWidth` and `MaxHeight` apply independently
  in logical pixels. Zero means no limit. Each bound must fit a nonnegative
  signed 32-bit integer. The initial width and height must satisfy the limits.
- `Fullscreen` requests desktop fullscreen without changing the display mode.
  Supply positive windowed dimensions even when starting fullscreen.
  A fullscreen window can exceed its windowed limits.

The compositor controls placement and can ignore size hints. For example, a
tiling compositor can assign a different size after fullscreen ends. Use
the actual layout constraints for positioning and hit testing. Keep controls
usable when the available area is smaller than requested.

Call `w.SetFullscreen(true)` to enter fullscreen or `w.SetFullscreen(false)`
to leave. Any goroutine can submit a request. It shares the `Post` queue
and its admission errors. Closing the window discards pending requests.
If native submission fails, `Run` or `RunApp` returns the error.

A nil result means Weld queued the request. The compositor can delay or
deny it. `w.Fullscreen()` reports the last native state Weld observed,
not the pending request. It returns false for a closed window.
For a keyboard toggle, use `w.SetFullscreen(!w.Fullscreen())` and check
the error. Repeated calls before confirmation can request the same state.

## Application identity and window icons

For one window, set `weld.Options.AppID` before calling `weld.Run`.
For a shared identity, call:

```go
err := weld.RunAppWithOptions(weld.AppOptions{ID: "org.example.Editor"}, setup)
```

Weld sets the ID before SDL starts. Each window inherits that ID.
Leave `NewWindow`'s `AppID` empty or repeat the same ID. A different ID
returns an error. Plain `RunApp` and an empty ID keep the platform default.
The desktop ID does not set the title or enable accessibility.

Use a reverse domain name of at most 255 bytes. Each dot-separated
component starts with an ASCII letter or underscore. Subsequent characters
can also be digits or hyphens.

Set `Options.Icon` to a [ui.Image](images.md) for each window that needs
an icon. A zero image or either dimension above 1024 pixels leaves the
native default in place. Weld does not decode ICO.
On X11, SDL sets the class in `WM_CLASS` and supplies `_NET_WM_ICON`.
On Wayland, install a matching desktop file such as
`org.example.Editor.desktop` with an `Icon=` entry. Some compositors use
only that entry and do not support the native window icon protocol.
Weld does not install desktop files. Missing native icon support does not
prevent startup.

See the [Beacon example](../examples/branding/) and
[custom cursor artwork](styling.md#custom-cursor-artwork).

## Run an application

Use `weld.RunApp` when windows need independent state or lifetimes. This
complete example uses the same startup-thread setup as the first snippet:

```go
package main

import (
    "runtime"

    "github.com/metalgrid/weld"
    "github.com/metalgrid/weld/ui"
    "github.com/metalgrid/weld/ui/widget"
)

func init() { runtime.LockOSThread() }

func main() {
    err := weld.RunApp(func(app *weld.Application) error {
        for _, title := range []string{"Main", "Notes"} {
            _, err := app.NewWindow(weld.Options{
                Title: title, Width: 320, Height: 160, Primary: title == "Main",
            }, func(*weld.Window) (ui.Element, error) {
                return widget.NewLabel("title", title, widget.DefaultStyle()), nil
            })
            if err != nil {
                return err
            }
        }
        return nil
    })
    if err != nil {
        panic(err)
    }
}
```

The build callback has the same signature as the callback to `Run`.
`Application.NewWindow` opens and builds one window synchronously; it is valid
only on the application thread during setup or a UI callback, not during another
window's build or while the application is shutting down. `Primary` selects the
application close policy; `Run` retains its single-window policy.

### Options migration

The new `Options.Primary` field breaks
existing unkeyed positional literals; migrate them to keyed literals for both
`Run` and `NewWindow`. For example, replace the old positional literal
`weld.Options{"Title", 640, 480, "", ui.Color{}, ""}` with
`weld.Options{Title: "Title", Width: 640, Height: 480}`.

### Window lifecycle

Call `runtime.LockOSThread()` in `package main`'s `init` and call `Run` or
`RunApp` directly from `main`. Each pins its calling goroutine for the duration
of the runtime and releases only its own lock; it cannot move a goroutine back
to the startup thread. Do not start either entry point in a new goroutine or
initialize SDL separately. Concurrent and reentrant `Run`/`RunApp` calls fail;
sequential calls are allowed after teardown.

Set `Options.Width` and `Height` to positive logical-pixel sizes that fit in
`int32`. The zero `Options.Background` is opaque black; any explicit clear color
must have `A: 255`. The default `BackendAuto` tries GPU first and falls back to
the SDL renderer **only for a nonterminal startup failure**; a successful
fallback is diagnosed on stderr. A terminal GPU device failure is returned
instead of falling back. `BackendGPU` requires hardware Vulkan on Linux/amd64
with Wayland and SDL 3.4+. It never falls back. `BackendRenderer` skips the GPU probe. `Window.Backend()`
and `Window.FallbackReason()` report the cached startup result after shutdown.

Each build callback runs once on the window thread after backend selection and
returns the root. The runtime discovers input targets automatically. The tree
and its IDs stay fixed between successful calls to `SetRoot`. IDs must be
nonempty and unique within each window.
Custom composites can implement `ui.InputChildrenProvider` to visit direct input
children in a fixed order (including hidden children with `visible=false`) and
stop when the visitor returns false. Composites still own hit testing and pointer
forwarding. File theme registration is separate: list the widgets to style.

No window is primary by default. Without a background tray, `RunApp` exits when no
windows remain after setup or a callback. A callback can close the last
ordinary window and open a replacement before it returns. Closing the
explicit primary window, calling `Application.Quit`, accepting a native
application quit, or encountering a terminal runtime error ends the whole
application even if other windows remain. At most one window may be primary;
`Run` always exits when its sole window closes. Application and window handles
do not keep their runtime or windows alive after teardown.

Except for a terminal shared GPU failure, a failed `NewWindow` rolls back only
the provisional window and its queued work. It does not close siblings or reserve
the primary role. A close requested during a successful build takes effect after
that build commits. A terminal shared GPU failure ends `RunApp`; other window
open and build errors can be handled by the setup or callback. Panics from
application code propagate after cleanup.

All windows in a `RunApp` session share one SDL event queue and wake mechanism.
Each GPU window holds a lease on a lazily opened Vulkan device shared by the
session; renderer windows do not acquire a lease. Closing a window releases its
lease, and the device closes when the last lease is released. After ordinary
closure, a later GPU window can open a fresh device. Shared GPU windows prefer
MAILBOX presentation when available. With VSYNC, a slow swapchain can delay
other windows on the same thread. See the [GPU guide](../internal/sdl3/GPU.md).

## Dialogs and modal input

Use one `widget.OverlayHost` as the window root. Declare the base and each
layer once. Give each layer a unique local ID. All elements, including hidden
content, still need unique element IDs. Use `SetRoot` to change membership.

```go
style := widget.DefaultStyle()
var host *widget.OverlayHost
var current *widget.OverlayHandle
open := widget.NewButton("open", "Show details", style, func() {
    handle, err := host.Show("details")
    if err != nil {
        log.Print(err)
        return
    }
    current = handle
})
done := widget.NewButton("done", "Done", style, func() { current.Close() })
host = widget.NewOverlayHost("root", open, widget.Overlay{
    ID: "details", Content: done, InitialFocus: done.ID(),
})
```

`Show` centers a dialog and dims the content below it. To position a layer
beside a control, wrap that control with `widget.NewAnchor(id, child)`.
Include the wrapper in the tree and set the layer's `Anchor` to that wrapper.
Weld prefers the space below the visible anchor and can move the layer above
it. If the anchor disappears, Weld closes that opening. `ShowAt(id, point)`
uses window-local logical coordinates instead. Neither placement dims the base.

Only the top layer receives input. Tab stays inside it. Weld tries
`InitialFocus`, then the first eligible Tab stop. Without a target, focus
stays empty. Dismissal restores eligible prior focus. Obscured controls cannot
receive accessibility actions. Window and application shortcuts do not run
behind a layer. Other windows continue to work.

Editors handle Escape first. Otherwise Escape requests dismissal. An outside
click also requests dismissal for an anchored or point layer. The click never
activates content below it. Return false from `CanDismiss` to refuse a user
request during an operation.

Use the handle from a specific opening for delayed completion. Post the work
to the owning window. Do not read a shared “latest handle” in a delayed callback.
`Open` stays true while another layer covers the opening. `Close` bypasses
the guard but returns false for covered or stale handles. `OnDismiss` runs
once after closure, including anchor loss. Host removal and shutdown retire
handles without callbacks. Use these methods on the UI thread, never during
layout or paint.

These layers stay inside the window. To select a file or directory, use the
[native portal pickers](#pick-a-local-file-or-directory).

## Context menus and popovers

Declare a menu as the content of an overlay. Use an anchor around the control
that opens it. Set `Context: true` to enable right-click, the Menu key and
Shift+F10. A keyboard gesture uses the anchor of the focused control.
A right-click uses the pointer position. Both openings close if the anchor
disappears. Explicit `ShowAt` does not depend on the anchor.

```go
var host *widget.OverlayHost
more := widget.NewButton("more", "More actions", style, func() {
    if _, err := host.Show("actions"); err != nil {
        report(err)
    }
})
anchor := widget.NewAnchor("more-anchor", more)
menu := widget.NewMenu("draft-menu", style,
    widget.MenuItem{ID: "rename", Label: "Rename", Execute: rename},
    widget.MenuItem{Separator: true},
    widget.MenuItem{ID: "remove", Label: "Remove", Enabled: canRemove, Execute: remove},
)
host = widget.NewOverlayHost("root", anchor, widget.Overlay{
    ID: "actions", Content: menu, Anchor: anchor, Context: true,
})
```

Use the same callbacks as your commands. A menu does not register shortcuts.
Keep `Enabled` fast and free of side effects. Omit it for an available action.
Up and Down skip separators and unavailable actions. Enter or Space selects
the active item. The menu closes before `Execute` runs.

The menu has one keyboard focus stop. With accessibility enabled, each
visible action appears as a button. Disabled actions have no activation
action. Separators do not appear. Weld checks availability again before
activation. Item IDs are local to the menu. Weld assigns separate routing IDs
to the accessible buttons.

For content other than a list of actions, use
`widget.NewPopover(id, child, style)` as the layer content. It scrolls when
the child needs more height. See [the desktop workspace](../examples/desktop/).

## Drag and drop

Wrap the draggable child in `widget.NewDragSource`. Wrap the receiving child
in `widget.NewDropTarget`. Give each wrapper its own ID. A primary press
remains a normal click until the pointer moves six logical pixels.
`Begin` can decline the drag. Points in callbacks use local coordinates.

Use `ui.DragData.Value` for transfers within the application. For example,
the [exhibit board](../examples/dragdrop/) moves a card by its stable ID.
The keyboard commands use the same operation as the drop handler.
A Go value never crosses the process boundary.

To offer files to other applications, set `Files` explicitly. A file offer
contains absolute local paths, not file contents. The recipient can request
those paths before release. Offer only paths you intend to share.

```go
source := widget.NewDragSource("export", exportButton, widget.DragOptions{
    Begin: func(ui.Point) (ui.DragData, bool) {
        return ui.DragData{Files: []string{selectedPath}}, selectedPath != ""
    },
})
target := widget.NewDropTarget("import", importPanel, widget.DropOptions{
    MaxBytes: 64 << 10,
    Accept: func(offer ui.DragOffer, at ui.Point) ui.DropChoice {
        if offer.HasFiles() && offer.Actions()&ui.DragCopy != 0 {
            return ui.DropChoice{Action: ui.DragCopy, Format: ui.DropFiles}
        }
        return ui.DropChoice{}
    },
    Drop: func(drop ui.Drop) error {
        return reviewPaths(drop.Files)
    },
})
```

Treat all incoming paths and data as untrusted. Weld does not open files,
resolve symlinks, check existence, or grant access. Validate each path against
your application's policy. Reject a drop by returning an error from `Drop`.
A successful handler returns nil after accepting the change.

Keep `Accept` free of side effects. Weld can repeat it during motion,
edge scrolling, and before delivery. A zero choice rejects the offer.
Use `Feedback` to show the insertion point. Clear it on a zero choice.
Do not replace the target tree to update feedback.

| Choice format | Source | Data in the drop |
| --- | --- | --- |
| Empty string | `Value` | `ui.DragValue[T](drop.Offer)` |
| `ui.DropFiles` | `Files` | Local paths from `text/uri-list` |
| `ui.DropText` | `Text` | UTF-8 plain text |
| Exact custom MIME name | `MIME[name]` | `drop.Bytes` |

Choose one format and one allowed action. The default action is copy.
`MaxBytes` defaults to 16 MiB for incoming external data. For files,
it limits the URI list. A malformed entry rejects the whole list.

Weld calls MIME providers outside the UI thread. A recipient can make
multiple requests, including concurrent requests. Use an immutable snapshot.
Observe the context, return write errors, and do not retain the writer.
Reserve the built-in formats and the `application/x-weld-` prefix for Weld.

`End` reports one result per started gesture. A recipient can read data
and still cancel. In that case, `DragUnconfirmed` does not authorize removal.
Weld never deletes a file or removes a model item. For a shared model,
apply the move once in `Drop`, not again in `End`.

Weld automatically uses the Wayland data device on supported Linux amd64
sessions with libwayland-client and data device manager version 3.
Other backends retain same-window private drags and SDL clipboard handling.

Weld rejects a drop if the compositor selects a different action.
On Hyprland 0.57.2, Dolphin offered both copy and move. The compositor
selected move even after the target requested only copy. Weld rejected
the drop before reading the paths. Do not accept a move to bypass this
restriction. Other source applications can remove data after a move.

When a source offers both a portal transfer key and a URI list, `DropFiles`
uses the list. Weld does not redeem document portal keys. A portal-only
offer does not provide local file paths.

## Pick a local file or directory

Call `w.PickFile(done)` or `w.PickDirectory(done)` from any goroutine.
The return value tells you if Weld queued the request. A non-nil return
means no callback. Check for `weld.ErrPickerBusy`, `weld.ErrQueueFull`,
`weld.ErrWindowClosed`, a nil callback, or a wake error.

```go
err := w.PickFile(func(path string, err error) {
    switch {
    case errors.Is(err, weld.ErrPickerCancelled):
        return
    case errors.Is(err, weld.ErrPickerUnavailable):
        status.SetText("No picker available")
    case err != nil:
        status.SetText("Selection failed")
    default:
        selected = path
        status.SetText("File selected")
    }
})
if err != nil {
    status.SetText("Could not start selection")
}
```

Weld runs the callback once on the UI thread if the window stays open.
It then updates layout and paint. Each window can have one pending picker.
The callback can start another. A full Post queue cannot discard a result.
Closing the window retires the request and cancels unstarted callbacks.
Weld asks the portal to close the dialog but does not wait for it on the UI thread.

Linux requires a local session bus and the XDG FileChooser portal.
Directory selection requires version 3 or later. Weld uses the SDL window's
Wayland export handle or X11 window ID. Without a parent, Weld reports
`ErrPickerUnavailable` instead of opening a detached dialog.
Startup has a five-second limit. User selection has no time limit.
Portal response 1 means cancellation. Other nonzero responses mean failure.
In tests, the GTK portal returned 1 for **Cancel** but 2 for Escape.
Weld cannot infer the user's intent from response 2.

A successful selection supplies one absolute local path. Weld does not
open it, verify its type or grant access. Treat the path as untrusted.
The [desktop example](../examples/desktop/) shows only a shortened name.

## Replace a widget tree

Use `Window.SetRoot` inside a callback posted to that same window. It runs
synchronously. To insert, remove or reorder children, build new containers
and reuse the controls that should keep their state.

```go
err := w.Post(func() error {
    next := ui.NewColumn("form", name, email, save)
    if err := w.SetRoot(next); err != nil {
        log.Printf("Cannot replace the form: %v", err)
        return nil // Keep running with the previous form after validation fails.
    }
    return nil
})
```

Check the error from `Post` separately. It reports whether the window accepted
the callback. Returning an error from the callback stops the application.
Do not call `SetRoot` directly during build, input dispatch, layout, paint or
another root replacement. Post the change instead.

Weld checks the entire input tree, including hidden branches. It rejects nil
elements, empty or duplicate IDs, cycles and paths longer than 256 elements.
A rejected candidate does not change focus, pointer capture or the live tree.
Do not edit the installed child list in place. Validation cannot undo changes
that your code already made to shared objects. Layout and rendering still run
after the update and can fail independently.

- Reuse the same widget pointer and ID to preserve eligible keyboard focus
  and composition. A different pointer with the same ID is a replacement.
  Weld treats non-pointer elements as replacements.
- Each successful replacement cancels pointer presses and hover. A release
  from an old gesture cannot activate the new control.
- Removing or replacing a mounted control removes its focused shortcuts.
  Bindings for IDs not yet mounted, window commands and application commands
  stay registered.
- CSS follows widget instances, not IDs. Reused widgets keep their theme.
  Attach a theme explicitly to new controls or use their typed defaults.
  A window does not automatically add new widgets to a file theme.
- Replacing the root does not recreate the native window or its siblings.

## Linux system tray

Start with `RunAppWithOptions` and set `AppOptions.ID`. Call
`app.SetTray` during setup or a UI callback. Open an ordinary window
during setup. See [the tray example](../examples/tray).

```go
err := app.SetTray(&weld.TrayOptions{
    Title: "Workspace", Icon: icon, KeepAlive: true,
    Activate: openWindow,
    Menu: []weld.TrayItem{{Label: "Settings", Execute: openSettings}},
})
```

Weld copies the configuration. An invalid replacement leaves the current
item unchanged. A valid replacement updates the item in place. Old menu
actions cannot invoke replacement callbacks. Pass nil to remove the item.

- Supply a title, an icon of 1–512 pixels per axis and an activation function
  that opens a window. The icon is independent of window icons.
- The built-in **Open** command and primary activation call `Activate`.
  The built-in **Quit** command calls `Application.Quit` without confirmation.
  Some hosts show only the menu.
- Supply up to 64 custom menu entries. Use unique labels other than Open
  and Quit. Each command needs an `Execute` callback. Use
  `TrayItem{Separator: true}` between commands only. Titles and labels must
  be nonblank UTF-8 of at most 256 bytes without NUL, CR or LF.
- Callbacks run on the UI thread. Use `Window.Post` to update an existing
  window. Keep slow work off the UI thread.

Registration uses the local session bus, KDE StatusNotifierItem and
DBusMenu. It runs asynchronously. A nil return means Weld accepted the
configuration. It cannot guarantee that a desktop shows the icon.
Without a confirmed watcher registration and host, closing the last
window exits normally. With `KeepAlive` and a confirmed host, the app
can wait with no windows. It can open a new window from a tray callback.

If the host disappears while no windows remain, Weld allows five seconds
for recovery before exiting. With windows open, a missing host is not
fatal. Removing the item or disabling `KeepAlive` with no windows ends
the run after the callback unless it opens a window. Closing a primary
window always exits.

## Linux desktop notifications

Use `Window.Notify` for work that belongs to a window. Use
`Application.Notify` for work that can continue after that window closes.
Neither requires a tray or keeps the application alive.

```go
handle, err := w.Notify(weld.Notification{
    Title:   "Export complete",
    Message: "The report is ready.",
    Actions: []weld.NotificationAction{
        {Label: "View report", Execute: showReport},
    },
    OnEvent: func(e weld.NotificationEvent) {
        if e.Status == weld.NotificationFailed {
            showStatus("Desktop notification failed")
        }
    },
})
```

Check the immediate error before using the handle. Call these methods from
any goroutine. Weld copies the action list. Callbacks run on the UI thread.
Window callbacks invalidate their window. Use `Window.Post` to update a
window from an application callback.

- Use plain UTF-8 without NUL. The title and each action label must contain
  nonblank text without CR or LF, up to 256 bytes. The message is optional
  and can contain up to 16,384 bytes. Specify up to eight labeled actions
  with non-nil callbacks. Weld admits up to 32 live handles per runtime.
- `NotificationAccepted` means the service acknowledged the request.
  The desktop controls visibility, expiration and action presentation.
  Weld runs at most one action per version.
- After acceptance, call `handle.Replace(next)`. Wait for the next acceptance
  before replacing again. An immediate error preserves the current version.
  Successful admission replaces all callbacks and suppresses pending old actions.
- Call `handle.Dismiss()` even while a send is pending. A dismissal cancels
  pending work and requests withdrawal of a known ID. If the desktop receives
  a send but never returns its ID, Weld cannot withdraw it.
- `NotificationClosed` and `NotificationFailed` end the handle. Closing the
  owner cancels outstanding work and suppresses future callbacks. Weld attempts
  withdrawal for up to 500 ms per known ID. It never replays requests on restart.

Weld uses the current [freedesktop notification service](https://specifications.freedesktop.org/notification/latest/protocol.html)
on a local Unix session bus. It does not start a service. Set the application
ID to identify the sender. Otherwise Weld uses “Weld”. Startup and each send
have separate two-second limits. Check `NotificationEvent.Err` for
`ErrNotificationUnavailable`, `ErrNotificationUnsupported`,
`ErrNotificationTimeout` or another service failure. Weld rejects unsupported
message bodies or actions instead of dropping them. Keep private information
out of notifications. Desktop history or a lock screen can expose it.

Run [Dispatch Desk](../examples/notifications/) to try the controls.
The example sends nothing until you select **Send**.

## Handle close requests

By default, a native close closes the window immediately. To confirm a
change first, install a handler before `Run` or `Application.NewWindow`:

```go
options.OnCloseRequest = func(r *weld.CloseRequest) weld.CloseDecision {
    if !dirty {
        return weld.CloseAccept
    }
    showConfirmation(func(discard bool) {
        if err := r.Resolve(discard); err != nil &&
            !errors.Is(err, weld.ErrCloseRequestExpired) {
            reportError(err)
        }
    })
    return weld.CloseDefer
}
```

The example assumes an application confirmation dialog. See
[`examples/desktop`](../examples/desktop) for a working example.

- `r.Window` identifies the window. `r.Source` distinguishes a native window
  close (`CloseNative`), `Window.RequestClose()` (`CloseExplicit`) and a native
  application quit (`CloseQuit`).
- The handler runs on the UI thread. Return `CloseAccept` to approve,
  `CloseVeto` to refuse, or `CloseDefer` to reply later. Do not wait for
  cleanup on the UI thread. An invalid decision ends the run with an error.
- While waiting, Weld continues input, drawing and posted work. Use a modal
  overlay to prevent changes during confirmation. Repeated requests join the
  pending request. There is no automatic timeout.
- Call `Resolve(true)` to approve or `Resolve(false)` to veto from any goroutine.
  A worker can reply before the handler returns. Only `CloseDefer` uses that
  reply. A duplicate or expired reply returns `ErrCloseRequestExpired`.
- `RequestClose` and `Resolve` queue work without waiting for a decision.
  Each has reserved capacity independent of ordinary posts and picker results.
  Retry a failed wake. A request during build runs only after a successful
  build. Acceptance discards unstarted work when shutdown starts.
- Native Quit asks each live window once. It reuses pending requests without
  changing their original source. During the vote, `NewWindow` returns an
  error. A veto cancels the vote and expires its outstanding requests.
  No window closes on behalf of the vote until all remaining windows agree.
- `Window.Close` and `Application.Quit` always bypass confirmation, even
  during a vote. Closing a primary window ends the application. Terminal
  errors also bypass confirmation. The application chooses its exit status
  after `Run` or `RunApp` returns.

## Reduced motion

Set `weld.Options.ReducedMotion` to start a window without [CSS transitions](styling.md#paint-transitions)
or [keyframe playback](styling.md#paint-keyframes). Call `window.SetReducedMotion(true)`
from any goroutine to queue a change for that window. Check the returned error as you would for `Post`.
Enabling reduced motion finishes transitions and cancels keyframes. The next presented layout uses normal
paint. Disabling it does not restart cancelled playback; a new activation is required.

Weld uses one shared motion deadline per window. A sample can run layout again without changing widget geometry.
Hidden windows stop requesting samples. On return, Weld samples the current time without replaying missed frames.
When motion ends, it requests no more frames. Shutdown clears motion. Other work, such as a blinking caret,
can still wake the window.

## Update widgets

Change widgets in build, widget callbacks, or callbacks passed to `Window.Post`.
`Post` queues work on the window thread and invalidates layout and paint after
a successful callback. A callback error stops the application and reaches `Run`
or `RunApp`. `Post` and `Close` can be called from other goroutines, including
during build. `Close` requests exit of one window without waiting and cancels
its callbacks that have not yet started. `Application.Quit` requests shutdown
of all windows and is safe from any goroutine. To update a sibling, call
`Post` on that sibling. A successful post invalidates only its target.

Each window queue holds up to 256 items that have not yet started, including
focus requests. A shared wake coalesces pending notifications, and work admitted
during a drain runs in a later wake generation. Use
`errors.Is(err, weld.ErrQueueFull)` to detect a full queue and
`errors.Is(err, weld.ErrWindowClosed)` when the window no longer accepts work
(including the zero `Window`). A failed `Post` does not accept the callback; it
can also fail for a nil callback or a native wake error. `Close` and `Quit`
report wake errors without scheduling the requested shutdown, so the operation
can be retried. Once shut down, repeated `Close` and `Quit` calls are no-ops.

### Change keyboard focus

Use `Window.RequestFocus(id)` to focus a retained element by its `ui.ID`, or
`Window.RequestBlur()` to clear logical keyboard focus. Both methods are safe
from any goroutine, including during build and callbacks. They never run inline
and share the window's FIFO queue and admission errors with `Post`. Closing the
window or a failed build discards unstarted requests.

A nil error only means the request was queued. When it runs, Weld skips an
empty or unknown ID or an element hidden or disabled by its own state or an
ancestor. A skipped target does not replace valid focus. Queue visibility or
state changes before the focus request, for example by posting the mutation and
then requesting focus. To restore focus, keep the previous element's ID and
request it again after making it eligible. There is no automatic restoration.

These methods change logical keyboard focus only; they do not activate a
control or give the window native keyboard focus. Native text input ownership
is synchronized before the next queued callback.

### Report progress from a worker

Use a `widget.ProgressState` for one or more bars. Its zero value means
no progress. `SetValue` clamps fractions to the range 0–1. NaN and negative
infinity become zero. Positive infinity becomes one.

```go
state := widget.NewProgressState()
bar := widget.NewProgressBarWithState("export", state, widget.DefaultStyle())
status := widget.NewLabel("status", "Ready", widget.DefaultStyle())
// Include bar and status in the retained tree.
```

Change the state only on the UI thread. From a worker, post an update:

```go
err := w.Post(func() error {
    state.SetValue(0.5)
    status.SetText("Halfway")
    return nil
})
```

Check the error before assuming the window accepted the update. For frequent
reports, keep the latest value instead of posting each one. The
[progress example](../examples/progress/README.md) handles cancellation,
restarts, a full queue and terminal results. Updating shared state does not
schedule a redraw in another window. Post work to each affected window.

### Read and set a text selection

`InputBox` and `PasswordBox` use the selection in their `widget.TextState`.
Editors with the same state share the text, anchor and caret. Use separate
states for independent selections. Make changes on the window thread.

```go
state.SetText("Go 🧑‍💻")
// Select the emoji from right to left. The caret is before it.
if err := state.SetSelection(len(state.Text()), len("Go ")); err != nil {
    return err
}
anchor, active := state.Selection()
selected := state.Text()[min(anchor, active):max(anchor, active)]
```

Both offsets count UTF-8 bytes. `SetSelection` rejects negative offsets,
offsets past the end, and positions inside a grapheme. An error leaves the
selection unchanged. Equal offsets place the caret without selecting text.
Each malformed byte counts as one grapheme.

Click to place the caret. Drag to select text. Shift+click and Shift with
Left, Right, Home or End extend the selection from its anchor. Ctrl+A selects
all text in the focused editor before a window shortcut can run. In a
searchable dropdown, Up and Down still move through the options.

Typing replaces a selection. Backspace and Delete remove a selection or
one adjacent grapheme. An IME preview does not change committed text or
selection until the text arrives. Escape cancels the preview in a standalone
editor and closes a dropdown search. Losing focus hides the selection but
keeps its offsets. Canceling a drag stops movement without undoing it.

The display window contains at most 256 bytes. The caret stays in view even
when the anchor falls outside that window. Pointer placement uses visible
grapheme boundaries. Within a ligature, Weld spaces the positions evenly
between the shaped edges. This does not add bidirectional text layout.

`SetText` moves the caret to the end when the value changes. `Append` and
`Backspace` still act at the end of the value, regardless of the selection.
These methods differ from typing and deleting in the editor, which act on
the selection or caret. Password masking affects display only. Do not log
password text or expose it in labels or accessibility names.

### Clipboard editing

A focused, enabled InputBox or open dropdown search handles Ctrl+C, Ctrl+X
and Ctrl+V before window shortcuts. PasswordBox accepts paste but never
copies or cuts. A disabled editor does not handle clipboard commands.
Weld has no separate read-only editor mode. A custom control that requests
text input does not automatically receive clipboard access.

Copy and cut require a selection. Cut removes it only after the clipboard
write succeeds. Paste replaces the selection with the first line only.
It preserves ordinary spaces and removes tabs, other ASCII controls and DEL.
CR, LF, NEL and Unicode line and paragraph separators end the first line.

The editor checks all the text it receives before splitting lines. The limit is 1 MiB.
If that text contains a NUL byte, even after the first line, the editor rejects
the paste and keeps the text and selection unchanged.
SDL uses NUL to mark the end of native clipboard text. Only the bytes before
that terminator reach the editor.
An empty first line, invalid UTF-8, an oversized transfer or a clipboard
error also leaves the editor unchanged. Clipboard shortcuts do not repeat or
interrupt IME composition. If focus or the selection changes during a
transfer, Weld does not apply the edit to the new target. A successful
write can still change the clipboard. Only a text change invokes the
editor's change callback.

## Multiline documents

Use one document per editor. Give the editor a bounded viewport.

```go
var note widget.DocumentState
var draft string
note.SetText("Tide report\nLow water at dawn.")
area := widget.NewTextArea("note", &note, widget.DefaultStyle(), func(text string) {
    // Update the application's copy on the UI thread.
    draft = text
})
area.SetWrap(false) // Keep each hard line on one row.
```

The zero value is empty. SetText replaces the document, moves the caret to
the end and clears history without calling the change handler. Use Window.Post
for changes from other goroutines. Keep the state on the UI thread. Do not
copy it after first use or attach the same state to several editors.

Document offsets count UTF-8 bytes **after** normalization. CRLF, CR, NEL,
U+2028 and U+2029 become LF. Invalid UTF-8 and NUL become replacement
characters. Selection returns the anchor and active caret in that order.
SetSelection rejects either endpoint inside a grapheme or outside the
document without changing the previous selection. Drag or use Shift with
navigation to extend a selection across lines.

Soft wrapping is on by default. It does not insert characters. Home and End
use visual lines. Ctrl+Home and Ctrl+End use the document boundaries.
Up and Down preserve the preferred horizontal position. Page Up and Page
Down move by the viewport height. Enter inserts LF. Tab moves focus.
Ctrl+A selects all. Ctrl+C, Ctrl+X and Ctrl+V use the same system clipboard
and 1 MiB payload limit as single-line editing. Paste retains all lines.
Use Ctrl+Z to undo and Ctrl+Shift+Z or Ctrl+Y to redo.

Undo and Redo return false when there is no corresponding edit. History
holds at most 100 edits and 8 MiB of inserted and removed text combined.
An edit larger than that budget still applies but clears history.
Each user text change, undo or redo calls the handler once after updating
the selection. Movement, selection, scrolling and composition previews
do not call it. A new edit discards redo history.

The wheel scrolls the viewport. An edit or navigation reveals the caret.
The visible caret line supplies the clipped native candidate rectangle.
Replacing a document or moving the selection cancels a pending composition.
The editor shares the [paragraph shaping limits](layout.md#wrapped-display-text)
and the existing single-line editor's left-to-right caret model. It uses
the tallest measured run as the uniform line height. Each renderer run
stays within 256 bytes. Layout computes line ranges for the whole document.
It prepares detailed cursor positions for visible lines and navigation
targets, not a syntax tree or a persistent document index.

## Keyboard shortcuts

Choose a `weld.ShortcutSet` for the action:

| Set | When it applies |
| --- | --- |
| `w.ShortcutsFor("source")` | The control with ID `source` has focus in `w`. |
| `w.Shortcuts()` | The key press belongs to `w`. |
| `app.Shortcuts()` | Any window in this `RunApp` receives the key press. |

The focused control handles built-in behavior first. Weld then checks these
sets in table order. The first matching binding wins, even if its command
is disabled. No command in a lower scope runs for that press. For example,
a disabled editor Save command prevents Ctrl+S from saving the whole project.
The same chord and command ID can appear in different sets without conflict.

Use `w.BindShortcut("F1", showHelp)` for an anonymous window action. Give a
command an ID to update it later. The existing `w.BindShortcut` and
`w.RegisterCommand` methods use `w.Shortcuts()`:

```go
if err := w.RegisterCommand(weld.Command{
    ID:       "save",
    Label:    "Save document",
    Shortcut: "Ctrl+S",
    Execute:  saveDocument,
    Enabled:  hasUnsavedChanges,
}); err != nil {
    return nil, err // From the window's build callback.
}
```

A command needs a nonempty ID and a non-nil `Execute`. A nil `Enabled` means
always enabled. An empty `Shortcut` registers a named command without a key
binding and clears any prior binding for that ID. `BindShortcut` requires a
nonempty shortcut and non-nil callback. Registration does not invoke callbacks;
when a shortcut runs, its callbacks run on the window thread. Weld invalidates
only the receiving window. Use `Post` to update other windows.

You can register a focused binding during build, before the control exists.
Use its exact, nonempty ID. A missing, hidden or disabled control cannot
activate its set. The same ID in another window has an independent set.

```go
source := w.ShortcutsFor("source")
if err := source.RegisterCommand(weld.Command{
    ID: "save", Shortcut: "Ctrl+S", Execute: saveSource,
}); err != nil {
    return nil, err
}
if key, found := source.CommandShortcut("save"); found {
    setSaveMenuLabel(key) // Receives "Ctrl+S".
}
```

`CommandShortcut` returns the canonical shortcut for menu labels. It does
not evaluate `Enabled`. `UnbindShortcut("Ctrl+S")` frees the chord but keeps
its named command. The lookup then returns `"", true`. `RemoveCommand("save")`
removes the command and its binding. The lookup then returns `"", false`.
Removing an absent command or unbinding an absent valid chord succeeds.

Application shortcuts are not system-wide hotkeys. Spell a chord as optional `Ctrl`,
`Alt`, `Shift`, or `Super` modifiers separated by `+`, followed by one base key.
Base keys are a Unicode letter, an ASCII digit, `F1` through `F24`, or a named
key: `Enter`, `Escape`, `Tab`, `Space`, `Backspace`, `Delete`, `Insert`, `Home`,
`End`, `PageUp`, `PageDown`, `ArrowUp`, `ArrowDown`, `ArrowLeft`, or `ArrowRight`.
Spelling is case-insensitive; a chord must be valid UTF-8, at most 32 bytes, with
no whitespace, control characters, or repeated modifiers.

Tab and Shift+Tab traverse controls. Weld reserves Tab for traversal even
with other modifiers. For other keys, the focused control gets the first
chance to handle the press. For example, Enter selects an item in an open
dropdown instead of submitting the form. A command runs only on a
fresh, unhandled key press with the exact modifiers. Lock keys do not count.
Releases, repeats, AltGr, level-five shifts and active IME composition do not
trigger commands. Editors keep printable input without Ctrl or Super.
When Enter or Escape has a matching binding, holding that key does not
repeat a button or menu action.

If a control moves focus while handling a key, Weld skips command lookup for
that press. Weld checks `Enabled` before execution. If that check moves focus,
replaces the binding, adds a higher-priority binding or closes the window,
Weld skips the action. Rebinding does not stop an action that has already started.

Re-registering the same ID updates the command, but a shortcut held by another
command or an anonymous action is left unchanged unless you pass `weld.Override`.
`weld.Override` is the only supported binding option; other values are errors.
On conflict, `errors.Is(err, weld.ErrShortcutConflict)` is true. Use
`errors.As` with `*weld.ShortcutConflictError` to read the canonical `Shortcut`
and the previous owner's `CommandID` (empty for anonymous actions). Weld does
not log conflicts. Overrides replace the binding, not the displaced named
command, which remains registered without a shortcut.

Shortcut operations are synchronous and safe from any goroutine, including
during build. They do not consume `Post` queue slots. A window set expires
when the window closes or its build fails. An application set lasts until
application shutdown. Changes to an inactive set return `ErrWindowClosed`.
Lookup on an inactive set returns `"", false`.

## Build outside the repository

To build the example as a consumer outside this module, run the following from
this repository (use `-theme-dir ./theme` when launching the resulting app):

```sh
repo="$PWD"
example=$(mktemp -d)
cp "$repo/examples/onewindow/main.go" "$example/"
cp -R "$repo/examples/onewindow/theme" "$example/"
(
  cd "$example"
  export GOWORK=off
  go mod init example.com/weld-app
  go mod edit -require=github.com/metalgrid/weld@v0.0.0 -replace="github.com/metalgrid/weld=$repo"
  go build -mod=mod .
)
```

## Packages

- `weld` owns the public window and application callback lifecycle.
- `ui` defines elements, selector metadata, geometry, spacing, grid layout, scroll state, paint commands, and input routing.
- `ui/widget` provides reusable controls, typed styles, and bounded CSS file themes.
- `internal/icons` embeds the icon font, license, and named glyph catalog.
- `internal/sdl3` isolates SDL3 window, event, renderer, image, and font calls.

## Verify

```sh
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

The tests use Ginkgo and Gomega.
The default SDL tests use the dummy video driver. See the [GPU guide](../internal/sdl3/GPU.md) for hardware checks.
