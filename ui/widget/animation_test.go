package widget_test

import (
	"strings"
	"testing/fstest"
	"time"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File theme keyframes", func() {
	const pulse = `@keyframes pulse { from { color: #000; } to { color: #fff; } }`
	var button *widget.Button
	var files fstest.MapFS
	var frame motion.Frame
	var ctx *ui.LayoutContext
	var limits ui.Constraints
	t0 := time.Unix(100, 0)

	load := func(base string) *widget.FileTheme {
		ginkgo.GinkgoHelper()
		files["base"] = &fstest.MapFile{Data: []byte(base)}
		theme, err := widget.LoadThemeFS(files, "base", "light", "dark", button)
		Expect(err).NotTo(HaveOccurred())
		return theme
	}
	draw := func(offset time.Duration) (*ui.PaintContext, time.Time) {
		ginkgo.GinkgoHelper()
		frame.Begin(t0.Add(offset), frame.Reduced)
		_, err := button.Layout(ctx, limits)
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		paint.EnableAccessibilityBounds()
		button.Paint(paint)
		wake := frame.Deadline()
		frame.Commit()
		return paint, wake
	}
	text := func(paint *ui.PaintContext, value string) ui.PaintCommand {
		ginkgo.GinkgoHelper()
		for _, c := range paint.Commands() {
			if c.Text == value && c.Type == ui.PaintText {
				return c
			}
		}
		ginkgo.Fail("missing text run " + value)
		return ui.PaintCommand{}
	}
	gray := func(ms int) (uint8, time.Time) {
		ginkgo.GinkgoHelper()
		paint, wake := draw(time.Duration(ms) * time.Millisecond)
		return text(paint, "Save").Color.R, wake
	}
	ginkgo.BeforeEach(func() {
		button = widget.NewButton("save", "Save", widget.DefaultStyle(), func() {})
		files = fstest.MapFS{"light": {}, "dark": {}}
		frame = motion.Frame{}
		ctx = &ui.LayoutContext{}
		motion.Bind(ctx, &frame)
		limits = ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
	})

	ginkgo.It("starts at presentation, uses elapsed time across gaps, and stays idle when finished", func() {
		theme := load(pulse + `button{color:#333;animation:pulse 100ms linear 10ms 2}`)
		// An abandoned layout must not start the animation.
		frame.Begin(t0.Add(-time.Hour), false)
		_, err := button.Layout(ctx, limits)
		Expect(err).NotTo(HaveOccurred())
		ink, wake := gray(0)
		Expect(ink).To(Equal(uint8(51)))
		Expect(wake).To(Equal(t0.Add(10 * time.Millisecond)))
		ink, _ = gray(160)
		Expect(ink).To(Equal(uint8(128)))
		normal, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(normal.TextColor.R).To(Equal(uint8(51)))
		_, err = button.LayoutResolved(ctx, limits, normal)
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		button.Paint(paint)
		Expect(text(paint, "Save").Color.R).To(Equal(uint8(51)))
		for _, ms := range []int{210, 220, 100000} {
			ink, wake = gray(ms)
			Expect(ink).To(Equal(uint8(51)))
			Expect(wake.IsZero()).To(BeTrue())
		}
	})

	ginkgo.It("preserves equivalent palette activations and rolls back an invalid inactive palette", func() {
		files["dark"].Data = []byte(`@keyframes pulse {100%{text-color:#ffffff} 0%{color:#000000}} button{color:#777;animation:pulse .1s LINEAR 0ms 1}`)
		theme := load(pulse + `button{color:#333;animation:pulse 100ms linear}`)
		gray(0)
		original := files["dark"].Data
		files["dark"].Data = []byte(`button{animation:missing 1s}`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("undefined keyframes")))
		ink, _ := gray(40)
		Expect(ink).To(Equal(uint8(102)))
		Expect(theme.SetDark(true)).To(Succeed())
		ink, _ = gray(60)
		Expect(ink).To(Equal(uint8(153)))
		ink, wake := gray(100)
		Expect(ink).To(Equal(uint8(119)))
		Expect(wake.IsZero()).To(BeTrue())
		Expect(theme.SetDark(false)).To(Succeed())
		ink, wake = gray(120)
		Expect(ink).To(Equal(uint8(51)))
		Expect(wake.IsZero()).To(BeTrue())
		files["dark"].Data = original
		Expect(theme.Reload()).To(Succeed())
		ink, wake = gray(130)
		Expect(ink).To(BeZero())
		Expect(wake.IsZero()).To(BeFalse())
	})

	ginkgo.It("activates on a changed palette definition and suppresses canceled playback until reactivation", func() {
		files["dark"].Data = []byte(`@keyframes pulse {from{color:#555}to{color:#fff}}`)
		theme := load(pulse + `button{color:#333} button:hover{animation:pulse 100ms linear infinite}`)
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		gray(0)
		Expect(theme.SetDark(true)).To(Succeed())
		ink, _ := gray(25)
		Expect(ink).To(Equal(uint8(85)))
		for _, tc := range []struct {
			ms      int
			reduced bool
		}{{50, true}, {60, false}, {300, false}} {
			frame.Reduced = tc.reduced
			ink, wake := gray(tc.ms)
			Expect(ink).To(Equal(uint8(51)))
			Expect(wake.IsZero()).To(BeTrue())
		}
		button.SetStateMetadata(ui.StateMetadata{})
		gray(310)
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		ink, wake := gray(320)
		Expect(ink).To(Equal(uint8(85)))
		Expect(wake.IsZero()).To(BeFalse())
		ink, _ = gray(870)
		Expect(ink).To(Equal(uint8(170)))
	})

	ginkgo.DescribeTable("gives conflicting paint back immediately while unrelated transitions keep running",
		func(cancel bool) {
			load(`@keyframes pulse{from{color:#555}to{color:#aaa}}
button{color:#000;background-color:#000;transition:color 300ms linear,background-color 300ms linear}
button:hover{color:#fff;background-color:#fff;animation:pulse 100ms linear 20ms}
button:hover:focus{animation:none}`)
			gray(0)
			button.SetStateMetadata(ui.StateMetadata{Hover: true})
			gray(10)
			ink, _ := gray(25)
			Expect(ink).To(Equal(uint8(13)), "normal transition is visible during delay")
			ink, _ = gray(30)
			Expect(ink).To(Equal(uint8(85)))
			stop, background := 130*time.Millisecond, uint8(102)
			if cancel {
				button.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true})
				stop, background = 70*time.Millisecond, 51
			}
			p, wake := draw(stop)
			Expect(text(p, "Save").Color.R).To(Equal(uint8(255)), "must not run a color transition under or after keyframes")
			Expect(p.Commands()).To(ContainElement(HaveField("Color", ui.Color{R: background, G: background, B: background, A: 255})))
			Expect(wake.IsZero()).To(BeFalse())
			_, wake = gray(310)
			Expect(wake.IsZero()).To(BeTrue())
		},
		ginkgo.Entry("finite completion", false),
		ginkgo.Entry("explicit none", true),
	)

	ginkgo.It("rejects an oversized keyframe radius in an inactive palette without replacing playback", func() {
		files["dark"].Data = []byte(`button{color:#777}`)
		theme := load(pulse + `button{color:#333;animation:pulse 100ms linear}`)
		gray(0)
		files["dark"].Data = []byte(`:root{--bad:65px} @keyframes round{from{border-radius:0}to{border-radius:var(--bad)}} button{animation:round 1s}`)
		Expect(theme.Reload()).To(MatchError(And(ContainSubstring("dark:1:"), ContainSubstring("invalid border radius"))))
		ink, _ := gray(40)
		Expect(ink).To(Equal(uint8(102)), "failed reload must not restart playback")
		Expect(theme.SetDark(true)).To(Succeed())
		ink, wake := gray(100)
		Expect(ink).To(Equal(uint8(119)))
		Expect(wake.IsZero()).To(BeTrue())
	})

	ginkgo.It("restores normal paint when delay was presented but playback elapsed between frames", func() {
		load(`@keyframes pulse{from{color:#555}to{color:#aaa}}
button{color:#000;background-color:#000;transition:color 1s linear,background-color 1s linear}
button:hover{color:#fff;background-color:#fff;animation:pulse 10ms linear 20ms}`)
		gray(-1)
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		ink, wake := gray(0)
		Expect(ink).To(BeZero())
		Expect(wake.IsZero()).To(BeFalse())
		for _, tc := range []struct {
			ms         int
			background uint8
		}{{100, 26}, {200, 51}} {
			p, wake := draw(time.Duration(tc.ms) * time.Millisecond)
			Expect(text(p, "Save").Color.R).To(Equal(uint8(255)))
			Expect(p.Commands()).To(ContainElement(HaveField("Color", ui.Color{R: tc.background, G: tc.background, B: tc.background, A: 255})))
			Expect(wake.IsZero()).To(BeFalse())
		}
		_, wake = gray(1000)
		Expect(wake.IsZero()).To(BeTrue())
	})

	ginkgo.It("paints an animated Button layer without changing the plain caption bounds", func() {
		ctx.Measure = func(s, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 8 * float32(utf8.RuneCountInString(s)), Height: 10}, nil
		}
		limits.Max.Width = 29
		load(`button{padding:2px}
@keyframes pulse{from{background-color:#f00}to{background-color:#00f}}
button::part(top){animation:pulse 100ms linear 20ms}`)
		p, wake := draw(0)
		label := text(p, "Save")
		box, ok := p.AccessibilityBounds(button.ID())
		Expect(ok).To(BeTrue())
		Expect(wake).To(Equal(t0.Add(20 * time.Millisecond)))
		p, wake = draw(70 * time.Millisecond)
		Expect(text(p, "Save")).To(Equal(label))
		bounds, ok := p.AccessibilityBounds(button.ID())
		Expect(ok).To(BeTrue())
		Expect(bounds).To(Equal(box))
		Expect(p.Commands()).To(ContainElement(And(HaveField("Type", ui.PaintGradient), HaveField("Gradient.From", ui.Color{R: 128, B: 128, A: 255}))))
		Expect(wake.IsZero()).To(BeFalse())
		p, wake = draw(120 * time.Millisecond)
		Expect(text(p, "Save")).To(Equal(label))
		Expect(p.Commands()).NotTo(ContainElement(HaveField("Type", ui.PaintGradient)))
		Expect(wake.IsZero()).To(BeTrue())
	})

	ginkgo.It("keeps the plain input caret position when sampled layers become visible", func() {
		state := widget.NewTextState()
		state.SetText("Choice")
		input := widget.NewInputBox("choice", state, widget.DefaultStyle(), nil)
		input.SetStateMetadata(ui.StateMetadata{Focus: true})
		limits.Max.Width = 13 // Narrower than twice the legacy padding.
		files["base"] = &fstest.MapFile{Data: []byte(`@keyframes pulse{from{background-color:#f00}to{background-color:#00f}}
input::part(top){animation:pulse 100ms linear 20ms}`)}
		_, err := widget.LoadThemeFS(files, "base", "light", "dark", input)
		Expect(err).NotTo(HaveOccurred())
		for _, ms := range []int{0, 70, 120} {
			frame.Begin(t0.Add(time.Duration(ms)*time.Millisecond), false)
			Expect(input.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
			p := ui.NewPaintContext(ui.Point{})
			input.Paint(p)
			area, ok := p.TextInputArea(input.ID())
			Expect(ok).To(BeTrue())
			Expect(area.Cursor).To(Equal(float32(6.5)), "at %dms", ms)
			if ms == 70 {
				Expect(p.Commands()).To(ContainElement(HaveField("Type", ui.PaintGradient)))
			}
			frame.Commit()
		}
	})

	ginkgo.It("paints an animated Slider thumb radius without changing its plain bounds", func() {
		style := widget.DefaultStyle()
		style.BorderRadius = 0
		slider := widget.NewSlider("choice", widget.NewSliderState(), 0, 1, .1, style, nil)
		limits.Max = ui.Size{Width: 60, Height: 12}
		files["base"] = &fstest.MapFile{Data: []byte(`@keyframes pulse{from{border-radius:0px}to{border-radius:8px}}
slider::part(thumb){animation:pulse 100ms linear 20ms}`)}
		_, err := widget.LoadThemeFS(files, "base", "light", "dark", slider)
		Expect(err).NotTo(HaveOccurred())
		for _, ms := range []int{0, 70, 120} {
			frame.Begin(t0.Add(time.Duration(ms)*time.Millisecond), false)
			Expect(slider.Layout(ctx, limits)).To(Equal(limits.Max))
			p := ui.NewPaintContext(ui.Point{})
			slider.Paint(p)
			thumb := p.Commands()[len(p.Commands())-1]
			Expect(thumb.Rect).To(Equal(ui.Rect{X: 8, Y: -2, Width: 16, Height: 16}), "at %dms", ms)
			if ms == 70 {
				Expect(thumb.RoundedRect.Radius).To(Equal(float32(4)))
			}
			frame.Commit()
		}
	})

	ginkgo.DescribeTable("paints a delayed mark without changing the plain control's bounds",
		func(kind, mark string, control ui.Element, normal ui.Color) {
			files["base"] = &fstest.MapFile{Data: []byte(`@keyframes markPulse{from{background-color:#f00}to{background-color:#00f}} ` + kind + `::part(mark){animation:markPulse 100ms linear 20ms}`)}
			_, err := widget.LoadThemeFS(files, "base", "light", "dark", control)
			Expect(err).NotTo(HaveOccurred())
			paint := func(ms int) (ui.Size, ui.PaintCommand, ui.PaintCommand, time.Time) {
				ginkgo.GinkgoHelper()
				frame.Begin(t0.Add(time.Duration(ms)*time.Millisecond), false)
				size, err := control.Layout(ctx, limits)
				Expect(err).NotTo(HaveOccurred())
				p := ui.NewPaintContext(ui.Point{})
				control.Paint(p)
				wake := frame.Deadline()
				frame.Commit()
				ink := p.Commands()[1] // Switch thumb follows the track.
				if mark != "" {
					ink = text(p, mark)
				}
				return size, text(p, "Choice"), ink, wake
			}
			size, label, base, wake := paint(0)
			Expect(base.Color).To(Equal(normal))
			Expect(wake).To(Equal(t0.Add(20 * time.Millisecond)))
			for _, tc := range []struct {
				ms    int
				color ui.Color
			}{{20, ui.Color{R: 255, A: 255}}, {70, ui.Color{R: 128, B: 128, A: 255}}, {120, normal}} {
				nextSize, nextLabel, nextMark, wake := paint(tc.ms)
				Expect(nextSize).To(Equal(size))
				Expect(nextLabel).To(Equal(label))
				Expect(nextMark.Rect).To(Equal(base.Rect))
				Expect(nextMark.Color).To(Equal(tc.color))
				Expect(wake.IsZero()).To(Equal(tc.ms == 120))
			}
		},
		ginkgo.Entry("checkbox", "checkbox:checked", "x", func() ui.Element {
			state := widget.NewCheckboxState()
			state.SetChecked(true)
			return widget.NewCheckbox("choice", "Choice", state, widget.DefaultStyle(), nil)
		}(), widget.DefaultStyle().TextColor),
		ginkgo.Entry("radio", "radio:checked", "●", func() ui.Element {
			state := widget.NewRadioGroupState()
			state.Select("choice")
			return widget.NewRadio("choice", state, "Choice", widget.DefaultStyle(), nil)
		}(), widget.DefaultStyle().SelectionColor),
		ginkgo.Entry("switch", "switch", "", widget.NewSwitch("choice", "Choice", widget.NewSwitchState(), widget.DefaultStyle(), nil), widget.DefaultStyle().TextColor),
	)

	ginkgo.It("schedules backdrop playback only while a centered overlay is presented", func() {
		host := widget.NewOverlayHost("host", nil, widget.Overlay{ID: "dialog", Content: widget.NewLabel("message", "Dialog", widget.DefaultStyle())})
		files["base"] = &fstest.MapFile{Data: []byte(`@keyframes dim{from{background-color:#00000020}to{background-color:#00000060}}
                    overlay-host::part(backdrop){animation:dim 100ms linear infinite}`)}
		_, err := widget.LoadThemeFS(files, "base", "light", "dark", host)
		Expect(err).NotTo(HaveOccurred())
		drawHost := func(ms int) ([]ui.PaintCommand, time.Time) {
			ginkgo.GinkgoHelper()
			frame.Begin(t0.Add(time.Duration(ms)*time.Millisecond), false)
			Expect(host.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
			p := ui.NewPaintContext(ui.Point{})
			host.Paint(p)
			wake := frame.Deadline()
			frame.Commit()
			return p.Commands(), wake
		}
		commands, wake := drawHost(0)
		Expect(commands).To(BeEmpty())
		Expect(wake.IsZero()).To(BeTrue())
		handle, err := host.Show("dialog")
		Expect(err).NotTo(HaveOccurred())
		commands, wake = drawHost(10)
		Expect(commands[0].Color.A).To(Equal(uint8(0x20)))
		Expect(wake.IsZero()).To(BeFalse())
		commands, wake = drawHost(60)
		Expect(commands[0].Color.A).To(Equal(uint8(0x40)))
		Expect(wake.IsZero()).To(BeFalse())
		Expect(handle.Close()).To(BeTrue())
		commands, wake = drawHost(70)
		Expect(commands).To(BeEmpty())
		Expect(wake.IsZero()).To(BeTrue())
		_, err = host.Show("dialog")
		Expect(err).NotTo(HaveOccurred())
		commands, wake = drawHost(80)
		Expect(commands[0].Color.A).To(Equal(uint8(0x20)), "a newly presented backdrop starts fresh")
		Expect(wake.IsZero()).To(BeFalse())
	})

	ginkgo.It("keeps icon layout stable and restores its inherited paint on both compilation paths", func() {
		for _, emptyRules := range []string{"", strings.Repeat(strings.Repeat("x,", 63)+"x{}\n", 257)} {
			frame = motion.Frame{}
			button.SetIcon("", '+')
			button.SetStateMetadata(ui.StateMetadata{})
			load(emptyRules + `
button {color:#456}
@keyframes fade {from{color:transparent}to{color:#f00}}
button:hover::part(icon){animation:fade 100ms linear infinite}
`)
			p, _ := draw(0)
			caption := text(p, "Save").Rect
			bounds, ok := p.AccessibilityBounds(button.ID())
			Expect(ok).To(BeTrue())
			Expect(text(p, "+").Color.G).To(Equal(uint8(85)))
			for _, tc := range []struct {
				ms    int
				hover bool
			}{{10, true}, {60, true}, {75, false}} {
				button.SetStateMetadata(ui.StateMetadata{Hover: tc.hover})
				p, wake := draw(time.Duration(tc.ms) * time.Millisecond)
				Expect(text(p, "Save").Rect).To(Equal(caption))
				box, ok := p.AccessibilityBounds(button.ID())
				Expect(ok).To(BeTrue())
				Expect(box).To(Equal(bounds))
				if tc.ms == 60 {
					Expect(text(p, "+").Color).To(Equal(ui.Color{R: 255, A: 128}))
				}
				if !tc.hover {
					Expect(wake.IsZero()).To(BeTrue())
					Expect(text(p, "+").Color.G).To(Equal(uint8(85)))
				}
			}
		}
	})
})
