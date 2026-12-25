package widget

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// newCompiledHostBindings registers widget identities and their constructor
// defaults together so reload can validate the effective style of every host.
func newCompiledHostBindings(specs []compiledHostSpec, initial css.Theme) (*presentation.Bindings, error) {
	subjects := make([]presentation.SubjectSpec, len(specs))
	for i, spec := range specs {
		subjects[i] = spec.subject
	}
	hosts := make(compiledHosts, len(specs))
	bindings, err := presentation.NewSubjectsWithValidator(subjects, initial, hosts.validate)
	if err != nil {
		return nil, err
	}
	for i, spec := range specs {
		hosts[i] = compiledHostSpec{
			subject: presentation.SubjectSpec{
				Key:    strings.Clone(spec.subject.Key),
				Type:   strings.Clone(spec.subject.Type),
				States: slices.Clone(spec.subject.States),
			},
			defaults: spec.defaults.clone(),
		}
	}
	return bindings, nil
}

func (hosts compiledHosts) validate(frame presentation.Frame) error {
	var errs []error
	for _, host := range hosts {
		for i := range 1 + len(host.subject.States) {
			var state presentation.State
			if i > 0 {
				state = host.subject.States[i-1]
			}
			if err := host.validateState(frame, state); err != nil {
				errs = append(errs, fmt.Errorf("widget: compiled host %.32q state %#x: %w", host.subject.Key, state, err))
			}
		}
	}
	return errors.Join(errs...)
}

