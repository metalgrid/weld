//go:build linux && !android

package window

import (
	"context"

	"github.com/metalgrid/weld/internal/atspi"
)

func openAccessibilityTransport(name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
	return accessibilityTransportOpener(openATSPITransport).open(name, dispatch)
}

// openATSPITransport bounds bus I/O with the startup context. The bridge may
// spend additional time cleaning up a failed registration.
func openATSPITransport(ctx context.Context, name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
	bridge, err := atspi.OpenWithActionHandoff(ctx, name, dispatch)
	if err != nil {
		return nil, err
	}
	return bridge, nil
}
