#!/bin/sh
# Run this script from any directory to verify registration and live wire calls
# with an independent gdbus client. Success prints AT_SPI_PRIVATE_PROOF_PASS.
# Requires dbus-run-session, gdbus, /usr/lib/at-spi2-registryd, and Go.
# Never reuse the caller's session or accessibility bus.
set -eu
cd "$(dirname "$0")/../.."
exec env -u DISPLAY -u WAYLAND_DISPLAY -u DBUS_SESSION_BUS_ADDRESS -u AT_SPI_BUS_ADDRESS \
    GSETTINGS_BACKEND=memory dbus-run-session -- sh -eu -c '
        export AT_SPI_BUS_ADDRESS="$DBUS_SESSION_BUS_ADDRESS"
        /usr/lib/at-spi2-registryd &
        registry=$!
        trap "kill $registry 2>/dev/null || true; wait $registry 2>/dev/null || true" EXIT
        gdbus wait --session --timeout=5 org.a11y.atspi.Registry
        WELD_ATSPI_PRIVATE_PROOF=1 go test -count=1 -timeout=20s -v ./internal/atspi -run "^TestPrivateRegistry$"
    '
