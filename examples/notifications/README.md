# Dispatch Desk: window notifications

On a supported graphical desktop, run from the repository root:

```sh
go run ./examples/notifications
```

Dispatch Desk uses `Window.Notify`, not application-owned notifications or a
tray. Opening the window sends nothing. The sample parcel is fictional, and the
app sends only the fixed demo copy when you press **Send** or **Replace**.

- **Send** submits “Ready to ship.” The status distinguishes local queuing from
  service acceptance. Acceptance is an acknowledgment, not proof that the
  desktop displayed a banner.
- **Replace** submits “In transit” through the same handle. It is enabled only
  after the service accepts the current notification.
- **Dismiss** requests withdrawal even while a send or replacement is pending.
  The example follows the service's close or failure event before allowing a
  fresh send.
- **Include an action** applies to the next Send or Replace. When included and
  supported by your desktop, **Mark reviewed** updates an in-window label. It
  does not send anything else. Unsupported actions fail; the example does not
  fall back to a second, actionless send.
- Closing the window ends its ownership and exits the example. Weld suppresses
  future callbacks and attempts to withdraw the notification; no tray or
  notification keeps the application alive.

An immediate refusal leaves the current handle unchanged. A notification
failure reported later clears it. Status messages avoid printing raw service
errors or notification content. The UI uses only public Weld APIs and embeds
its CSS, so the built binary does not need a separate theme directory.

## Headless tests

The tests use fake notification handles and public layout, paint, and input
APIs. They do not start a graphical window or contact a desktop service.

```sh
scratch=$(mktemp -d) || exit 1
trap 'rmdir "$scratch"' EXIT
env -u DISPLAY -u WAYLAND_DISPLAY \
  DBUS_SESSION_BUS_ADDRESS="unix:path=$scratch/session" \
  DBUS_SYSTEM_BUS_ADDRESS="unix:path=$scratch/system" \
  go test ./examples/notifications
```