var _ = ginkgo.Describe("Compiled widget theme validation", func() {
	ginkgo.DescribeTable("checks the effective style before the first publication",
		func(typeName, declarations string, image bool, shadow *ui.Shadow, failure string) {
			defaults := DefaultStyle()
			defaults.Padding = 3
			if image {
				defaults.Background = &ui.NineTile{Path: "track.png"}
			}
			defaults.Shadow = shadow
			bindings, err := newCompiledHostBindings([]compiledHostSpec{{
				subject: presentation.SubjectSpec{Key: "host", Type: typeName}, defaults: defaults,
			}}, css.ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			err = bindings.Reload([]css.Source{{Name: "base.css", Text: typeName + " { " + declarations + " }"}}, nil, nil)
			_, ok := bindings.Snapshot()
			if failure == "" {
				Expect(err).NotTo(HaveOccurred())
				Expect(ok).To(BeTrue())
				return
			}
			Expect(err).To(MatchError(ContainSubstring(`validate light palette: widget: compiled host "host" state 0x0: ` + failure)))
			Expect(ok).To(BeFalse())
		},
		ginkgo.Entry("partial padding matching the constructor default", "button", "padding-left: 3px;", false, nil, ""),
		ginkgo.Entry("partial padding disagreeing with the constructor default", "button", "padding-left: 8px;", false, nil, "widget: nonuniform effective padding"),
		ginkgo.Entry("zero font size", "button", "font-size: 0px;", false, nil, "widget: font size must be positive"),
		ginkgo.Entry("explicit radius above the paint limit", "button", "border-radius: 65px;", false, nil, "widget: invalid border radius"),
		ginkgo.Entry("Switch radius at the paint limit", "switch", "indicator-size: 128px;", false, nil, ""),
		ginkgo.Entry("Switch radius above the paint limit", "switch", "indicator-size: 130px;", false, nil, "ui: rounded rectangle radius"),
		ginkgo.Entry("Switch image replaces rounded fill", "switch", "indicator-size: 130px;", true, nil, ""),
		ginkgo.Entry("Switch image does not replace an inherited shadow radius", "switch", "indicator-size: 130px;", true, &ui.Shadow{}, "ui: shadow radius"),
		ginkgo.Entry("Switch image with explicit shadow radius", "switch", "indicator-size: 130px;", true, &ui.Shadow{Radius: 2}, ""),
	)

	ginkgo.It("rejects an inactive checked state without changing the generation or live paint and then accepts a valid file reload", func() {
		const checkedHover = presentation.Hovered | presentation.Checked
		defaults := DefaultStyle()
		specs := []compiledHostSpec{
			{subject: presentation.SubjectSpec{Key: "button", Type: "button"}, defaults: defaults},
			{subject: presentation.SubjectSpec{
				Key: "switch", Type: "switch", Parts: []string{"track", "thumb"},
				States: []presentation.State{presentation.Hovered, presentation.Checked, checkedHover},
			}, defaults: defaults},
		}
		bindings, err := newCompiledHostBindings(specs, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		// Mutating the input after construction cannot change validation coverage.
		specs[1].subject.States[2] = presentation.Selected
		specs[1].defaults.Padding = 3

		dir := ginkgo.GinkgoT().TempDir()
		base, light, dark := filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css")
		write := func(path, contents string) { Expect(os.WriteFile(path, []byte(contents), 0o600)).To(Succeed()) }
		write(base, `switch { padding-left: 8px; }`)
		write(light, `
			button, switch { color: #123; }
			switch:hover:checked::part(track) { background-color: #456; }
			switch:hover:checked::part(thumb) { background-color: #789; }
		`)
		write(dark, `switch:hover:checked { indicator-size: 30px; }`)
		Expect(bindings.ReloadFiles(base, light, dark)).To(Succeed())
		old, _ := bindings.Snapshot()
		Expect(old.Generation()).To(Equal(uint64(1)))

		button := NewButton("button", "Save", defaults, nil)
		state := NewSwitchState()
		control := NewSwitch("switch", "On", state, defaults, nil)
		control.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(button.attachHostCSS(bindings, "button")).To(Succeed())
		Expect(control.attachHostCSS(bindings, "switch")).To(Succeed())
		// Neither reload nor the layouts need the legacy stylesheet or inline paths.
		button.SetInlineStyle("padding: invalid")
		control.SetInlineStyle("padding: invalid")
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		buttonSize, err := button.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		switchSize, err := control.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		state.SetChecked(true)
		buttonPaint := hostPaintCommands(button)
		switchPaint := switchPaintCommands(control)
		Expect(switchPaint).To(HaveLen(3))
		Expect(switchPaint[0].Color.R).To(Equal(uint8(0x44)))
		Expect(switchPaint[1].Color.R).To(Equal(uint8(0x77)))
		Expect(switchPaint[2].Color.R).To(Equal(uint8(0x11)))

		write(light, `
			button, switch { color: #abc; }
			switch:hover:checked::part(track) { background-color: #def; }
			switch:hover:checked::part(thumb) { background-color: #fed; }
		`)
		write(dark, `switch:hover:checked { indicator-size: 130px; }`)
		Expect(bindings.ReloadFiles(base, light, dark)).To(MatchError(ContainSubstring(`validate dark palette: widget: compiled host "switch" state 0x9: ui: rounded rectangle radius`)))
		current, _ := bindings.Snapshot()
		Expect(current).To(Equal(old))
		Expect(switchPaintCommands(control)).To(Equal(switchPaint))
		Expect(button.Layout(nil, constraints)).To(Equal(buttonSize))
		Expect(control.Layout(nil, constraints)).To(Equal(switchSize))
		Expect(hostPaintCommands(button)).To(Equal(buttonPaint))
		Expect(switchPaintCommands(control)).To(Equal(switchPaint))

		write(dark, `switch:hover:checked { indicator-size: 32px; }`)
		Expect(bindings.ReloadFiles(base, light, dark)).To(Succeed())
		current, _ = bindings.Snapshot()
		Expect(current.Generation()).To(Equal(old.Generation() + 1))
		Expect(current.ActiveTheme()).To(Equal(css.ThemeLight))
		oldSwitch, _ := old.Lookup("switch", checkedHover)
		Expect(oldSwitch.Slots(presentation.Host).RGBA("color").R).To(Equal(uint8(0x11)))
		reloadedPaint := switchPaintCommands(control)
		for i, red := range [...]uint8{0xdd, 0xff, 0xaa} {
			Expect(reloadedPaint[i].Color.R).To(Equal(red))
			switchPaint[i].Color = reloadedPaint[i].Color
		}
		Expect(reloadedPaint).To(Equal(switchPaint)) // Live color changes without relayout.
		Expect(button.Layout(nil, constraints)).To(Equal(buttonSize))
		Expect(hostPaintCommands(button)).To(ContainElement(And(HaveField("Text", "Save"), HaveField("Color.R", uint8(0xaa)))))

		Expect(testing.AllocsPerRun(100, func() {
			if _, err := button.Layout(nil, constraints); err != nil {
				panic(err)
			}
			if _, err := control.Layout(nil, constraints); err != nil {
				panic(err)
			}
		})).To(BeZero())

		tall := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 10, Height: 130}, nil
		}}
		Expect(control.Layout(tall, constraints)).Error().To(MatchError(ContainSubstring("rounded rectangle radius")))
		Expect(switchPaintCommands(control)).To(Equal(switchPaint))
	})
})
