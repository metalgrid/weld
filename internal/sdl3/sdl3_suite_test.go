package sdl3

import (
	"os"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSDL3(t *testing.T) {
	if err := os.Setenv("SDL_VIDEODRIVER", "dummy"); err != nil {
		t.Fatal(err)
	}
	RegisterFailHandler(Fail)
	RunSpecs(t, "SDL3 Suite")
}
