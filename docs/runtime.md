# Build a Weld application

Weld runs one retained element tree in an SDL3 window. The Demo and Prism
galleries have their own runtimes. Start with the public example below.

[Window lifecycle](#window-lifecycle) · [Update widgets](#update-widgets) · [Linux accessibility](accessibility.md) · [Widget styles](styling.md)

## Requirements

- Go 1.27.5 or newer.
- SDL3 3.4+, SDL3_ttf, and SDL3_image shared libraries.
- A desktop session for interactive use.

The `purego-sdl3` binding uses dynamic loading and does not require cgo. The
pinned binding loads the shared libraries and locks the startup goroutine during
package initialization; a missing or incompatible library can prevent the
program from reaching `main`. Weld adds no package initialization of its own.

## Run a public one-window app

Run this command from the repository root:

```sh
go run ./examples/onewindow
```

The [example](../examples/onewindow/main.go) uses only `weld`, `ui`, and `ui/widget`.
Click **Count a click** to update a label, **Switch palette** to change between
the compiled light and dark palettes, or **Reload CSS** after editing the files
in [`examples/onewindow/theme`](../examples/onewindow/theme). A bad edit preserves
the previous palettes. The **Close** button requests a graceful exit.

## Window lifecycle

In your application, call `runtime.LockOSThread()` in a `package main` `init`
and call `weld.Run(options, build)` directly from `main`. This keeps `main` on
the process startup thread without relying on the binding's implementation.
`Run` pins the calling goroutine for the duration of the window and releases
only its own lock; it cannot move a goroutine back to the startup thread. Do
not start `Run` in a new goroutine or initialize SDL separately. `Run` rejects
concurrent and reentrant calls; sequential calls are allowed after teardown.

Set `Options.Width` and `Height` to positive logical-pixel sizes that fit in
`int32`. The zero `Options.Background` is opaque black; any explicit clear
color must have `A: 255`. The default `BackendAuto` tries GPU first, then falls
back to the SDL renderer **only on startup failure**, with a diagnostic on
stderr. `BackendGPU` requires hardware Vulkan on Linux/amd64 with Wayland and
SDL 3.4+ and does not fall back. `BackendRenderer` skips the GPU probe. Use
`Window.Backend()` and `Window.FallbackReason()` to read the cached startup
result, including after shutdown.

The build callback runs once on the window thread after backend selection and
returns the root. The runtime discovers input targets automatically. The tree
and its IDs stay fixed during a run; IDs must be unique and nonempty. Custom
composites can implement `ui.InputChildrenProvider` to visit direct input
children in a fixed order (including hidden children with `visible=false`)
and stop when the visitor returns false. Composites still own hit testing
and pointer forwarding. File theme registration is separate: list the widgets
you want to style. Dynamic tree rebuilds and a public semantics API are not
part of this runtime.

## Update widgets

Change widgets in build, widget callbacks, or callbacks passed to `Window.Post`.
`Post` queues work on the window thread and invalidates layout and paint after
a successful callback. A callback error stops the loop and reaches `Run`.
`Post` and `Close` can be called from other goroutines, including during build.
`Close` requests exit without waiting and cancels callbacks that have not yet
started. The queue holds up to 256 callbacks that have not yet started. Use
`errors.Is(err, weld.ErrQueueFull)` to detect a full queue and
`errors.Is(err, weld.ErrWindowClosed)` when the window no longer accepts posts
(including the zero `Window`). A failed `Post` does not accept the callback;
it can also fail for a nil callback or a native wake error. Check `Close`
errors too; once the window shuts down, `Close` is a no-op.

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

- `weld` owns the public one-window runtime and callback lifecycle.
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
