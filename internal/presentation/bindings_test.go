package presentation_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestPresentation(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Compiled presentation bindings")
}

const engaged = presentation.Hovered | presentation.Focused | presentation.Pressed

var _ = Describe("Compiled presentation bindings", func() {
	var bindings *presentation.Bindings

	BeforeEach(func() {
		specs := []presentation.ClassSpec{
			{Class: "sample", States: []presentation.State{engaged, engaged | presentation.Checked, presentation.Selected, presentation.Disabled | presentation.Checked}},
			{Class: "neighbor"},
		}
		var err error
		bindings, err = presentation.New(specs, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		specs[0].States[0] = presentation.Pressed
		specs[0].Class = "changed"
	})

	It("resolves only the registered combinations and keeps names and slot types distinct", func() {
		Expect(bindings.Reload(sources(`
			:root { --ink: #123456; }
			.sample { color: var(--ink); width: auto; height: 0px; }
			.sample:hover:focus:active { height: 12px; }
			.sample:hover:focus:active:checked::part(mark) { background-color: #cccccc; }
			.sample:selected { color: #777777; }
			.sample:disabled:checked { color: #444444; }
			.neighbor::part(mark) { background-color: #222222; }
		`), nil, nil)).To(Succeed())
		f, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		control, ok := f.Lookup("sample", engaged)
		Expect(ok).To(BeTrue())
		host := control.Slots(presentation.Host)
		Expect(host.Pixels("height", 90)).To(Equal(float32(12)))
		width, ok := host.Length("width")
		Expect(ok).To(BeTrue())
		Expect(width).To(Equal(css.Length{Auto: true}))
		Expect(host.Pixels("width", 90)).To(Equal(float32(90)))
		Expect(host.RGBA("color")).To(Equal(ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 255}))
		_, ok = host.Color("height")
		Expect(ok).To(BeFalse())
		Expect(control.Slots(presentation.Mark).RGBA("background-color")).To(BeZero())
		Expect(lookup(f, "sample", 0).Slots(presentation.Host).Pixels("height", 90)).To(BeZero())
		Expect(lookup(f, "sample", engaged|presentation.Checked).Slots(presentation.Mark).RGBA("background-color").R).To(Equal(uint8(0xcc)))
		Expect(lookup(f, "sample", presentation.Selected).Slots(presentation.Host).RGBA("color").R).To(Equal(uint8(0x77)))
		Expect(lookup(f, "sample", presentation.Disabled|presentation.Checked).Slots(presentation.Host).RGBA("color").R).To(Equal(uint8(0x44)))
		Expect(lookup(f, "neighbor", 0).Slots(presentation.Mark).RGBA("background-color").R).To(Equal(uint8(0x22)))
		_, ok = f.Lookup("sample", presentation.Pressed)
		Expect(ok).To(BeFalse())
		_, ok = f.Lookup("changed", 0)
		Expect(ok).To(BeFalse())
	})

	It("isolates independent registries and their publications", func() {
		other, err := presentation.New([]presentation.ClassSpec{{Class: "sample"}}, css.ThemeDark)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(nil, palette(0x10), palette(0x20))).To(Succeed())
		Expect(other.Reload(nil, palette(0x30), palette(0x40))).To(Succeed())
		first, _ := bindings.Snapshot()
		second, _ := other.Snapshot()
		Expect(painted(lookup(first, "sample", 0))).To(Equal([3]uint8{0x10, 0x10, 0x10}))
		Expect(painted(lookup(second, "sample", 0))).To(Equal([3]uint8{0x40, 0x40, 0x40}))
		_, present := second.Lookup("sample", engaged)
		Expect(present).To(BeFalse())
		_, present = first.Lookup("sample", engaged)
		Expect(present).To(BeTrue())
	})

	It("keeps old frame and binding values after reloads and switches", func() {
		Expect(bindings.Reload(nil, palette(0x10), palette(0x20))).To(Succeed())
		light, _ := bindings.Snapshot()
		oldBinding := lookup(light, "sample", 0)
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		dark, _ := bindings.Snapshot()
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		unchanged, _ := bindings.Snapshot()
		Expect(unchanged == dark).To(BeTrue())
		Expect(bindings.Reload(nil, palette(0x30), palette(0x40))).To(Succeed())
		reloadedDark, _ := bindings.Snapshot()
		Expect(reloadedDark.Generation()).To(Equal(dark.Generation() + 1))
		Expect(reloadedDark.ActiveTheme()).To(Equal(css.ThemeDark))
		Expect(painted(oldBinding)).To(Equal([3]uint8{0x10, 0x10, 0x10}))
		Expect(painted(lookup(light, "sample", 0))).To(Equal([3]uint8{0x10, 0x10, 0x10}))
		Expect(painted(lookup(dark, "sample", 0))).To(Equal([3]uint8{0x20, 0x20, 0x20}))
		Expect(painted(lookup(reloadedDark, "sample", 0))).To(Equal([3]uint8{0x40, 0x40, 0x40}))
		Expect(bindings.SwitchTheme(css.ThemeLight)).To(Succeed())
		reloadedLight, _ := bindings.Snapshot()
		Expect(painted(lookup(reloadedLight, "sample", 0))).To(Equal([3]uint8{0x30, 0x30, 0x30}))
	})

	It("does not publish either variant when the other fails", func() {
		broken := sources(`.sample { color: not-a-color; }`)
		Expect(bindings.Reload(nil, palette(0x10), broken)).To(MatchError(ContainSubstring("reload dark")))
		_, ready := bindings.Snapshot()
		Expect(ready).To(BeFalse())
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(MatchError(ContainSubstring("before successful reload")))
		Expect(bindings.Reload(nil, palette(0x10), palette(0x20))).To(Succeed())
		before, _ := bindings.Snapshot()
		Expect(bindings.Reload(nil, palette(0x30), broken)).To(MatchError(ContainSubstring("reload dark")))
		after, _ := bindings.Snapshot()
		Expect(after == before).To(BeTrue())
		Expect(after.Generation()).To(Equal(before.Generation()))
		Expect(painted(lookup(after, "sample", 0))).To(Equal([3]uint8{0x10, 0x10, 0x10}))
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		dark, _ := bindings.Snapshot()
		Expect(painted(lookup(dark, "sample", 0))).To(Equal([3]uint8{0x20, 0x20, 0x20}))
	})

	It("gives concurrent readers a matching typed style and paint cache", func() {
		Expect(bindings.Reload(nil, palette(0x10), palette(0x20))).To(Succeed())
		var readers sync.WaitGroup
		results := make(chan [3]uint8, 1)
		readers.Go(func() {
			defer close(results)
			for range 100 {
				f, _ := bindings.Snapshot()
				b, _ := f.Lookup("sample", 0)
				c := painted(b)
				if c[0] == 0 || c[0] != c[1] || c[0] != c[2] {
					results <- c
					return
				}
			}
		})
		for range 5 {
			Expect(bindings.Reload(nil, palette(0x30), palette(0x40))).To(Succeed())
			Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
			Expect(bindings.Reload(nil, palette(0x10), palette(0x20))).To(Succeed())
			Expect(bindings.SwitchTheme(css.ThemeLight)).To(Succeed())
		}
		readers.Wait()
		colors, mismatch := <-results
		Expect(mismatch).To(BeFalse(), "torn palette: %v", colors)
	})

	It("allocates nothing to acquire a frame and look up its values", func() {
		Expect(bindings.Reload(nil, palette(0x10), palette(0x20))).To(Succeed())
		var style surface.Style
		var fill surface.Fill
		var color ui.Color
		var width float32
		var foundUnknown bool
		allocations := testing.AllocsPerRun(100, func() {
			f, _ := bindings.Snapshot()
			b, _ := f.Lookup("sample", 0)
			style, fill = b.Surface(), b.Fill()
			color = b.Slots(presentation.Mark).RGBA("background-color")
			width = b.Slots(presentation.Host).Pixels("width", 0)
			_, foundUnknown = f.Lookup("missing", 0)
		})
		Expect(allocations).To(BeZero())
		Expect(style).NotTo(BeZero())
		Expect(fill).NotTo(BeZero())
		Expect(color.R).To(Equal(uint8(0x10)))
		Expect(width).To(Equal(float32(16)))
		Expect(foundUnknown).To(BeFalse())
	})
})

func sources(text string) []css.Source { return []css.Source{{Name: "test.css", Text: text}} }

func palette(red uint8) []css.Source {
	return sources(fmt.Sprintf(`
		:root { --ink: #%02x0000; }
		.sample { background-color: var(--ink); width: 16px; }
		.sample::part(top) { background-color: var(--ink); }
		.sample::part(fill) { color: var(--ink); background-color: #000000; }
		.sample::part(mark) { background-color: var(--ink); }
	`, red))
}

func lookup(f presentation.Frame, class string, state presentation.State) presentation.Binding {
	GinkgoHelper()
	b, ok := f.Lookup(class, state)
	Expect(ok).To(BeTrue())
	return b
}

func painted(b presentation.Binding) [3]uint8 {
	ctx := ui.NewPaintContext(ui.Point{})
	p := surface.Painter{Context: ctx}
	bounds := ui.Rect{Width: 40, Height: 20}
	p.Surface(bounds, b.Surface())
	p.Fill(bounds, b.Fill(), .5)
	commands := ctx.Commands()
	if len(commands) != 2 {
		return [3]uint8{}
	}
	return [3]uint8{b.Slots(presentation.Mark).RGBA("background-color").R, commands[0].Gradient.From.R, commands[1].Gradient.From.R}
}
