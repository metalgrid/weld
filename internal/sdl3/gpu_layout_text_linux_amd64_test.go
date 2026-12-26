package sdl3

import (
	"errors"
	"math"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type layoutTextQueries struct {
	thread, flags, logical, drawable int
}

type fakeLayoutViewport struct {
	queries              layoutTextQueries
	offThread, minimized bool
	failDrawable         bool
	physicalHeight       int32
}

func (v *fakeLayoutViewport) platform() *Platform {
	window := new(sdl.Window)
	presenter := &gpuPresenter{window: window, paint: &gpuPaintRenderer{
		atlas: new(gpuAtlasResources),
		frame: &gpuFrame{api: gpuFrameAPI{lastError: func() string { return "injected drawable failure" }}},
	}, api: gpuPresentAPI{
		mainThread: func() bool {
			v.queries.thread++
			return !v.offThread
		},
		flags: func(*sdl.Window) sdl.WindowFlags {
			v.queries.flags++
			if v.minimized {
				return sdl.WindowMinimized
			}
			return 0
		},
		logicalSize: func(_ *sdl.Window, w, h *int32) bool {
			v.queries.logical++
			*w, *h = 100, 100
			return true
		},
		drawableSize: func(_ *sdl.Window, w, h *int32) bool {
			v.queries.drawable++
			*w, *h = 150, v.physicalHeight
			return !v.failDrawable
		},
	}}
	session := new(Session)
	return &Platform{window: window, session: session, backend: BackendGPU, gpu: &platformGPUBackend{session: session, presenter: presenter}}
}

// NewLayoutTextTestPlatform exposes the real GPU text backend with a simulated
// viewport to the external test that can import the measurement wrapper.
func NewLayoutTextTestPlatform() (*Platform, func() int) {
	v := fakeLayoutViewport{physicalHeight: 100}
	return v.platform(), func() int { return v.queries.drawable }
}

type overridingLayoutPlatform struct {
	*Platform
}

func (*overridingLayoutPlatform) MeasureText(string, string, float32) (ui.Size, error) {
	return ui.Size{Width: 42}, nil
}

func (*overridingLayoutPlatform) ShapeText(string, string, float32) (ui.TextGeometry, error) {
	return ui.TextGeometry{Size: ui.Size{Width: 73}}, nil
}

var _ = Describe("GPU layout text scale", func() {
	It("preserves text overrides on wrappers that embed a GPU platform", func() {
		v := fakeLayoutViewport{physicalHeight: 100}
		p := &overridingLayoutPlatform{Platform: v.platform()}
		Expect(WithLayoutText(p, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
			Expect(measure("one", "", 2)).To(Equal(ui.Size{Width: 42}))
			Expect(shape("two", "", 2)).To(Equal(ui.TextGeometry{Size: ui.Size{Width: 73}}))
			return nil
		})).To(Succeed())
		Expect(v.queries).To(BeZero())
	})

	It("uses the ordinary renderer paths and returns the layout error", func() {
		p := &Platform{window: new(sdl.Window), renderer: new(sdl.Renderer), backend: BackendRenderer}
		want := errors.New("test: layout failed")
		Expect(WithLayoutText(p, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
			Expect(measure("measure", "", 0)).Error().To(MatchError("sdl3: text font size must be positive"))
			Expect(shape("shape", "", 0)).Error().To(MatchError("sdl3: text font size must be positive and finite"))
			return want
		})).To(MatchError(want))
	})

	It("queries once for a pair of text services, but public metrics and presentation still query independently", func() {
		v := fakeLayoutViewport{physicalHeight: 100}
		p := v.platform()
		// These sizes fail before opening a native font, but report the scaled size.
		Expect(WithLayoutText(p, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
			Expect(v.queries).To(BeZero())
			Expect(measure("one", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			v.physicalHeight = 200
			Expect(shape("two", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			Expect(v.queries).To(Equal(layoutTextQueries{thread: 2, flags: 1, logical: 1, drawable: 1}))

			Expect(p.MeasureText("one", "", 2)).Error().To(MatchError(ContainSubstring("4 px")))
			Expect(p.ShapeText("two", "", 2)).Error().To(MatchError(ContainSubstring("4 px")))
			Expect(p.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{{Type: ui.PaintText}}, false)).Error().To(MatchError(ContainSubstring("font size")))
			Expect(measure("three", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			return nil
		})).To(Succeed())
		Expect(v.queries).To(Equal(layoutTextQueries{thread: 6, flags: 4, logical: 4, drawable: 4}))
	})

	It("retries unusable viewports and still checks the main thread and font size for every use", func() {
		v := fakeLayoutViewport{physicalHeight: 100, failDrawable: true}
		Expect(WithLayoutText(v.platform(), func(measure ui.TextMeasurer, shape ui.TextShaper) error {
			Expect(shape("\n", "", 2)).Error().To(MatchError(ui.ErrTextShapeUnsupported))
			Expect(v.queries).To(BeZero())
			Expect(measure("one", "", 2)).Error().To(MatchError(ContainSubstring("injected drawable failure")))
			v.failDrawable, v.minimized = false, true
			Expect(shape("two", "", 2)).Error().To(MatchError(ContainSubstring("without a drawable viewport")))
			v.minimized, v.physicalHeight = false, 0
			Expect(measure("one", "", 2)).Error().To(MatchError(ContainSubstring("without a drawable viewport")))
			v.physicalHeight = 100
			Expect(shape("two", "", 0)).Error().To(MatchError(ContainSubstring("positive finite pixel size")))
			v.offThread = true
			Expect(measure("one", "", 2)).Error().To(MatchError(ContainSubstring("SDL main thread")))
			v.offThread = false
			Expect(measure("one", "", float32(math.NaN()))).Error().To(MatchError(ContainSubstring("positive finite pixel size")))
			Expect(shape(strings.Repeat("a", gpuAtlasMaxUTF8+1), "", 2)).Error().To(MatchError(ui.ErrTextShapeUnsupported))
			return nil
		})).To(Succeed())
		Expect(v.queries).To(Equal(layoutTextQueries{thread: 7, flags: 4, logical: 3, drawable: 3}))
	})

	It("isolates nested layouts and expires escaped callbacks on return or panic", func() {
		v := fakeLayoutViewport{physicalHeight: 100}
		p := v.platform()
		var outer ui.TextMeasurer
		var inner ui.TextShaper
		Expect(WithLayoutText(p, func(measure ui.TextMeasurer, _ ui.TextShaper) error {
			outer = measure
			Expect(measure("outer", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			v.physicalHeight = 150
			Expect(func() {
				_ = WithLayoutText(p, func(_ ui.TextMeasurer, shape ui.TextShaper) error {
					inner = shape
					Expect(shape("inner", "", 2)).Error().To(MatchError(ContainSubstring("3 px")))
					panic("layout failed")
				})
			}).To(PanicWith("layout failed"))
			v.physicalHeight = 200
			Expect(inner("inner", "", 2)).Error().To(MatchError(ContainSubstring("4 px")))
			Expect(measure("outer", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			return nil
		})).To(Succeed())
		Expect(outer("outer", "", 2)).Error().To(MatchError(ContainSubstring("4 px")))
		Expect(WithLayoutText(p, func(_ ui.TextMeasurer, shape ui.TextShaper) error {
			Expect(shape("new layout", "", 2)).Error().To(MatchError(ContainSubstring("4 px")))
			return nil
		})).To(Succeed())
		Expect(v.queries).To(Equal(layoutTextQueries{thread: 6, flags: 5, logical: 5, drawable: 5}))
	})

	It("does not reuse scale after a device failure, backend replacement or platform close", func() {
		v := fakeLayoutViewport{physicalHeight: 100}
		p := v.platform()
		b := p.gpu.(*platformGPUBackend)
		replacement := fakeLayoutViewport{physicalHeight: 200}
		other := replacement.platform()
		Expect(WithLayoutText(p, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
			Expect(measure("first", "", 2)).Error().To(MatchError(ContainSubstring("2 px")))
			b.session.gpuError = ErrGPUDeviceFailed
			Expect(shape("failed", "", 2)).Error().To(MatchError(ErrGPUDeviceFailed))
			b.session.gpuError, b.presenter = nil, nil
			Expect(measure("closed backend", "", 2)).Error().To(MatchError(ContainSubstring("backend is closed")))
			p.window, p.gpu = other.window, other.gpu
			Expect(shape("replacement", "", 2)).Error().To(MatchError(ContainSubstring("4 px")))
			p.window, p.gpu = nil, nil
			Expect(measure("closed platform", "", 2)).Error().To(MatchError(ContainSubstring("Platform is closed")))
			Expect(shape("closed platform", "", 2)).Error().To(MatchError(ContainSubstring("Platform is closed")))
			return nil
		})).To(Succeed())
		Expect(v.queries).To(Equal(layoutTextQueries{thread: 1, flags: 1, logical: 1, drawable: 1}))
		Expect(replacement.queries).To(Equal(layoutTextQueries{thread: 1, flags: 1, logical: 1, drawable: 1}))
	})
})
