//go:build !linux || android

package window

import (
	"context"
	"errors"
)

func openAccessibilityTransport(name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
	return accessibilityTransportOpener(func(context.Context, string, accessibilityDispatch) (accessibilityTransport, error) {
		return nil, errors.ErrUnsupported
	}).open(name, dispatch)
}
