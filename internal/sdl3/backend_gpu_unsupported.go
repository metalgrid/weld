//go:build !linux || !amd64

package sdl3

import "errors"

func (*Platform) startGPU(_ string, _, _ int32) error {
	return errors.New("sdl3 gpu: hardware presentation is supported only on Linux/amd64")
}
