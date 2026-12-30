//go:build !linux || android

package picker

import "context"

// Pick returns ErrUnavailable on platforms without the Linux portal transport.
func Pick(ctx context.Context, parent string, directory bool) (string, error) {
	return "", ErrUnavailable
}
