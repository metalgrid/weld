package main

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDemo(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Demo Suite")
}

var _ = Describe("demo frame waiting", func() {
	It("times out while hidden, captures after showing, and handles a queued quit", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		platform, err := sdl3.NewPlatform("demo frame waiting", 160, 120)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(platform.Close()).To(Succeed()) }()
		windows := sdl.GetWindows()
		Expect(windows).To(HaveLen(1))
		window := windows[0]
		d := &demo{
			platform: platform,
			content:  widget.NewLabel("test", "Capture", widget.DefaultStyle()),
		}

		Expect(sdl.HideWindow(window)).To(BeTrue())
		frame, err := d.waitForFrame(true, 2*frameDelay, nil)
		Expect(err).To(MatchError(ContainSubstring("no frame presented within")))
		Expect(frame).To(Equal(sdl3.FrameResult{}))
		Expect(d.viewport).To(Equal(ui.Size{}), "a hidden window must skip layout")

		Expect(sdl.ShowWindow(window)).To(BeTrue())
		frame, err = d.waitForFrame(true, frameTimeout, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(frame.Presented).To(BeTrue())
		Expect(frame.Screenshot).NotTo(BeNil())
		Expect(d.viewport).To(Equal(ui.Size{Width: 160, Height: 120}))

		Expect(sdl.HideWindow(window)).To(BeTrue())
		var quit sdl.Event
		(*sdl.QuitEvent)(unsafe.Pointer(&quit)).Type = sdl.EventQuit
		Expect(sdl.PushEvent(&quit)).To(BeTrue())
		frame, err = d.waitForFrame(false, frameTimeout, nil)
		Expect(err).To(MatchError("demo: window closed while waiting for a frame"))
		Expect(frame).To(Equal(sdl3.FrameResult{}))
	})
})

// skipEditorDraw defers one presentation. The retry uses the real renderer.
type skipEditorDraw struct {
	*sdl3.Platform
	onSkip func()
}

func (p *skipEditorDraw) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	if p.onSkip != nil {
		p.onSkip()
		p.onSkip = nil
		return sdl3.FrameResult{}, nil
	}
	return p.Platform.DrawFrame(clear, commands, capture)
}

var _ = Describe("demo editor smoke", func() {
	It("presents the app preedit fixture even when a native focus loss is queued", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		GinkgoT().Setenv("SDL_VIDEODRIVER", "dummy")
		platform, err := sdl3.NewPlatform("demo editor smoke", 640, 480)
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(platform.Close()).To(Succeed()) }()
		windows := sdl.GetWindows()
		Expect(windows).To(HaveLen(1))
		window := windows[0]

		d := &demo{platform: platform}
		Expect(d.prepare("light", "", "inputs")).To(Succeed())
		Expect(d.frame()).To(Succeed())
		Expect(d.click("input", ui.Point{X: 10, Y: 10})).To(Succeed())
		committed := strings.Repeat("w", 600) + "INPUT"
		Expect(d.route(ui.Event{Type: ui.EventTextInput, Text: committed})).To(Succeed())

		queueFocus := func(typ sdl.EventType) {
			var raw sdl.Event
			focus := (*sdl.WindowEvent)(unsafe.Pointer(&raw))
			focus.Type, focus.WindowID = typ, sdl.GetWindowID(window)
			Expect(sdl.PushEvent(&raw)).To(BeTrue())
		}
		queueFocus(sdl.EventWindowFocusGained)
		Expect(d.frame()).To(Succeed())
		Expect(sdl.TextInputActive(window)).To(BeTrue())
		queueFocus(sdl.EventWindowFocusLost)
		Expect(d.smokeLongPreedit()).To(Succeed())
		Expect(sdl.TextInputActive(window)).To(BeFalse())
		Expect(d.inputState.Text()).To(Equal(committed))

		// Blur after staging must still cancel composition. A skipped draw
		// gives the next native drain a chance to deliver that focus loss.
		queueFocus(sdl.EventWindowFocusGained)
		Expect(d.frame()).To(Succeed())
		Expect(sdl.TextInputActive(window)).To(BeTrue())
		d.platform = &skipEditorDraw{Platform: platform, onSkip: func() { queueFocus(sdl.EventWindowFocusLost) }}
		Expect(d.smokeLongPreedit()).To(MatchError(And(
			ContainSubstring("editor display window was not visible in the presented frame"),
			ContainSubstring("presented=true attempts=2 matchingPaint=false"),
			ContainSubstring("focusLosses=1 blurCancels=1"),
		)))
		Expect(sdl.TextInputActive(window)).To(BeFalse())
		Expect(d.inputState.Text()).To(Equal(committed))
		d.platform = platform
		Expect(d.smokeEditorPaint(editorSmokeFrame{
			focus: "input", owner: "input", want: strings.Repeat("w", 251) + "INPUT", forbidden: "INPUTppppp",
		})).To(Succeed())

		// A failed paint check must give context without quoting any fixture data.
		Expect(d.smokeEditorPaint(editorSmokeFrame{
			focus: "private-focus-id", owner: "private-owner-id", want: "private-expected-text", forbidden: "INPUT",
		})).To(MatchError(And(
			ContainSubstring("private fixture text reached paint"),
			ContainSubstring("backend=renderer viewport=640x480 presented=true attempts=1"),
			Not(ContainSubstring("videoDriver=")), Not(ContainSubstring("nativeFocus=")), Not(ContainSubstring("nativeTextInputActive=")),
			ContainSubstring("focused=true fixtureFocus=false textOwner=true fixtureOwner=false"),
			Not(ContainSubstring("private-focus-id")), Not(ContainSubstring("private-owner-id")),
			Not(ContainSubstring("private-expected-text")), Not(ContainSubstring("INPUT")),
		)))

		Expect(platform.Close()).To(Succeed())
		Expect(d.smokeEditorPaint(editorSmokeFrame{})).To(MatchError(And(
			ContainSubstring("frame size: sdl3: Platform is closed"),
			ContainSubstring("backend=renderer"),
			ContainSubstring("presented=false attempts=1"),
		)))
	})
})

