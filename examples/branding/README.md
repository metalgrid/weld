# Beacon: window branding

From the repository root, run:

```sh
go run ./examples/branding
```

- Move over the background, the Beacon mark, or **Offline · disabled** to see the ivory default cursor. Hover **Send a signal** to see the mint pointer.
- Click **Send a signal**, or focus it with Tab and press Enter. The counter updates. The disabled button keeps the default cursor, skips keyboard focus, and does not send a signal.
- Pass `-app-id=` to omit the application ID or `-app-id=org.example.beacon` to set your own. The default is `io.github.metalgrid.weld.branding`. Where the window icon appears depends on the desktop and display server; the same mark is always shown inside the demo.
- Pass `-light` for the light CSS palette or `-backend renderer` to select the SDL renderer explicitly.
- Pass `-frameless` to hide the native window frame. Use **Close window** in the demo instead of the native close control; it uses the same mint pointer as **Send a signal**.
- Pass `-fixed` to disable resizing in windowed mode. Otherwise the demo requests a minimum size of 280×280 logical pixels and stacks its buttons so they still fit when the actual window is smaller.
- Pass `-fullscreen` to start fullscreen. Press **F11** to toggle fullscreen or **Escape** to exit it without closing the window. The shortcuts request a change using the window's observed fullscreen state; the request is queued, not applied synchronously.

The example uses only public Weld APIs and the Go standard library. The CSS is embedded from `theme/`. `artwork.go` draws the original icon and cursors into transparent RGBA canvases and passes them to `ui.NewImage`; no image files are needed. Both cursor tips sit at `(4, 11)` in logical pixels. The 28×28 and 56×56 rasters are drawn separately, so the 2× version has crisp edges and its corresponding tip is at `(8, 22)` in that bitmap. Pass the logical point `(4, 11)` to `weld.CursorImage.Hotspot` for both densities.

## Headless tests

The tests check the window options and fullscreen shortcut callbacks, and lay out, paint, and route input through the example tree at different sizes without starting Weld or opening a window. They also check the optional ID, icon and cursor sizes, hotspot pixels, and distinct 2× rasterization.

```sh
scratch=$(mktemp -d) || exit 1
trap 'rmdir "$scratch"' EXIT
env -u DISPLAY -u WAYLAND_DISPLAY -u SDL_VIDEO_DRIVER \
  DBUS_SESSION_BUS_ADDRESS="unix:path=$scratch/session" \
  DBUS_SYSTEM_BUS_ADDRESS="unix:path=$scratch/system" \
  go test ./examples/branding
```
