package widget

import (
	"math"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("ProgressState", func() {
	ginkgo.It("starts at zero, can be reset, and treats nil as empty", func() {
		var zero ProgressState
		for _, state := range []*ProgressState{&zero, NewProgressState()} {
			Expect(state.Value()).To(BeZero())
			state.SetValue(0.75)
			Expect(state.Value()).To(Equal(float32(0.75)))
			state.SetValue(0)
			Expect(state.Value()).To(BeZero())
		}

		var absent *ProgressState
		absent.SetValue(1)
		Expect(absent.Value()).To(BeZero())
	})

	ginkgo.DescribeTable("normalizes updates like static progress bars",
		func(value, want float32) {
			state := NewProgressState()
			state.SetValue(0.5)
			state.SetValue(value)
			Expect(state.Value()).To(Equal(want))
			Expect(state.Value()).To(Equal(NewProgressBar("static", value, DefaultStyle()).Value()))
		},
		ginkgo.Entry("negative", float32(-1), float32(0)),
		ginkgo.Entry("excessive", float32(2), float32(1)),
		ginkgo.Entry("NaN", float32(math.NaN()), float32(0)),
		ginkgo.Entry("negative infinity", float32(math.Inf(-1)), float32(0)),
		ginkgo.Entry("positive infinity", float32(math.Inf(1)), float32(1)),
	)
})

var _ = ginkgo.Describe("ProgressBar", func() {
	ginkgo.It("repaints shared progress and resets the fill without layout or input handling", func() {
		state := NewProgressState()
		style := DefaultStyle()
		style.Padding = 0
		first := NewProgressBarWithState("first", state, style)
		second := NewProgressBarWithState("second", state, style)
		absent := NewProgressBarWithState("absent", nil, style)
		for _, tc := range []struct {
			bar   *ProgressBar
			width float32
		}{{first, 80}, {second, 100}, {absent, 80}} {
			size := ui.Size{Width: tc.width, Height: 10}
			Expect(tc.bar.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
			Expect(hostPaintCommands(tc.bar)).To(HaveLen(1))
		}

		state.SetValue(0.5)
		for _, bar := range []*ProgressBar{first, second} {
			Expect(bar.Value()).To(Equal(float32(0.5)))
			Expect(bar.HandleEvent(nil, ui.Event{Type: ui.EventPointerUp, Target: bar.ID()})).To(BeFalse())
			Expect(bar.HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Target: bar.ID(), Key: "End"})).To(BeFalse())
		}
		Expect(state.Value()).To(Equal(float32(0.5)))
		Expect(hostPaintCommands(first)).To(HaveLen(2))
		Expect(hostPaintCommands(first)[1].Rect.Width).To(Equal(float32(40)))
		Expect(hostPaintCommands(second)).To(HaveLen(2))
		Expect(hostPaintCommands(second)[1].Rect.Width).To(Equal(float32(50)))
		Expect(absent.Value()).To(BeZero())
		Expect(hostPaintCommands(absent)).To(HaveLen(1))

		state.SetValue(0)
		for _, bar := range []*ProgressBar{first, second} {
			Expect(bar.Value()).To(BeZero())
			Expect(hostPaintCommands(bar)).To(HaveLen(1))
		}
	})

	ginkgo.It("retains its CSS attachment and live value in both palettes", func() {
		state := NewProgressState()
		state.SetValue(0.25)
		bar := NewProgressBarWithState("loading", state, DefaultStyle())
		bar.SetStyleClasses("job")
		paths := newFileThemePaths(`
			progress-bar#loading.job { width: 80px; height: 10px; padding: 0; }
		`, `
			progress-bar#loading.job::part(track) { background-color: #123; }
			progress-bar#loading.job::part(range) { background-color: #456; }
		`, `
			progress-bar#loading.job::part(track) { background-color: #789; }
			progress-bar#loading.job::part(range) { background-color: #abc; }
		`)
		theme, err := paths.load(bar)
		Expect(err).NotTo(HaveOccurred())
		attachment := bar.hostBinding
		Expect(attachment).NotTo(BeNil())
		constraints := ui.Constraints{Max: ui.Size{Width: 150, Height: 50}}
		checkPaint := func(width float32, trackColor, fillColor ui.Color) {
			ginkgo.GinkgoHelper()
			Expect(bar.ID()).To(Equal(ui.ID("loading")))
			Expect(bar.hostBinding).To(BeIdenticalTo(attachment))
			commands := hostPaintCommands(bar)
			Expect(commands).To(HaveLen(2))
			Expect(commands[0].Color).To(Equal(trackColor))
			Expect(commands[1].Color).To(Equal(fillColor))
			Expect(commands[1].Rect).To(Equal(ui.Rect{Width: width, Height: 10}))
		}

		Expect(bar.Layout(nil, constraints)).To(Equal(ui.Size{Width: 80, Height: 10}))
		checkPaint(20, ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}, ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255})
		state.SetValue(0.5)
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(bar.Layout(nil, constraints)).To(Equal(ui.Size{Width: 80, Height: 10}))
		Expect(bar.Value()).To(Equal(float32(0.5)))
		track, fill := ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}, ui.Color{R: 0xAA, G: 0xBB, B: 0xCC, A: 255}
		checkPaint(40, track, fill)
		state.SetValue(0.75)
		checkPaint(60, track, fill)
	})
	ginkgo.It("clamps every construction value without exposing mutable state", func() {
		cases := []struct {
			value float32
			want  float32
		}{
			{value: -1, want: 0},
			{value: 2, want: 1},
			{value: float32(math.NaN()), want: 0},
			{value: float32(math.Inf(-1)), want: 0},
			{value: float32(math.Inf(1)), want: 1},
			{value: 0.25, want: 0.25},
		}
		for _, testCase := range cases {
			progress := NewProgressBar(ui.ID("progress"), testCase.value, DefaultStyle())
			Expect(progress.Value()).To(Equal(testCase.want))
			Expect(progress.HandleEvent(nil, ui.Event{Type: ui.EventPointerUp})).To(BeFalse())
			Expect(progress.Value()).To(Equal(testCase.want))
		}
	})

	ginkgo.It("paints clipped fills at value boundaries", func() {
		style := DefaultStyle()
		style.Padding = 0
		style.IndicatorSize = 10
		constraints := ui.Constraints{
			Min: ui.Size{Width: 100, Height: 10},
			Max: ui.Size{Width: 100, Height: 10},
		}
		for _, testCase := range []struct {
			value        float32
			commandCount int
			fillWidth    float32
		}{
			{value: 0, commandCount: 1},
			{value: 0.25, commandCount: 2, fillWidth: 25},
			{value: 1, commandCount: 2, fillWidth: 100},
		} {
			progress := NewProgressBar(ui.ID("progress"), testCase.value, style)
			size, err := progress.Layout(nil, constraints)
			Expect(err).NotTo(HaveOccurred())
			Expect(size).To(Equal(ui.Size{Width: 100, Height: 10}))
			context := ui.NewPaintContext(ui.Point{})
			progress.Paint(context)
			commands := context.Commands()
			Expect(commands).To(HaveLen(testCase.commandCount))
			for _, command := range commands {
				Expect(command.Clip).NotTo(BeNil())
			}
			if testCase.commandCount == 2 {
				Expect(commands[1].Rect.Width).To(Equal(testCase.fillWidth))
				Expect(commands[1].Rect.Height).To(Equal(float32(10)))
			}
		}
	})

	ginkgo.It("paints the resolved track and inset fill without changing constructor defaults", func() {
		defaults := DefaultStyle()
		progress := NewProgressBar("progress", 0.25, defaults)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		style := defaults
		style.Padding = 4
		style.IndicatorSize = 10
		style.Margin = ui.Edges{Left: 4, Top: 2}
		style.BackgroundColor = ui.Color{R: 30, A: 255}
		style.SelectionColor = ui.Color{G: 200, A: 255}
		Expect(progress.LayoutResolved(nil, constraints, style)).To(Equal(ui.Size{Width: 132, Height: 20}))
		paint := ui.NewPaintContext(ui.Point{})
		progress.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(2))
		Expect(paint.Commands()[0].Rect).To(Equal(ui.Rect{X: 4, Y: 2, Width: 128, Height: 18}))
		Expect(paint.Commands()[0].Color).To(Equal(style.BackgroundColor))
		Expect(paint.Commands()[1].Rect).To(Equal(ui.Rect{X: 8, Y: 6, Width: 30, Height: 10}))
		Expect(paint.Commands()[1].Clip).To(Equal(new(ui.Rect{X: 8, Y: 6, Width: 120, Height: 10})))
		Expect(paint.Commands()[1].Color).To(Equal(style.SelectionColor))

		Expect(progress.Layout(nil, constraints)).To(Equal(ui.Size{Width: 136, Height: 32}))
		paint = ui.NewPaintContext(ui.Point{})
		progress.Paint(paint)
		Expect(paint.Commands()[0].Color).To(Equal(defaults.BackgroundColor))
		Expect(paint.Commands()[1].Color).To(Equal(defaults.SelectionColor))
	})

	ginkgo.It("replaces only declared file theme fills and preserves progress bounds and shadows", func() {
		style := DefaultStyle()
		style.Padding, style.IndicatorSize = 4, 10
		style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor}
		style.Shadow = &ui.Shadow{Blur: 2}
		empty := NewProgressBar("empty", 0, style)
		full := NewProgressBar("full", 1, style)
		paths := newFileThemePaths("", `
			progress-bar::part(track) { background-color: #123; }
			progress-bar#full:hover:disabled::part(range) { background-color: #456; }
		`, `
			progress-bar::part(range) { background-color: transparent; }
		`)
		theme, err := paths.load(empty, full)
		Expect(err).NotTo(HaveOccurred())
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		size, err := full.LayoutResolved(nil, constraints, style)
		Expect(err).NotTo(HaveOccurred())
		defaults := hostPaintCommands(full)
		Expect(defaults).To(HaveLen(4))
		Expect(defaults[0].Type).To(Equal(ui.PaintShadow))
		Expect(defaults[1].Type).To(Equal(ui.PaintGradient))
		Expect(defaults[2].Type).To(Equal(ui.PaintShadow))
		Expect(defaults[3].Type).To(Equal(ui.PaintGradient))
		Expect(defaults[3].Rect).To(Equal(*defaults[3].Clip))
		Expect(defaults[3].Rect.Width).To(Equal(float32(120)))

		track, fill := defaults[1], defaults[3]
		track.Type, track.Gradient = ui.PaintRect, ui.Gradient{}
		track.Color = ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
		Expect(empty.Layout(nil, constraints)).To(Equal(size))
		Expect(hostPaintCommands(empty)).To(Equal([]ui.PaintCommand{defaults[0], track}))
		Expect(full.Layout(nil, constraints)).To(Equal(size))
		Expect(hostPaintCommands(full)).To(Equal([]ui.PaintCommand{defaults[0], track, defaults[2], defaults[3]}))

		full.SetStateMetadata(ui.StateMetadata{Hover: true, Disabled: true})
		Expect(full.Layout(nil, constraints)).To(Equal(size))
		fill.Type, fill.Gradient = ui.PaintRect, ui.Gradient{}
		fill.Color = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
		light := []ui.PaintCommand{defaults[0], track, defaults[2], fill}
		Expect(hostPaintCommands(full)).To(Equal(light))

		writeThemeCSS(paths.light, `progress-bar { padding: bogus; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("padding")))
		Expect(full.Layout(nil, constraints)).To(Equal(size))
		Expect(hostPaintCommands(full)).To(Equal(light))
		Expect(theme.SetDark(true)).To(Succeed())
		badBounds := constraints
		badBounds.Max.Width = -1
		Expect(full.Layout(nil, badBounds)).Error().To(HaveOccurred())
		Expect(hostPaintCommands(full)).To(Equal(light))
		Expect(full.Layout(nil, constraints)).To(Equal(size))
		Expect(hostPaintCommands(full)).To(Equal(defaults[:3]))
		Expect(full.LayoutResolved(nil, constraints, style)).To(Equal(size))
		Expect(hostPaintCommands(full)).To(Equal(defaults))
	})

	ginkgo.It("uses CSS border-box preferences while distinguishing zero from auto", func() {
		bar := NewProgressBar("progress", .5, DefaultStyle())
		paths := newFileThemePaths(`
			progress-bar { padding: 3px; margin: 2px; width: 40px; height: 12px; }
			progress-bar:hover { width: auto; height: auto; }
			progress-bar:disabled { width: 0px; height: 0px; }
		`, "", "")
		_, err := paths.load(bar)
		Expect(err).NotTo(HaveOccurred())
		loose := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		Expect(bar.Layout(nil, loose)).To(Equal(ui.Size{Width: 44, Height: 16}))
		commands := hostPaintCommands(bar)
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 2, Y: 2, Width: 40, Height: 12}))
		Expect(commands[1].Rect).To(Equal(ui.Rect{X: 5, Y: 5, Width: 17, Height: 6}))
		limits := ui.Constraints{Min: ui.Size{Width: 10, Height: 30}, Max: ui.Size{Width: 32, Height: 36}}
		Expect(bar.Layout(nil, limits)).To(Equal(ui.Size{Width: 32, Height: 30}))
		bar.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(bar.Layout(nil, loose)).To(Equal(ui.Size{Width: 130, Height: 26}))
		bar.SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(bar.Layout(nil, loose)).To(Equal(ui.Size{Width: 4, Height: 4}))
		Expect(hostPaintCommands(bar)).To(BeEmpty())
		Expect(bar.Layout(nil, limits)).To(Equal(limits.Min))
	})

	ginkgo.It("lets named fills replace the corresponding CSS interior, including with transparency", func() {
		bar := NewProgressBar("progress", .5, DefaultStyle())
		paths := newFileThemePaths(`
			progress-bar { width: 40px; height: 12px; padding: 1px; border-width: 1px; border-color: #111; background-color: #222; }
			progress-bar::part(top) { background-color: #333; }
			progress-bar::part(fill) { color: #444; background-color: #555; }
			progress-bar:hover::part(track) { background-color: #666; }
			progress-bar:active::part(range) { background-color: #777; }
		`, "", `
			progress-bar::part(track) { background-color: transparent; }
			progress-bar::part(range) { background-color: transparent; }
		`)
		theme, err := paths.load(bar)
		Expect(err).NotTo(HaveOccurred())
		bounds := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		Expect(bar.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		decorated := hostPaintCommands(bar)
		Expect(decorated).To(HaveLen(3))
		Expect(decorated[1].Type).To(Equal(ui.PaintGradient))
		Expect(decorated[2].Type).To(Equal(ui.PaintGradient))
		bar.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(bar.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		track := decorated[1]
		track.Type, track.Gradient, track.Color = ui.PaintRect, ui.Gradient{}, ui.Color{R: 0x66, G: 0x66, B: 0x66, A: 255}
		Expect(hostPaintCommands(bar)).To(Equal([]ui.PaintCommand{decorated[0], track, decorated[2]}))
		bar.SetStateMetadata(ui.StateMetadata{Active: true})
		Expect(bar.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		fill := decorated[2]
		fill.Type, fill.Gradient, fill.Color = ui.PaintRect, ui.Gradient{}, ui.Color{R: 0x77, G: 0x77, B: 0x77, A: 255}
		fill.RoundedRect = ui.RoundedRect{}
		fill.Clip = new(ui.Rect{X: 1, Y: 1, Width: 38, Height: 10})
		Expect(hostPaintCommands(bar)).To(Equal([]ui.PaintCommand{decorated[0], decorated[1], fill}))
		bar.SetStateMetadata(ui.StateMetadata{})
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(bar.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(bar)).To(Equal(decorated[:1]))
	})

	ginkgo.It("retains committed geometry and paint until layout succeeds, including across reload and typed reset", func() {
		defaults := DefaultStyle()
		bar := NewProgressBar("progress", .5, defaults)
		paths := newFileThemePaths(`progress-bar { padding: 1px; width: 40px; height: 12px; }`,
			`progress-bar::part(fill) { background-color: #123; }`,
			`progress-bar:disabled { width: 50px; }
			 progress-bar:disabled::part(fill) { background-color: #456; }`)
		theme, err := paths.load(bar)
		Expect(err).NotTo(HaveOccurred())
		bounds := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		Expect(bar.Layout(nil, bounds)).To(Equal(ui.Size{Width: 40, Height: 12}))
		light := hostPaintCommands(bar)
		Expect(light).To(HaveLen(2))
		Expect(light[1].Color).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))
		bar.SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(theme.SetDark(true)).To(Succeed())
		badStyle := defaults
		badStyle.FontSize = -1
		Expect(bar.LayoutResolved(nil, bounds, badStyle)).Error().To(MatchError(ContainSubstring("font size")))
		Expect(bar.Layout(nil, ui.Constraints{Max: ui.Size{Width: -1}})).Error().To(MatchError(ContainSubstring("maximum width")))
		Expect(hostPaintCommands(bar)).To(Equal(light))
		Expect(bar.Layout(nil, bounds)).To(Equal(ui.Size{Width: 50, Height: 12}))
		dark := hostPaintCommands(bar)
		Expect(dark).To(HaveLen(2))
		Expect(dark[1].Color).To(Equal(ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}))
		writeThemeCSS(paths.dark, `progress-bar:disabled { width: 60px; }
			progress-bar:disabled::part(fill) { background-color: #789; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(hostPaintCommands(bar)).To(Equal(dark))
		Expect(bar.Layout(nil, bounds)).To(Equal(ui.Size{Width: 60, Height: 12}))
		reloaded := hostPaintCommands(bar)
		Expect(reloaded).To(HaveLen(2))
		Expect(reloaded[1].Color).To(Equal(ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}))
		writeThemeCSS(paths.light, `progress-bar::part(fill) { background-color: bogus; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("background-color")))
		Expect(bar.Layout(nil, bounds)).To(Equal(ui.Size{Width: 60, Height: 12}))
		Expect(hostPaintCommands(bar)).To(Equal(reloaded))
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(bar.Layout(nil, bounds)).To(Equal(ui.Size{Width: 40, Height: 12}))
		Expect(hostPaintCommands(bar)).To(Equal(light))

		plain := NewProgressBar("plain", .5, defaults)
		Expect(plain.Layout(nil, bounds)).To(Equal(ui.Size{Width: 136, Height: 32}))
		Expect(bar.LayoutResolved(nil, bounds, defaults)).To(Equal(ui.Size{Width: 136, Height: 32}))
		Expect(hostPaintCommands(bar)).To(Equal(hostPaintCommands(plain)))
		Expect(bar.Layout(nil, bounds)).To(Equal(ui.Size{Width: 40, Height: 12}))
		Expect(hostPaintCommands(bar)).To(Equal(light))
	})

	ginkgo.It("clips CSS effects to the inherited viewport and omits the range when padding consumes the box", func() {
		bar := NewProgressBar("progress", 1, DefaultStyle())
		paths := newFileThemePaths(`
			progress-bar { padding: 2px; width: 30px; height: 10px; border-radius: 5px; background-color: #111; }
			progress-bar::part(shadow) { background-color: #123; height: 2px; }
			progress-bar::part(fill) { background-color: #456; }
		`, "", "")
		_, err := paths.load(bar)
		Expect(err).NotTo(HaveOccurred())
		Expect(bar.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 100}})).To(Equal(ui.Size{Width: 30, Height: 10}))
		for _, tc := range []struct {
			clip ui.Rect
			want []ui.PaintCommandType
		}{
			{ui.Rect{X: 5, Y: 5, Width: 40, Height: 20}, []ui.PaintCommandType{ui.PaintShadow, ui.PaintRoundedRect, ui.PaintRoundedRect}},
			{ui.Rect{X: 8, Y: 7, Width: 40, Height: 20}, []ui.PaintCommandType{ui.PaintRoundedRect, ui.PaintRoundedRect}},
			{ui.Rect{X: 13, Y: 12, Width: .25, Height: .25}, []ui.PaintCommandType{ui.PaintRoundedRect, ui.PaintRoundedRect}},
			{ui.Rect{X: 13, Y: 12, Width: 0, Height: 1}, nil},
			{ui.Rect{X: 40, Y: 25, Width: 10, Height: 10}, nil},
		} {
			root := ui.NewPaintContext(ui.Point{})
			root.SetClip(tc.clip)
			child := root.Child(ui.Point{X: 8.5, Y: 7.25})
			bar.Paint(child)
			commands := child.Commands()
			Expect(commands).To(HaveLen(len(tc.want)), "viewport: %+v", tc.clip)
			for i, command := range commands {
				Expect(command.Type).To(Equal(tc.want[i]))
				Expect(command.Clip).To(Equal(new(tc.clip)))
			}
		}
		Expect(bar.Layout(nil, ui.Constraints{Max: ui.Size{Width: 3, Height: 10}})).To(Equal(ui.Size{Width: 3, Height: 10}))
		tiny := hostPaintCommands(bar)
		Expect(tiny).To(HaveLen(2))
		Expect(tiny[1].Rect).To(Equal(ui.Rect{Width: 3, Height: 10}))
		Expect(tiny[1].RoundedRect.Radius).To(Equal(float32(1.5)))
	})

	ginkgo.It("validates resolved dimensions and preserves progress-specific constraints", func() {
		style := DefaultStyle()
		progress := NewProgressBar("progress", 0.5, style)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		badBounds := constraints
		badBounds.Max.Width = float32(math.Inf(1))
		Expect(progress.LayoutResolved(nil, badBounds, style)).Error().To(MatchError(ContainSubstring("progress bar maximum width must be finite")))
		style.IndicatorSize = float32(math.Inf(1))
		Expect(progress.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
	})

	ginkgo.It("uses a scoped binding for one layout and preserves successful paint on failure", func() {
		bar := NewProgressBar("progress", .5, DefaultStyle())
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: "probe", Classes: []string{"probe"}}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "base.css", Text: `
			.probe { padding: 1px; background-color: #222; }
			.probe::part(fill) { background-color: #456; }
		`}}, nil, []css.Source{{Name: "dark.css", Text: `.probe { margin: 1px; }`}})).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		light, ok := frame.Lookup("probe", 0)
		Expect(ok).To(BeTrue())
		box := ui.Size{Width: 40, Height: 12}
		tight := ui.Constraints{Min: box, Max: box}
		Expect(bar.Layout(nil, tight)).To(Equal(box))
		plain := hostPaintCommands(bar)
		style := presentation.LayoutStyle{Binding: light, FixedBorderBox: true}
		Expect(presentation.LayoutBound(bar, nil, tight, style)).To(Equal(box))
		paint := hostPaintCommands(bar)
		Expect(paint).To(HaveLen(2))
		Expect(paint[1].Rect).To(Equal(ui.Rect{X: 1, Y: 1, Width: 19, Height: 10}))
		Expect(paint[1].Color).To(Equal(ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}))
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		frame, _ = bindings.Snapshot()
		style.Binding, ok = frame.Lookup("probe", 0)
		Expect(ok).To(BeTrue())
		Expect(presentation.LayoutBound(bar, nil, tight, style)).Error().To(MatchError(ContainSubstring("fixed border box")))
		Expect(hostPaintCommands(bar)).To(Equal(paint))
		Expect(bar.Value()).To(Equal(float32(.5)))
		Expect(bar.Layout(nil, tight)).To(Equal(box))
		Expect(hostPaintCommands(bar)).To(Equal(plain))
	})

	ginkgo.It("rejects invalid layout dimensions", func() {
		cases := []ui.Constraints{
			{Max: ui.Size{Width: -1, Height: 10}},
			{Min: ui.Size{Width: float32(math.NaN())}, Max: ui.Size{Width: 10, Height: 10}},
			{Min: ui.Size{Width: 20, Height: 10}, Max: ui.Size{Width: 10, Height: 10}},
			{Max: ui.Size{Width: float32(math.Inf(1)), Height: 10}},
		}
		for _, constraints := range cases {
			progress := NewProgressBar(ui.ID("progress"), 0.5, DefaultStyle())
			_, err := progress.Layout(nil, constraints)
			Expect(err).To(HaveOccurred())
		}
	})
})