var _ = Describe("demo typography", func() {
	It("keeps its controls and previews the selected embedded face and size", func() {
		d := &demo{}
		Expect(d.prepare("light", "", "typography")).To(Succeed())
		controls := make(map[ui.ID]ui.Element)
		for _, element := range d.elements {
			controls[element.ID()] = element
		}
		for _, id := range []ui.ID{"typography-panel", "typography-instruction", "font-label", "font", "size-label", "size", "preview"} {
			Expect(controls).To(HaveKey(id))
		}
		panel := controls["typography-panel"]
		checkPreview := func(label, sizeLabel, face string, size float32) {
			_, err := panel.Layout(&ui.LayoutContext{}, ui.Constraints{Max: ui.Size{Width: 640, Height: 480}})
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			panel.Paint(paint)
			text := make(map[string]ui.PaintCommand)
			for _, cmd := range paint.Commands() {
				if cmd.Type == ui.PaintText {
					text[cmd.Text] = cmd
				}
			}
			Expect(text).To(HaveKey(label))
			Expect(text).To(HaveKey(sizeLabel))
			Expect(text["Live preview"].FontPath).To(Equal(face))
			Expect(text["Live preview"].FontSize).To(Equal(size))
		}

		checkPreview("Go Regular", "16 pt", sdl3.GoRegularFontIdentifier, 16)
		Expect(controls["font"].HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Target: "font", Key: "ArrowDown"})).To(BeTrue())
		checkPreview("Go Mono", "16 pt", sdl3.GoMonoFontIdentifier, 16)
		Expect(controls["size"].HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Target: "size", Key: "ArrowDown"})).To(BeTrue())
		checkPreview("Go Mono", "24 pt", sdl3.GoMonoFontIdentifier, 24)
		preview := controls["preview"].(*previewLabel)
		frozen, err := d.fileTheme.HostStyle(preview.Label)
		Expect(err).NotTo(HaveOccurred())
		Expect(frozen.FontPath).To(Equal(sdl3.GoRegularFontIdentifier))
		Expect(frozen.FontSize).To(Equal(float32(16)))
	})
})

var _ = Describe("demo window dimensions", func() {
	d := &demo{}

	It("defaults to 1024 by 720", func() {
		Expect(windowWidth).To(Equal(1024))
		Expect(windowHeight).To(Equal(720))
	})

	DescribeTable("accepts reproducible demo sizes",
		func(width, height int) {
			Expect(d.validateDimensions(width, height)).To(Succeed())
		},
		Entry("compact", 640, 480),
		Entry("default", 1024, 720),
	)

	DescribeTable("rejects invalid or excessive dimensions",
		func(width, height int, message string) {
			Expect(d.validateDimensions(width, height)).To(MatchError(ContainSubstring(message)))
		},
		Entry("zero width", 0, 480, "demo: width must be positive"),
		Entry("negative height", 640, -1, "demo: height must be positive"),
		Entry("excessive width", maxDimension+1, 720, "demo: width must not exceed"),
		Entry("excessive height", 1024, maxDimension+1, "demo: height must not exceed"),
	)

	It("reports independent dimension errors together", func() {
		err := d.validateDimensions(0, maxDimension+1)
		Expect(err).To(MatchError(And(
			ContainSubstring("demo: width must be positive"),
			ContainSubstring("demo: height must not exceed"),
		)))
	})
})
