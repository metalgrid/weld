#!/bin/sh
# Run from any directory. Requires Go with race support, SDL3, timeout,
# dbus-run-session, gdbus, and /usr/lib/at-spi2-registryd.
# Success prints AT_SPI_SDL_ACTION_PROOF_PASS.
set -eu
cd "$(dirname "$0")/../.."
exec timeout --kill-after=5s 90s env \
    -u DISPLAY -u WAYLAND_DISPLAY -u DBUS_SESSION_BUS_ADDRESS -u AT_SPI_BUS_ADDRESS \
    LC_ALL=C GSETTINGS_BACKEND=memory SDL_VIDEODRIVER=dummy SDL_VIDEO_DRIVER=dummy SDL_RENDER_DRIVER=software \
    dbus-run-session -- sh -eu -c '
        export AT_SPI_BUS_ADDRESS="$DBUS_SESSION_BUS_ADDRESS"
        /usr/lib/at-spi2-registryd &
        registry=$!
        trap "kill $registry 2>/dev/null || true; wait $registry 2>/dev/null || true" EXIT
        gdbus wait --session --timeout=5 org.a11y.atspi.Registry
        WELD_ATSPI_ACTION_PROOF=1 go test -race -count=1 -timeout=20s -v ./cmd/demo -run "^TestPrivateRegistryActions$"
    '
