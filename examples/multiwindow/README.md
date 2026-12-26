# Multiwindow

A small public-API example with two independent counters. Each window has its
own count and CSS theme; element IDs may be identical in separate windows.

From the repository root, run:

```sh
go run ./examples/multiwindow
# Require the SDL renderer, or keep the main window non-primary:
go run ./examples/multiwindow -backend renderer -primary=false
```

**Increment** changes only that window. **Post +1 to other** uses `Post` to
increment the other window. **Open / replace secondary** opens one secondary,
or replaces its closed handle after checking `Post` for `ErrWindowClosed`.
**Reload CSS** rereads the editable files in `theme/`; use `-theme-dir` to select
another directory. **Quit application** calls `Application.Quit`.

The main window is primary by default, so closing it ends the application.
With `-primary=false`, closing either window leaves the other open and the
application ends after the last window closes. A single background timer posts
one status update; there are no polling timers or persistent goroutines.

This example uses `weld.RunApp`, `Application.NewWindow`, `Application.Quit`,
`Options.Primary`, and public `ui`/`widget` APIs. The public application API is
pending, so it does not compile until that API is available.
