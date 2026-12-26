#!/bin/sh
# Run from any directory on Linux. Requires Go with race support, SDL3, timeout,
# dbus-run-session, gdbus, and /usr/lib/at-spi2-registryd.
# Success prints AT_SPI_PUBLIC_WELD_PROOF_PASS and AT_SPI_MULTIWINDOW_PROOF_PASS.
set -eu
cd "$(dirname "$0")"
exec timeout --kill-after=5s 90s env \
    -u DISPLAY -u WAYLAND_DISPLAY -u DBUS_SESSION_BUS_ADDRESS -u AT_SPI_BUS_ADDRESS \
    LC_ALL=C GSETTINGS_BACKEND=memory SDL_VIDEODRIVER=dummy SDL_VIDEO_DRIVER=dummy SDL_RENDER_DRIVER=software \
    dbus-run-session -- sh -eu -c '
        export AT_SPI_BUS_ADDRESS="$DBUS_SESSION_BUS_ADDRESS"
        /usr/lib/at-spi2-registryd &
        registry=$!
        trap "kill $registry 2>/dev/null || true; wait $registry 2>/dev/null || true" EXIT
        trap "exit 1" HUP INT TERM
        gdbus wait --session --timeout=5 org.a11y.atspi.Registry
        export WELD_ATSPI_PUBLIC_PROOF=1 GORACE=halt_on_error=1
        go run -race ./testdata/private-registry-proof
        go run -race ./testdata/private-registry-proof --multiwindow
    '
