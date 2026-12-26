//go:build !linux || !amd64

package sdl3

import (
	"errors"

	"github.com/metalgrid/weld/ui"
)

// The unsupported backend never acquires a GPU device.
type sessionGPUDevice struct{}

func (*Platform) startGPU(_ string, _, _ int32) error {
	return errors.New("sdl3 gpu: hardware presentation is supported only on Linux/amd64")
}

func (*Platform) withLayoutText(func(ui.TextMeasurer, ui.TextShaper) error) (bool, error) {
	return false, nil
}
