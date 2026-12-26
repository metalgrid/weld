# Multiwindow

Use `weld.Run` for [one window](../onewindow/main.go). This example uses
`weld.RunApp` to open two windows with independent counters. The main window uses light controls; the secondary uses dark controls.
Both sit on the same dark window background, and element IDs are local to each
window.

From the repository root, run:

```sh
go run ./examples/multiwindow
# Require the SDL renderer, or keep the main window non-primary:
go run ./examples/multiwindow -backend renderer -primary=false
```

**Increment** changes only that window. **Post +1 to other** uses `Post` to
increment the other window. The main window's **Reopen secondary** button checks
the existing secondary with `Post` for `ErrWindowClosed` before replacing a
closed handle. Both windows open at startup. The example opts both windows into
[Linux accessibility](../../docs/accessibility.md).
**Reload CSS** rereads the editable files in `theme/`; use `-theme-dir` to select
another directory. **Quit application** calls `Application.Quit`.

The main window is primary by default, so closing it ends the application.
With `-primary=false`, closing either window leaves the other open and the
application ends after the last window closes. A single background timer posts
one status update; there are no polling timers or persistent goroutines.

This example uses `weld.RunApp`, `Application.NewWindow`, `Application.Quit`,
`Options.Primary`, and public `ui`/`widget` APIs. Headless tests load the local
themes and exercise layout, paint, hit areas, and counter updates without a
desktop or accessibility bus.
