package widget

import (
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Switch", func() {
	var route func(*ui.Router, ui.Event) bool

	ginkgo.BeforeEach(func() {
		route = func(router *ui.Router, event ui.Event) bool {
			handled, err := router.Route(event)
			Expect(err).NotTo(HaveOccurred())
			return handled
		}
	})

	ginkgo.It("toggles and notifies through pointer input", func() {
		state := NewSwitchState()
		var changes []bool
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(switchControl)).To(Succeed())

		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: switchControl.ID()})).To(BeTrue())
		Expect(router.Focused()).To(Equal(switchControl.ID()))
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: switchControl.ID()})).To(BeTrue())
		Expect(state.Checked()).To(BeTrue())
		Expect(changes).To(Equal([]bool{true}))
	})

	ginkgo.It("toggles with Space and Enter", func() {
		state := NewSwitchState()
		var changes []bool
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(switchControl)).To(Succeed())

		for _, key := range []ui.Key{" ", "Space", "Enter"} {
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: switchControl.ID(), Key: key})).To(BeTrue())
		}
		Expect(state.Checked()).To(BeTrue())
		Expect(changes).To(Equal([]bool{true, false, true}))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: switchControl.ID(), Key: "ArrowRight"})).To(BeFalse())
		Expect(state.Checked()).To(BeTrue())
	})

	ginkgo.It("suppresses pointer and keyboard input while disabled", func() {
		state := NewSwitchState()
		var changes []bool
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(switchControl)).To(Succeed())
		Expect(router.SetDisabled(switchControl.ID(), true)).To(Succeed())

		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: switchControl.ID()})).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: switchControl.ID()})).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: switchControl.ID(), Key: "Enter"})).To(BeFalse())
		Expect(state.Checked()).To(BeFalse())
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("persists the external checked value when reconstructed", func() {
		state := NewSwitchState()
		original := NewSwitch(ui.ID("original"), "Notifications", state, DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(original)).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: original.ID()})).To(BeTrue())
		Expect(state.Checked()).To(BeTrue())

		reconstructed := NewSwitch(ui.ID("reconstructed"), "Notifications", state, DefaultStyle(), nil)
		rebuiltRouter := ui.Router{}
		Expect(rebuiltRouter.Register(reconstructed)).To(Succeed())
		Expect(route(&rebuiltRouter, ui.Event{Type: ui.EventKeyDown, Target: reconstructed.ID(), Key: "Enter"})).To(BeTrue())
		Expect(state.Checked()).To(BeFalse())
	})

	ginkgo.It("requires external state", func() {
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", nil, DefaultStyle(), nil)
		_, err := switchControl.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).To(MatchError(ContainSubstring("switch state is required")))
	})

	ginkgo.DescribeTable("keeps valid paint after refusing an unsupported track radius",
		func(layout func(*Switch, *ui.LayoutContext, ui.Constraints, float32) (ui.Size, error)) {
			control := NewSwitch("switch", "On", NewSwitchState(), DefaultStyle(), nil)
			context := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
				return ui.Size{Width: 12, Height: 12}, nil
			}}
			constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
			Expect(layout(control, context, constraints, 128)).To(Equal(ui.Size{Width: 292, Height: 144}))
			valid := switchPaintCommands(control)
			Expect(valid).To(HaveLen(3))
			for _, part := range valid[:2] {
				Expect(part.Type).To(Equal(ui.PaintRoundedRect))
				Expect(part.Rect.Height).To(Equal(float32(128)))
				Expect(part.RoundedRect.Radius).To(Equal(float32(64)))
				Expect(part.RoundedRect.Validate()).To(Succeed())
			}

			size, err := layout(control, context, constraints, 128.5)
			Expect(err).To(MatchError(ContainSubstring("rounded rectangle radius must be between 0 and 64")))
			Expect(size).To(BeZero())
			Expect(switchPaintCommands(control)).To(Equal(valid))
		},
		ginkgo.Entry("from a typed style", func(control *Switch, context *ui.LayoutContext, constraints ui.Constraints, height float32) (ui.Size, error) {
			style := DefaultStyle()
			style.IndicatorSize = height
			return control.LayoutResolved(context, constraints, style)
		}),
		ginkgo.Entry("from measured label height", func(control *Switch, context *ui.LayoutContext, constraints ui.Constraints, height float32) (ui.Size, error) {
			context.Measure = func(string, string, float32) (ui.Size, error) { return ui.Size{Width: 12, Height: height}, nil }
			return control.Layout(context, constraints)
		}),
	)

	ginkgo.DescribeTable("paints oversized image parts without validating a suppressed rounded fill",
		func(shadow *ui.Shadow, expectedTypes []ui.PaintCommandType) {
			style := DefaultStyle()
			style.IndicatorSize = 130
			style.Background = &ui.NineTile{Path: "switch.png"}
			style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor}
			style.Shadow = shadow
			control := NewSwitch("switch", "On", NewSwitchState(), style, nil)
			constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
			Expect(control.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			commands := switchPaintCommands(control)
			Expect(commands).To(HaveLen(len(expectedTypes)))
			var images []ui.Size
			for i, command := range commands {
				Expect(command.Type).To(Equal(expectedTypes[i]))
				switch command.Type {
				case ui.PaintNineTile:
					Expect(command.NineTile).To(HaveValue(Equal(*style.Background)))
					images = append(images, ui.Size{Width: command.Rect.Width, Height: command.Rect.Height})
				case ui.PaintShadow:
					Expect(command.Shadow).To(Equal(*shadow))
				}
			}
			Expect(images).To(Equal([]ui.Size{{Width: 260, Height: 130}, {Width: 130, Height: 130}}))
		},
		ginkgo.Entry("without a shadow", nil, []ui.PaintCommandType{ui.PaintNineTile, ui.PaintNineTile, ui.PaintText}),
		ginkgo.Entry("with an explicit shadow radius", &ui.Shadow{Blur: 2, Radius: 7},
			[]ui.PaintCommandType{ui.PaintShadow, ui.PaintNineTile, ui.PaintShadow, ui.PaintNineTile, ui.PaintText}),
	)

	ginkgo.It("retains image geometry when an inherited shadow radius exceeds the paint limit", func() {
		style := DefaultStyle()
		style.IndicatorSize = 128
		style.Background = &ui.NineTile{Path: "switch.png"}
		style.Shadow = &ui.Shadow{Blur: 2}
		control := NewSwitch("switch", "On", NewSwitchState(), style, nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
		Expect(control.LayoutResolved(nil, constraints, style)).Error().NotTo(HaveOccurred())
		want := switchPaintCommands(control)
		Expect(want).To(HaveLen(5))
		for _, i := range []int{0, 2} {
			Expect(want[i].Type).To(Equal(ui.PaintShadow))
			Expect(want[i].Shadow.Radius).To(Equal(float32(64)))
		}
		Expect(style.Shadow.Radius).To(BeZero())

		style.IndicatorSize = 130
		Expect(control.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("shadow radius must be between 0 and 64")))
		Expect(switchPaintCommands(control)).To(Equal(want))
	})

	ginkgo.DescribeTable("rejects nonfinite geometry even for image parts", func(measured ui.Size) {
		style := DefaultStyle()
		style.Background = &ui.NineTile{Path: "switch.png"}
		control := NewSwitch("switch", "On", NewSwitchState(), style, nil)
		context := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) { return measured, nil }}
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
		Expect(control.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("geometry must be finite")))
		Expect(switchPaintCommands(control)).To(BeEmpty())
	},
		ginkgo.Entry("NaN label height", ui.Size{Width: 12, Height: float32(math.NaN())}),
		ginkgo.Entry("infinite label width", ui.Size{Width: float32(math.Inf(1)), Height: 12}),
		ginkgo.Entry("track width overflow", ui.Size{Width: 12, Height: math.MaxFloat32}),
	)

	ginkgo.It("keeps the previous file theme when a reload exceeds the track radius limit", func() {
		control := NewSwitch("switch", "On", NewSwitchState(), DefaultStyle(), nil)
		paths := newFileThemePaths("", `switch { indicator-size: 128px; }`, "")
		theme, err := paths.load(control)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
			return ui.Size{Width: 12, Height: 12}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 292, Height: 144}))
		valid := switchPaintCommands(control)
		Expect(valid).To(HaveLen(3))
		for _, part := range valid[:2] {
			Expect(part.Type).To(Equal(ui.PaintRoundedRect))
			Expect(part.Rect.Height).To(Equal(float32(128)))
			Expect(part.RoundedRect.Radius).To(Equal(float32(64)))
			Expect(part.RoundedRect.Validate()).To(Succeed())
		}

		writeThemeCSS(paths.light, `switch { indicator-size: 128.5px; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("rounded rectangle radius must be between 0 and 64")))
		Expect(switchPaintCommands(control)).To(Equal(valid))
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 292, Height: 144}))
		Expect(switchPaintCommands(control)).To(Equal(valid))
	})

	ginkgo.It("does not paint when its first layout rejects the track radius", func() {
		style := DefaultStyle()
		style.IndicatorSize = 130
		control := NewSwitch("switch", "On", NewSwitchState(), style, nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 50}}
		Expect(control.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring("rounded rectangle radius")))
		Expect(switchPaintCommands(control)).To(BeEmpty())
	})

	ginkgo.It("paints the checked state and label within the layout clip", func() {
		state := NewSwitchState()
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), nil)
		size, err := switchControl.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		uncheckedContext := ui.NewPaintContext(ui.Point{})
		switchControl.Paint(uncheckedContext)
		uncheckedCommands := uncheckedContext.Commands()
		Expect(uncheckedCommands).NotTo(BeEmpty())

		state.SetChecked(true)
		checkedContext := ui.NewPaintContext(ui.Point{})
		switchControl.Paint(checkedContext)
		checkedCommands := checkedContext.Commands()
		Expect(checkedCommands).NotTo(Equal(uncheckedCommands))
		Expect(checkedCommands[len(checkedCommands)-1].Text).To(Equal("Notifications"))
		for _, command := range checkedCommands {
			Expect(command.Clip).NotTo(BeNil())
			Expect(command.Clip.Height).To(BeNumerically("<=", size.Height))
		}
	})
})

// The lookup key is separate from the CSS selector identity.
const switchTestKey = "switch-proof"

func newSwitchTestBindings(states ...presentation.State) (*presentation.Bindings, error) {
	return presentation.NewSubjects([]presentation.SubjectSpec{{
		Key: switchTestKey, Type: "switch", ID: "switch", Classes: []string{"notifications"},
		States: append([]presentation.State{presentation.Checked}, states...),
		Parts:  []string{"thumb", "track"},
	}}, css.ThemeLight)
}

func switchPaintCommands(control *Switch) []ui.PaintCommand {
	context := ui.NewPaintContext(ui.Point{})
	control.Paint(context)
	return context.Commands()
}

var _ = ginkgo.Describe("Compiled CSS on a Switch", func() {
	var bindings *presentation.Bindings
	var state *SwitchState
	var control *Switch
	var style Style
	var changes []bool
	var context *ui.LayoutContext
	var measurements int
	constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}

	ginkgo.BeforeEach(func() {
		var err error
		bindings, err = newSwitchTestBindings()
		Expect(err).NotTo(HaveOccurred())
		state = NewSwitchState()
		style = DefaultStyle()
		style.FontPath, style.FontSize = "switch-font", 10
		style.Padding, style.IndicatorSize = 3, 20
		style.Margin = ui.Edges{Left: 2, Top: 4, Right: 5, Bottom: 6}
		changes, measurements = nil, 0
		control = NewSwitch("switch", "On", state, style, func(checked bool) { changes = append(changes, checked) })
		context = &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
			measurements++
			Expect(text).To(Equal("On"))
			Expect(font).To(Equal(style.FontPath))
			Expect(size).To(Equal(style.FontSize))
			return ui.Size{Width: 12, Height: 12}, nil
		}}
	})

	ginkgo.It("rejects nil bindings and bindings without a publication", func() {
		Expect(control.attachHostCSS(nil, switchTestKey)).To(MatchError(ContainSubstring("requires presentation bindings")))
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(MatchError(ContainSubstring("published CSS snapshot")))
	})

	ginkgo.It("rejects empty and unregistered keys in a published frame", func() {
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		for _, key := range []string{"", "switch"} {
			Expect(control.attachHostCSS(bindings, key)).To(MatchError(ContainSubstring("is not registered")))
		}
	})

	ginkgo.It("copies a registered key out of the caller's backing string", func() {
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		backing := strings.Repeat("x", 1<<20) + switchTestKey
		key := backing[len(backing)-len(switchTestKey):]
		Expect(control.attachHostCSS(bindings, key)).To(Succeed())
		binding := control.hostBinding
		Expect(binding.key).To(Equal(switchTestKey))
		Expect(unsafe.StringData(binding.key) == unsafe.StringData(key)).To(BeFalse(), "the binding still points into the caller's backing string")
	})

	ginkgo.It("keeps errors for oversized keys bounded", func() {
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		key := strings.Repeat("\xff", 1<<20)
		err := control.attachHostCSS(bindings, key)
		Expect(err).To(HaveOccurred())
		message := err.Error()
		Expect(len(message)).To(BeNumerically("<", 256))
		Expect(message).To(ContainSubstring("is not registered"))
		Expect(message).To(ContainSubstring("1048576 bytes"))
	})

	ginkgo.DescribeTable("rejects incomplete published subjects",
		func(states []presentation.State, parts []string, failure string) {
			incomplete, err := presentation.NewSubjects([]presentation.SubjectSpec{{
				Key: switchTestKey, Type: "switch", States: states, Parts: parts,
			}}, css.ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			Expect(incomplete.Reload(nil, nil, nil)).To(Succeed())
			Expect(control.attachHostCSS(incomplete, switchTestKey)).To(MatchError(ContainSubstring(failure)))
		},
		ginkgo.Entry("without the exact checked state", []presentation.State{presentation.Checked | presentation.Hovered}, []string{"track", "thumb"}, "no registered state 0x8"),
		ginkgo.Entry("without a track", []presentation.State{presentation.Checked}, []string{"thumb"}, `missing part "track"`),
		ginkgo.Entry("without a thumb", []presentation.State{presentation.Checked}, []string{"track"}, `missing part "thumb"`),
	)

	ginkgo.It("paints live host and part colors but uses the selected host gap and indicator size only on layout", func() {
		base := []css.Source{{Name: "base.css", Text: `
			switch#switch.notifications { color: #123; gap: 5px; indicator-size: 28px; }
			switch.notifications::part(track) { background-color: #456; }
			switch#switch::part(thumb) { background-color: transparent; }
			switch#switch.notifications:checked { color: #abc; gap: 0; indicator-size: 0; }
			switch.notifications:checked::part(track) { background-color: transparent; }
			switch#switch:checked::part(thumb) { background-color: #def8; }
		`}}
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 86, Height: 44}))
		clip := ui.Rect{X: 2, Y: 4, Width: 79, Height: 34}
		want := []ui.PaintCommand{
			{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 5, Y: 7, Width: 56, Height: 28}, Color: ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}, RoundedRect: ui.RoundedRect{Radius: 14}, Clip: &clip},
			{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 5, Y: 7, Width: 28, Height: 28}, RoundedRect: ui.RoundedRect{Radius: 14}, Clip: &clip},
			{Type: ui.PaintText, Rect: ui.Rect{X: 66, Y: 15, Width: 12, Height: 12}, Color: ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}, Text: "On", FontPath: "switch-font", FontSize: 10, Clip: &clip},
		}
		Expect(switchPaintCommands(control)).To(Equal(want))

		router := ui.Router{}
		Expect(router.Register(control)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Space", Target: control.ID()})).To(BeTrue())
		Expect(changes).To(Equal([]bool{true}))
		want[0].Color = ui.Color{}
		want[1].Rect.X = 33
		want[1].Color = ui.Color{R: 0xdd, G: 0xee, B: 0xff, A: 0x88}
		want[2].Color = ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}
		Expect(switchPaintCommands(control)).To(Equal(want))
		Expect(measurements).To(Equal(1))

		rebuilt := NewSwitch(control.ID(), "On", state, style, nil)
		Expect(rebuilt.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		// An explicit zero leaves the measured label height as the track minimum.
		Expect(rebuilt.Layout(context, constraints)).To(Equal(ui.Size{Width: 49, Height: 28}))
		clip.Width, clip.Height = 42, 18
		want[0].Rect.Width, want[0].Rect.Height = 24, 12
		want[1].Rect.X, want[1].Rect.Width, want[1].Rect.Height = 17, 12, 12
		want[0].RoundedRect.Radius, want[1].RoundedRect.Radius = 6, 6
		want[2].Rect.X, want[2].Rect.Y = 29, 7
		Expect(switchPaintCommands(rebuilt)).To(Equal(want))
		Expect(state.Checked()).To(BeTrue())
	})

	ginkgo.It("keeps the previous binding live until the replacement lays out successfully", func() {
		a, err := newSwitchTestBindings(presentation.Hovered, presentation.Hovered|presentation.Checked)
		Expect(err).NotTo(HaveOccurred())
		b, err := newSwitchTestBindings(presentation.Focused, presentation.Focused|presentation.Checked)
		Expect(err).NotTo(HaveOccurred())
		base := []css.Source{{Name: "a-base.css", Text: `
			switch:hover { color: #123; gap: 5px; }
			switch:hover::part(track) { background-color: #456; }
			switch:hover::part(thumb) { background-color: #789; }
			switch:hover:checked::part(track) { background-color: #abc; }
		`}}
		dark := []css.Source{{Name: "a-dark.css", Text: `
			switch:hover { color: #def; gap: 12px; }
			switch:hover:checked { color: #fed; }
		`}}
		Expect(a.Reload(base, nil, dark)).To(Succeed())
		Expect(b.Reload([]css.Source{{Name: "b.css", Text: `
			switch:focus { color: #369; gap: 10px; }
			switch:focus:checked { color: #963; }
		`}}, nil, nil)).To(Succeed())

		Expect(control.attachHostCSS(a, switchTestKey)).To(Succeed())
		control.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 70, Height: 36}))
		unchecked := switchPaintCommands(control)
		state.SetChecked(true)
		checked := switchPaintCommands(control)
		Expect(checked[0].Color).NotTo(Equal(unchecked[0].Color))

		Expect(control.attachHostCSS(b, switchTestKey)).To(Succeed())
		Expect(switchPaintCommands(control)).To(Equal(checked))
		Expect(control.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("no registered state 0x9")))
		Expect(switchPaintCommands(control)).To(Equal(checked))
		state.SetChecked(false)
		Expect(switchPaintCommands(control)).To(Equal(unchecked))

		Expect(a.SwitchTheme(css.ThemeDark)).To(Succeed())
		unchecked[2].Color = ui.Color{R: 0xdd, G: 0xee, B: 0xff, A: 255}
		checked[2].Color = ui.Color{R: 0xff, G: 0xee, B: 0xdd, A: 255}
		Expect(switchPaintCommands(control)).To(Equal(unchecked))
		state.SetChecked(true)
		Expect(switchPaintCommands(control)).To(Equal(checked))
		Expect(measurements).To(Equal(1))

		control.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 75, Height: 36}))
		Expect(a.SwitchTheme(css.ThemeLight)).To(Succeed())
		commands := switchPaintCommands(control)
		Expect(commands[0].Color).To(Equal(style.SelectionColor))
		Expect(commands[2].Color).To(Equal(ui.Color{R: 0x99, G: 0x66, B: 0x33, A: 255}))
		state.SetChecked(false)
		commands = switchPaintCommands(control)
		Expect(commands[0].Color).To(Equal(style.BackgroundColor))
		Expect(commands[2].Color).To(Equal(ui.Color{R: 0x33, G: 0x66, B: 0x99, A: 255}))

		control.hostBinding = nil
		Expect(switchPaintCommands(control)).To(Equal(commands))
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 73, Height: 36}))
		Expect(switchPaintCommands(control)[2].Color).To(Equal(style.TextColor))
	})

	ginkgo.It("uses typed track, thumb, label and gap until returning to live compiled CSS", func() {
		base := []css.Source{{Name: "base.css", Text: `
			switch { color: #123; gap: 5px; }
			switch::part(track) { background-color: #456; }
			switch::part(thumb) { background-color: #789; }
		`}}
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 70, Height: 36}))
		compiled := switchPaintCommands(control)

		typed := style
		typed.ItemGap = 11
		typed.BackgroundColor = ui.Color{R: 220, A: 255}
		typed.SelectionColor = ui.Color{G: 200, A: 255}
		typed.TextColor = ui.Color{B: 180, A: 255}
		Expect(control.LayoutResolved(context, constraints, typed)).To(Equal(ui.Size{Width: 76, Height: 36}))
		commands := switchPaintCommands(control)
		typedUnchecked := commands
		Expect(commands[0].Color).To(Equal(typed.BackgroundColor))
		Expect(commands[1].Color).To(Equal(typed.TextColor))
		Expect(commands[2].Color).To(Equal(typed.TextColor))
		Expect(commands[2].Rect.X).To(Equal(float32(56)))

		var router ui.Router
		Expect(router.Register(control)).To(Succeed())
		down := ui.Event{Type: ui.EventPointerDown, Target: control.ID()}
		up := ui.Event{Type: ui.EventPointerUp, Target: control.ID()}
		enter := ui.Event{Type: ui.EventKeyDown, Key: "Enter", Target: control.ID()}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeTrue())
		commands = switchPaintCommands(control)
		Expect(commands[0].Color).To(Equal(typed.SelectionColor))
		Expect(commands[1].Rect.X).To(Equal(float32(25)))
		Expect(router.Route(enter)).To(BeTrue())
		Expect(router.SetDisabled(control.ID(), true)).To(Succeed())
		Expect(router.Route(down)).To(BeFalse())
		Expect(router.Route(up)).To(BeFalse())
		Expect(router.Route(enter)).To(BeFalse())
		Expect(changes).To(Equal([]bool{true, false}))

		// The router's disabled metadata is not registered in this fixture.
		Expect(control.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("no registered state 0x10")))
		Expect(switchPaintCommands(control)).To(Equal(typedUnchecked))
		Expect(router.SetDisabled(control.ID(), false)).To(Succeed())
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 70, Height: 36}))
		Expect(switchPaintCommands(control)).To(Equal(compiled))
		Expect(measurements).To(Equal(3))
		Expect(control.LayoutResolved(context, constraints, typed)).To(Equal(ui.Size{Width: 76, Height: 36}))
		paths := newFileThemePaths(`
			switch { color: #369; gap: 9px; }
			switch::part(thumb) { background-color: #369; }
		`, "", "")
		Expect(paths.load(control)).Error().NotTo(HaveOccurred())
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 74, Height: 36}))
		commands = switchPaintCommands(control)
		Expect(commands[1].Color).To(Equal(ui.Color{R: 0x33, G: 0x66, B: 0x99, A: 255}))
		Expect(commands[2].Color).To(Equal(commands[1].Color))
		Expect(commands[2].Rect.X).To(Equal(float32(54)))
	})

	ginkgo.It("repaints after publication, rolls back a failed reload, and switches themes without measuring", func() {
		const interaction = presentation.Hovered | presentation.Focused | presentation.Pressed | presentation.Disabled
		bindings, err := newSwitchTestBindings(interaction, interaction|presentation.Checked)
		Expect(err).NotTo(HaveOccurred())
		control.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true, Active: true, Disabled: true})
		base := []css.Source{{Name: "base.css", Text: `switch { gap: 5px; }`}}
		light := []css.Source{{Name: "light.css", Text: `switch:hover:focus:active:disabled:checked::part(track) { background-color: #123; }`}}
		dark := []css.Source{{Name: "dark.css", Text: `switch:hover:focus:active:disabled:checked::part(thumb) { background-color: #456; }`}}
		Expect(bindings.Reload(base, light, dark)).To(Succeed())
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 70, Height: 36}))
		initial := switchPaintCommands(control)
		Expect(initial[0].Color).To(Equal(style.BackgroundColor))
		Expect(initial[1].Color).To(Equal(style.TextColor))
		Expect(initial[2].Color).To(Equal(style.TextColor))
		state.SetChecked(true)
		checked := switchPaintCommands(control)
		Expect(checked[0].Color).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))

		// Metadata may change before the next layout; paint still uses the laid-out pair.
		laidOutState := control.StateMetadata()
		control.SetStateMetadata(ui.StateMetadata{Hover: true})
		light[0].Text = `switch:hover:focus:active:disabled:checked { color: #789; gap: 2px; indicator-size: 30px; }`
		Expect(bindings.Reload(base, light, dark)).To(Succeed())
		checked[0].Color = style.SelectionColor
		checked[2].Color = ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}
		Expect(switchPaintCommands(control)).To(Equal(checked))

		light[0].Text = `switch:checked { color: #abc; gap: 42px; indicator-size: 40px; }`
		badDark := []css.Source{{Name: "bad-dark.css", Text: `switch { color: var(--missing); }`}}
		Expect(bindings.Reload(base, light, badDark)).To(MatchError(ContainSubstring("reload dark: bad-dark.css")))
		Expect(switchPaintCommands(control)).To(Equal(checked))

		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		darkCommands := append([]ui.PaintCommand(nil), checked...)
		darkCommands[1].Color = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
		darkCommands[2].Color = style.TextColor
		Expect(switchPaintCommands(control)).To(Equal(darkCommands))
		Expect(bindings.SwitchTheme(css.ThemeLight)).To(Succeed())
		Expect(switchPaintCommands(control)).To(Equal(checked))
		Expect(state.Checked()).To(BeTrue())
		Expect(changes).To(BeEmpty())
		Expect(measurements).To(Equal(1))

		control.SetStateMetadata(laidOutState)
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 87, Height: 46}))
		resized := switchPaintCommands(control)
		Expect(resized[0].Rect).To(Equal(ui.Rect{X: 5, Y: 7, Width: 60, Height: 30}))
		Expect(resized[1].Rect).To(Equal(ui.Rect{X: 35, Y: 7, Width: 30, Height: 30}))
		Expect(resized[2].Rect.X).To(Equal(float32(67)))

		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		removed := switchPaintCommands(control)
		Expect(removed[0].Color).To(Equal(style.SelectionColor))
		Expect(removed[1].Color).To(Equal(style.TextColor))
		Expect(removed[2].Color).To(Equal(style.TextColor))
		for i := range resized {
			Expect(removed[i].Rect).To(Equal(resized[i].Rect))
			Expect(removed[i].Clip).To(Equal(resized[i].Clip))
		}
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 73, Height: 36}))
		defaults := switchPaintCommands(control)
		Expect(defaults[0].Rect).To(Equal(ui.Rect{X: 5, Y: 7, Width: 40, Height: 20}))
		Expect(defaults[1].Rect).To(Equal(ui.Rect{X: 25, Y: 7, Width: 20, Height: 20}))
		Expect(defaults[2].Rect.X).To(Equal(float32(53)))
		Expect(state.Checked()).To(BeTrue())
	})

	ginkgo.It("refreshes checked effects without replacing the last laid-out shadow geometry", func() {
		style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor}
		style.Shadow = &ui.Shadow{Offset: ui.Point{X: -2}, Blur: 3, Spread: 1, Radius: 2}
		style.ShadowColor = ui.Color{A: 40}
		control = NewSwitch("switch", "On", state, style, nil)
		base := []css.Source{{Name: "base.css", Text: `
			switch:checked {
				gradient: linear-gradient(to right, #123, #456);
				shadow: 3 4 5 2 #01020304;
			}
		`}}
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		Expect(control.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		initial := switchPaintCommands(control)
		Expect(initial).To(HaveLen(7))

		state.SetChecked(true)
		checked := switchPaintCommands(control)
		Expect(checked).To(HaveLen(7))
		gradient := ui.Gradient{
			Direction: ui.GradientToRight,
			From:      ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255},
			To:        ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255},
		}
		for _, i := range []int{0, 3} {
			Expect(checked[i].Type).To(Equal(ui.PaintShadow))
			Expect(checked[i].Shadow).To(Equal(*style.Shadow))
			Expect(checked[i].Color).To(Equal(ui.Color{R: 1, G: 2, B: 3, A: 4}))
			Expect(checked[i+2].Type).To(Equal(ui.PaintGradient))
			Expect(checked[i+2].Gradient).To(Equal(gradient))
		}
		Expect(checked[0].Rect).To(Equal(initial[0].Rect))
		Expect(checked[6]).To(Equal(initial[6]))
		Expect(measurements).To(Equal(1))

		Expect(control.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		laidOut := switchPaintCommands(control)
		Expect(laidOut[0].Shadow).To(Equal(ui.Shadow{Offset: ui.Point{X: 3, Y: 4}, Blur: 5, Spread: 2, Radius: 10}))
		Expect(laidOut[0].Rect).NotTo(Equal(initial[0].Rect))

		// Reload clears the gradient immediately, but shadow removal needs layout.
		base[0].Text = `switch:checked { gradient: none; shadow: none; shadow-color: transparent; padding-left: 0; }`
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		cleared := switchPaintCommands(control)
		Expect(cleared).To(HaveLen(5))
		for i, old := range []ui.PaintCommand{laidOut[0], laidOut[3]} {
			old.Color = ui.Color{}
			Expect(cleared[i*2]).To(Equal(old))
		}
		Expect(cleared[4]).To(Equal(laidOut[6]))
		Expect(control.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("nonuniform effective padding")))
		Expect(switchPaintCommands(control)).To(Equal(cleared))

		// An absent slot uses the constructor default, not the last CSS value.
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		removed := switchPaintCommands(control)
		Expect(removed).To(HaveLen(7))
		for _, i := range []int{0, 3} {
			old := laidOut[i]
			old.Color = style.ShadowColor
			Expect(removed[i]).To(Equal(old))
			Expect(removed[i+2].Gradient).To(Equal(*style.Gradient))
		}
		Expect(removed[6]).To(Equal(laidOut[6]))
		Expect(measurements).To(Equal(2))
		Expect(control.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(switchPaintCommands(control)[0].Shadow).To(Equal(*style.Shadow))
	})

	ginkgo.DescribeTable("refuses an incomplete interaction pair and keeps the last laid-out pair for paint",
		func(registered presentation.State, checked bool, missing string) {
			bindings, err := newSwitchTestBindings(registered)
			Expect(err).NotTo(HaveOccurred())
			base := []css.Source{{Name: "base.css", Text: `
				switch::part(track) { background-color: #123; }
				switch:checked::part(track) { background-color: #456; }
				switch:hover { indicator-size: 40px; }
				switch:hover::part(track) { background-color: #789; }
			`}}
			Expect(bindings.Reload(base, nil, nil)).To(Succeed())
			Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
			Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 73, Height: 36}))
			unchecked := switchPaintCommands(control)
			state.SetChecked(true)
			checkedPaint := switchPaintCommands(control)
			Expect(unchecked[0].Color).NotTo(Equal(checkedPaint[0].Color))

			state.SetChecked(checked)
			control.SetStateMetadata(ui.StateMetadata{Hover: true})
			size, err := control.Layout(context, constraints)
			Expect(err).To(MatchError(ContainSubstring("no registered state " + missing)))
			Expect(size).To(BeZero())
			Expect(measurements).To(Equal(1))
			state.SetChecked(false)
			Expect(switchPaintCommands(control)).To(Equal(unchecked))
			state.SetChecked(true)
			Expect(switchPaintCommands(control)).To(Equal(checkedPaint))
		},
		ginkgo.Entry("requested state is absent", presentation.Hovered, true, "0x9"),
		ginkgo.Entry("checked counterpart is absent", presentation.Hovered, false, "0x9"),
		ginkgo.Entry("unchecked counterpart is absent", presentation.Hovered|presentation.Checked, true, "0x1"),
	)

	ginkgo.It("uses compiled host font, padding and margins without letting invalid padding replace successful layout", func() {
		base := []css.Source{{Name: "base.css", Text: `
			switch { font-size: 18px; margin: 1px 2px 3px 4px; padding: 0; gap: 5px; }
		`}}
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		context.Measure = func(text, font string, size float32) (ui.Size, error) {
			measurements++
			Expect(text).To(Equal("On"))
			Expect(font).To(Equal(style.FontPath))
			Expect(size).To(Equal(float32(18)))
			return ui.Size{Width: 9, Height: 18}, nil
		}
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 60, Height: 24}))
		want := switchPaintCommands(control)
		Expect(want).To(HaveLen(3))
		Expect(want[0].Rect).To(Equal(ui.Rect{X: 4, Y: 1, Width: 40, Height: 20}))
		Expect(want[2].Rect).To(Equal(ui.Rect{X: 49, Y: 2, Width: 9, Height: 18}))
		Expect(want[2].FontSize).To(Equal(float32(18)))

		base[0].Text = `switch { padding-left: 0; }`
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		Expect(control.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("nonuniform effective padding")))
		Expect(switchPaintCommands(control)).To(Equal(want))
		Expect(measurements).To(Equal(1))
	})

	ginkgo.It("keeps valid geometry when a compiled reload would exceed the paint radius limit", func() {
		base := []css.Source{{Name: "base.css", Text: `switch { indicator-size: 128px; color: #123; }`}}
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
		Expect(control.Layout(context, constraints)).To(Equal(ui.Size{Width: 289, Height: 144}))
		want := switchPaintCommands(control)
		Expect(want).To(HaveLen(3))
		Expect(want[0].Rect).To(Equal(ui.Rect{X: 5, Y: 7, Width: 256, Height: 128}))
		Expect(want[1].Rect).To(Equal(ui.Rect{X: 5, Y: 7, Width: 128, Height: 128}))
		for _, part := range want[:2] {
			Expect(part.RoundedRect.Radius).To(Equal(float32(64)))
			Expect(part.RoundedRect.Validate()).To(Succeed())
		}

		base[0].Text = `switch { indicator-size: 130px; gap: 20px; color: #456; }`
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		want[2].Color = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
		Expect(switchPaintCommands(control)).To(Equal(want))
		size, err := control.Layout(context, constraints)
		Expect(err).To(MatchError(ContainSubstring("rounded rectangle radius must be between 0 and 64")))
		Expect(size).To(BeZero())
		Expect(switchPaintCommands(control)).To(Equal(want))
	})

	ginkgo.It("paints the host and both named parts from one frame during theme switches", func() {
		base := []css.Source{{Name: "base.css", Text: `switch { shadow: 0 4 6 1 #123; }`}}
		light := []css.Source{{Name: "light.css", Text: `
			switch:checked { color: #123; shadow-color: #234; gradient: linear-gradient(to bottom, #345, #456); }
			switch:checked::part(track) { background-color: #456; }
			switch:checked::part(thumb) { background-color: #789; }
		`}}
		dark := []css.Source{{Name: "dark.css", Text: `
			switch:checked { color: #abc; shadow-color: #bcd; gradient: linear-gradient(to right, #cde, #def); }
			switch:checked::part(track) { background-color: #def; }
			switch:checked::part(thumb) { background-color: #fed; }
		`}}
		Expect(bindings.Reload(base, light, dark)).To(Succeed())
		Expect(control.attachHostCSS(bindings, switchTestKey)).To(Succeed())
		Expect(control.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		state.SetChecked(true)
		lightCommands := switchPaintCommands(control)
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		darkCommands := switchPaintCommands(control)
		Expect(lightCommands).To(HaveLen(7))
		Expect(darkCommands).To(HaveLen(7))
		Expect(lightCommands[2].Gradient.Direction).To(Equal(ui.GradientToBottom))
		Expect(darkCommands[2].Gradient.Direction).To(Equal(ui.GradientToRight))
		for i := range lightCommands {
			Expect(darkCommands[i].Color).NotTo(Equal(lightCommands[i].Color))
		}

		done := make(chan struct{})
		var writers sync.WaitGroup
		var switchErr error
		writers.Go(func() {
			for {
				for _, theme := range [...]css.Theme{css.ThemeLight, css.ThemeDark} {
					select {
					case <-done:
						return
					default:
					}
					if switchErr = bindings.SwitchTheme(theme); switchErr != nil {
						return
					}
				}
			}
		})
		defer func() {
			close(done)
			writers.Wait()
			Expect(switchErr).NotTo(HaveOccurred())
		}()
		for range 500 {
			Expect(switchPaintCommands(control)).To(Or(Equal(lightCommands), Equal(darkCommands)))
		}
		Expect(measurements).To(Equal(1))
	})
})

