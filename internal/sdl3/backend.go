package sdl3

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/ui"
)

// ErrGPUDeviceFailed marks a terminal GPU failure. The application must
// shut down the Session rather than retry with a new device or renderer.
var ErrGPUDeviceFailed = errors.New("sdl3 gpu: session device failed")

// Backend selects how a Platform draws frames.
type Backend string

const (
	// BackendRenderer uses the SDL renderer, like NewPlatform.
	BackendRenderer Backend = "renderer"
	// BackendGPU requires hardware Vulkan on Linux/amd64 with Wayland and SDL 3.4+.
	// GPU frames support solid and rounded rectangles, two-stop gradients,
	// outward shadows, and embedded text and icons. Use NineSlice skins, not file-based NineTile commands.
	BackendGPU Backend = "gpu"
	// BackendAuto tries BackendGPU first and falls back only during startup.
	BackendAuto Backend = "auto"
)

func (b Backend) validate() error {
	switch b {
	case BackendRenderer, BackendGPU, BackendAuto:
		return nil
	default:
		return fmt.Errorf("sdl3: unknown rendering backend %q", b)
	}
}

// Backend reports the backend selected at startup, never BackendAuto.
func (p *Platform) Backend() Backend { return p.backend }

// FallbackReason returns the GPU startup error if BackendAuto selected the
// SDL renderer. It is nil for explicit selections and successful GPU startup.
func (p *Platform) FallbackReason() error { return p.fallback }

// platformGPU keeps Linux/amd64 GPU handles out of the platform-neutral code.
type platformGPU interface {
	drawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (FrameResult, error)
	measureText(text, fontPath string, fontSize float32) (ui.Size, error)
	shapeText(text, fontPath string, fontSize float32) (ui.TextGeometry, error)
	close() error
}

type textPlatform interface {
	MeasureText(string, string, float32) (ui.Size, error)
	ShapeText(string, string, float32) (ui.TextGeometry, error)
}

// WithLayoutText supplies paired text services for one synchronous layout on
// the platform's owning thread. A GPU platform can share its drawable scale
// for that call only. Escaped callbacks and other platforms use ordinary text
// methods. Wrappers must opt in explicitly so embedding a Platform does not
// bypass their text methods.
func WithLayoutText(p textPlatform, layout func(ui.TextMeasurer, ui.TextShaper) error) error {
	switch scoped := p.(type) {
	case *Platform:
		if used, err := scoped.withLayoutText(layout); used {
			return err
		}
	case interface {
		WithScopedLayoutText(func(ui.TextMeasurer, ui.TextShaper) error) error
	}:
		return scoped.WithScopedLayoutText(layout)
	}
	return layout(p.MeasureText, p.ShapeText)
}
