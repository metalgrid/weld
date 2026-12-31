# Tray

Run from the repository root on a desktop with a supported tray host:

```sh
go run ./examples/tray
```

1. The app installs its tray icon during setup and opens a non-primary window.
2. Choose **Switch tray menu** in the window or **Use compact menu** in the
   tray. The compact menu removes **Open another window** and offers
   **Restore full menu**. The built-in **Open** and **Quit** stay in both menus.
3. Close all windows with their title-bar close buttons. The tray's
   `KeepAlive` lets the application stay running without any windows.
4. Choose **Open** in the tray (or activate the icon if your desktop supports
   it) to open a window again. There is no public Weld API to raise an existing
   window, so activation always creates a new one. The example never retains
   window handles.
5. Choose **Quit** in the tray to exit, even with no windows. The window also
   has a **Quit application** button.

If startup tray setup returns an error, the app logs it and opens a normal
window; closing that window exits. Registration runs asynchronously. If no host confirms registration, closing the last window exits. If the host disappears while no windows remain, Weld waits up to five seconds for recovery. Tray support and icon visibility depend on
the desktop. If you don't see a tray icon, use **Quit application** before
closing the last window rather than relying on tray controls.

The example uses only public Weld APIs. Startup and menu replacement both call
`Application.SetTray` on the UI thread. Window styling lives in `theme/`;
Weld loads both CSS palettes and the example uses the light controls.

`go test ./examples/tray` checks the menu and window layout without starting
Weld's event loop or connecting to a desktop or D-Bus.