func BenchmarkSwitchLayout(b *testing.B) {
	const interaction = presentation.Hovered | presentation.Focused
	bindings, err := newSwitchTestBindings(interaction, interaction|presentation.Checked)
	if err != nil {
		b.Fatal(err)
	}
	const declarations = `
		switch { color: #123; gap: 5px; }
		switch::part(thumb) { background-color: #123; }
	`
	if err := bindings.Reload([]css.Source{{Name: "base.css", Text: declarations}}, nil, nil); err != nil {
		b.Fatal(err)
	}
	style := DefaultStyle()
	style.TextColor = ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
	style.ItemGap = 5
	typed := NewSwitch("switch", "On", NewSwitchState(), style, nil)
	compiled := NewSwitch("switch", "On", NewSwitchState(), DefaultStyle(), nil)
	if err := compiled.attachHostCSS(bindings, switchTestKey); err != nil {
		b.Fatal(err)
	}
	metadata := ui.StateMetadata{Hover: true, Focus: true}
	typed.SetStateMetadata(metadata)
	compiled.SetStateMetadata(metadata)
	constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
	want, err := typed.Layout(nil, constraints)
	if err != nil {
		b.Fatal(err)
	}
	got, err := compiled.Layout(nil, constraints)
	if err != nil {
		b.Fatal(err)
	}
	if got != want || !reflect.DeepEqual(switchPaintCommands(compiled), switchPaintCommands(typed)) {
		b.Fatal("compiled and typed paths produce different geometry or commands")
	}
	for _, tc := range []struct {
		name    string
		control *Switch
	}{
		{"TypedDefaults", typed},
		{"CompiledSnapshot", compiled},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := tc.control.Layout(nil, constraints); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
