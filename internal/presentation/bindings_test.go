package presentation_test

import (
	"errors"
	"fmt"
	"strings"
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
			.sample:hover:focus:active { height: 12px; justify-content: flex-end; }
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
		justify, ok := host.Alignment("justify-content")
		Expect(ok).To(BeTrue())
		Expect(justify).To(Equal("end"))
		_, ok = host.Alignment("height")
		Expect(ok).To(BeFalse())
		_, ok = lookup(f, "sample", 0).Slots(presentation.Host).Alignment("justify-content")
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

	It("validates both prepared candidates before publishing, but never on reads or switches", func() {
		reject := errors.New("unsupported paint")
		var candidates []presentation.Frame
		var previous presentation.Frame
		bindings, err := presentation.NewSubjectsWithValidator([]presentation.SubjectSpec{{Key: "sample", Classes: []string{"sample"}}}, css.ThemeLight, func(frame presentation.Frame) error {
			published, _ := bindings.Snapshot()
			Expect(published).To(Equal(previous))
			candidates = append(candidates, frame)
			if painted(lookup(frame, "sample", 0))[0] == 0x20 {
				return reject
			}
			return nil
		})
		Expect(err).NotTo(HaveOccurred())

		err = bindings.Reload(nil, palette(0x10), palette(0x20))
		Expect(errors.Is(err, reject)).To(BeTrue())
		Expect(err).To(MatchError(ContainSubstring("validate dark palette")))
		_, ok := bindings.Snapshot()
		Expect(ok).To(BeFalse())
		Expect(candidates).To(HaveLen(2))
		Expect(candidates[0].ActiveTheme()).To(Equal(css.ThemeLight))
		Expect(candidates[1].ActiveTheme()).To(Equal(css.ThemeDark))

		Expect(bindings.Reload(nil, palette(0x30), palette(0x40))).To(Succeed())
		previous, ok = bindings.Snapshot()
		Expect(ok).To(BeTrue())
		Expect(previous.Generation()).To(Equal(uint64(1)))
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		current, _ := bindings.Snapshot()
		Expect(current.Generation()).To(Equal(uint64(2)))
		Expect(painted(lookup(current, "sample", 0))).To(Equal([3]uint8{0x40, 0x40, 0x40}))
		Expect(candidates).To(HaveLen(4))
		Expect(painted(lookup(candidates[1], "sample", 0))).To(Equal([3]uint8{0x20, 0x20, 0x20}))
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

var _ = Describe("Widget subject bindings", func() {
	It("cascades widget identity and state into the host and its named parts", func() {
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{
			{Key: "settings/volume", Type: "slider", ID: "volume", Classes: []string{"compact", "accent"}, States: []presentation.State{engaged}, Parts: []string{"track", "thumb"}},
			{Key: "settings/gain", Type: "slider", ID: "gain", Classes: []string{"compact"}, Parts: []string{"thumb"}},
		}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sources(`
			:root { --ink: #110000; }
			#volume { width: 40px; --ink: #220000; }
			slider.compact.accent { width: 30px; height: 12px; }
			.compact.accent { height: 10px; }
			slider { height: 8px; }
			#volume:hover:focus:active { --ink: #330000; }
			#volume:hover:focus:active::part(thumb) { width: 14px; }
			slider::part(thumb) { width: 8px; background-color: var(--ink); }
			#volume::part(track) { background-color: var(--ink); }
			#volume, #volume::part(top), #volume::part(mark) { background-color: var(--ink); }
			#volume::part(fill) { color: var(--ink); background-color: #000000; }
		`), nil, nil)).To(Succeed())
		frame, _ := bindings.Snapshot()
		active := lookup(frame, "settings/volume", engaged)
		Expect(active.Slots(presentation.Host).Pixels("width", 0)).To(Equal(float32(40)))
		Expect(active.Slots(presentation.Host).Pixels("height", 0)).To(Equal(float32(12)))
		thumb, ok := active.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		Expect(thumb.Pixels("width", 0)).To(Equal(float32(14)))
		Expect(thumb.RGBA("background-color").R).To(Equal(uint8(0x33)))
		track, ok := active.PartSlots("track")
		Expect(ok).To(BeTrue())
		Expect(track.RGBA("background-color").R).To(Equal(uint8(0x33)))
		mark, ok := active.PartSlots("mark")
		Expect(ok).To(BeTrue())
		Expect(mark.RGBA("background-color")).To(Equal(active.Slots(presentation.Mark).RGBA("background-color")))
		Expect(painted(active)).To(Equal([3]uint8{0x33, 0x33, 0x33}))

		rest := lookup(frame, "settings/volume", 0)
		thumb, ok = rest.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		Expect(thumb.Pixels("width", 0)).To(Equal(float32(8)))
		Expect(thumb.RGBA("background-color").R).To(Equal(uint8(0x22)))
		gain := lookup(frame, "settings/gain", 0)
		thumb, ok = gain.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		Expect(thumb.RGBA("background-color").R).To(Equal(uint8(0x11)))
		for _, name := range []string{"track", "Thumb", ""} {
			_, ok = gain.PartSlots(name)
			Expect(ok).To(BeFalse(), name)
		}
		for _, name := range []string{"volume", "slider", "compact"} {
			_, ok = frame.Lookup(name, engaged)
			Expect(ok).To(BeFalse(), name)
		}
		_, ok = frame.Lookup("settings/volume", presentation.Hovered)
		Expect(ok).To(BeFalse())
	})

	DescribeTable("rejects invalid registration without yielding bindings",
		func(want string, specs ...presentation.SubjectSpec) {
			bindings, err := presentation.NewSubjects(specs, css.ThemeLight)
			Expect(err).To(MatchError(ContainSubstring(want)))
			Expect(bindings).To(BeNil())
		},
		Entry("empty key", "empty key", presentation.SubjectSpec{Type: "slider"}),
		Entry("duplicate key", "duplicate key", presentation.SubjectSpec{Key: "slider", ID: "one"}, presentation.SubjectSpec{Key: "slider", ID: "two"}),
		Entry("duplicate CSS identity", "duplicates registry subject", presentation.SubjectSpec{Key: "one", Classes: []string{"b", "a"}}, presentation.SubjectSpec{Key: "two", Classes: []string{"a", "b"}}),
		Entry("implicit zero state", "duplicate state", presentation.SubjectSpec{Key: "slider", States: []presentation.State{0}}),
		Entry("duplicate state", "duplicate state", presentation.SubjectSpec{Key: "slider", States: []presentation.State{engaged, engaged}}),
		Entry("unknown state bit", "invalid state", presentation.SubjectSpec{Key: "slider", States: []presentation.State{128}}),
		Entry("empty part", "empty part", presentation.SubjectSpec{Key: "slider", Parts: []string{""}}),
		Entry("reserved part", "duplicate part", presentation.SubjectSpec{Key: "slider", Parts: []string{"fill"}}),
		Entry("duplicate part", "duplicate part", presentation.SubjectSpec{Key: "slider", Parts: []string{"thumb", "thumb"}}),
		Entry("too many parts", "subject limit", presentation.SubjectSpec{Key: "slider", Parts: make([]string, css.MaxSubjects)}),
		Entry("too many states", "subject limit", presentation.SubjectSpec{Key: "slider", States: make([]presentation.State, css.MaxSubjects)}),
		Entry("too many expanded subjects", "subject limit", presentation.SubjectSpec{Key: "slider", States: make([]presentation.State, 40), Parts: make([]string, 40)}),
		Entry("too many classes", "class or name size limit", presentation.SubjectSpec{Key: "slider", Classes: make([]string, 65)}),
		Entry("combined name size", "class or name size limit", presentation.SubjectSpec{Key: "slider", Type: strings.Repeat("a", 2048), Parts: []string{strings.Repeat("b", 2049)}}),
	)

	It("accepts a 4096-byte lookup key and rejects a 4097-byte key independently of CSS identity", func() {
		key := strings.Repeat("é", 2048)
		spec := presentation.SubjectSpec{Key: key, Type: "slider", ID: "volume"}
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{spec}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sources(`slider#volume { width: 16px; }`), nil, nil)).To(Succeed())
		frame, _ := bindings.Snapshot()
		Expect(lookup(frame, key, 0).Slots(presentation.Host).Pixels("width", 0)).To(Equal(float32(16)))

		spec.Key += "x"
		_, ok := frame.Lookup(spec.Key, 0)
		Expect(ok).To(BeFalse())
		bindings, err = presentation.NewSubjects([]presentation.SubjectSpec{spec}, css.ThemeLight)
		Expect(err).To(MatchError("presentation: key size limit exceeded (4096 bytes)"))
		Expect(bindings).To(BeNil())
	})

	It("keeps named parts and surface layers without allocating fill and mark targets", func() {
		spec := presentation.SubjectSpec{Key: "action", Classes: []string{"action"}, Parts: []string{"label"}}
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{spec.WithSurfaceParts()}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sources(`
			.action::part(label) { padding: 3px; }
			.action::part(top), .action::part(highlight), .action::part(shadow), .action::part(glow),
			.action::part(fill), .action::part(mark) { background-color: #123456; }
		`), nil, nil)).To(Succeed())
		frame, _ := bindings.Snapshot()
		binding := lookup(frame, spec.Key, 0)
		label, ok := binding.PartSlots("label")
		Expect(ok).To(BeTrue())
		Expect(label.Pixels("padding-top", 0)).To(Equal(float32(3)))
		for _, part := range []string{"top", "highlight", "shadow", "glow"} {
			slots, ok := binding.PartSlots(part)
			Expect(ok).To(BeTrue(), part)
			Expect(slots.RGBA("background-color").A).To(Equal(uint8(255)), part)
		}
		for _, part := range []string{"fill", "mark"} {
			_, ok := binding.PartSlots(part)
			Expect(ok).To(BeFalse(), part)
		}
	})

	It("counts the root, hosts and all parts against the registry limit", func() {
		// One root plus one host, six built-in parts and the additional parts.
		parts := make([]string, css.MaxSubjects-8)
		for i := range parts {
			parts[i] = fmt.Sprintf("part-%d", i)
		}
		spec := presentation.SubjectSpec{Key: "slider", Type: "slider", Parts: parts}
		_, err := presentation.NewSubjects([]presentation.SubjectSpec{spec}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		_, err = presentation.NewSubjects([]presentation.SubjectSpec{spec, {Key: "other", Type: "other"}}, css.ThemeLight)
		Expect(err).To(MatchError(ContainSubstring("subject limit")))
		_, err = presentation.New(make([]presentation.ClassSpec, css.MaxSubjects), css.ThemeLight)
		Expect(err).To(MatchError(ContainSubstring("subject limit")))
	})

	It("keeps registered subjects isolated from later edits to caller slices", func() {
		specs := []presentation.SubjectSpec{{Key: "key", Type: "slider", ID: "volume", Classes: []string{"compact"}, States: []presentation.State{engaged}, Parts: []string{"thumb"}}}
		bindings, err := presentation.NewSubjects(specs, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		specs[0].Classes[0], specs[0].Parts[0], specs[0].States[0] = "other", "other", presentation.Disabled
		specs[0] = presentation.SubjectSpec{}

		Expect(bindings.Reload(sources(`slider#volume.compact:hover:focus:active::part(thumb) { width: 16px; }`), nil, nil)).To(Succeed())
		frame, _ := bindings.Snapshot()
		binding := lookup(frame, "key", engaged)
		thumb, ok := binding.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		Expect(thumb.Pixels("width", 0)).To(Equal(float32(16)))
		_, ok = binding.PartSlots("other")
		Expect(ok).To(BeFalse())
		_, ok = frame.Lookup("key", presentation.Disabled)
		Expect(ok).To(BeFalse())
	})

	It("publishes complete named parts across concurrent reloads and switches", func() {
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: "slider", Type: "slider", Parts: []string{"thumb"}}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		base := sources(`slider { background-color: var(--ink); } slider::part(thumb) { background-color: var(--ink); }`)
		light := sources(`:root { --ink: #110000; }`)
		dark := sources(`:root { --ink: #220000; }`)
		Expect(bindings.Reload(base, light, dark)).To(Succeed())
		original, _ := bindings.Snapshot()
		Expect(bindings.Reload(base, light, sources(`slider::part(thumb) { width: red; }`))).To(MatchError(ContainSubstring("reload dark")))
		unchanged, _ := bindings.Snapshot()
		Expect(unchanged == original).To(BeTrue())

		var group sync.WaitGroup
		start := make(chan struct{})
		group.Go(func() {
			defer GinkgoRecover()
			<-start
			for range 10 {
				Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
				Expect(bindings.SwitchTheme(css.ThemeLight)).To(Succeed())
			}
		})
		group.Go(func() {
			defer GinkgoRecover()
			<-start
			for range 10 {
				Expect(bindings.Reload(base, sources(`:root { --ink: #330000; }`), dark)).To(Succeed())
			}
		})
		group.Go(func() {
			defer GinkgoRecover()
			<-start
			for range 200 {
				frame, _ := bindings.Snapshot()
				binding := lookup(frame, "slider", 0)
				part, ok := binding.PartSlots("thumb")
				Expect(ok).To(BeTrue())
				red := part.RGBA("background-color").R
				Expect(red).To(Equal(binding.Slots(presentation.Host).RGBA("background-color").R))
				if frame.ActiveTheme() == css.ThemeDark {
					Expect(red).To(Equal(uint8(0x22)))
				} else {
					Expect(red).To(BeElementOf(uint8(0x11), uint8(0x33)))
				}
			}
		})
		close(start)
		group.Wait()
		latest, _ := bindings.Snapshot()
		Expect(latest.Generation()).To(Equal(original.Generation() + 30))
		Expect(latest.ActiveTheme()).To(Equal(css.ThemeLight))
		var color ui.Color
		var found, missed bool
		Expect(testing.AllocsPerRun(100, func() {
			frame, _ := bindings.Snapshot()
			binding, _ := frame.Lookup("slider", 0)
			var part presentation.Slots
			part, found = binding.PartSlots("thumb")
			color = part.RGBA("background-color")
			_, missed = binding.PartSlots("unknown")
		})).To(BeZero())
		Expect(found).To(BeTrue())
		Expect(missed).To(BeFalse())
		Expect(color.R).To(Equal(uint8(0x33)))
		oldThumb, ok := lookup(original, "slider", 0).PartSlots("thumb")
		Expect(ok).To(BeTrue())
		Expect(oldThumb.RGBA("background-color").R).To(Equal(uint8(0x11)))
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
