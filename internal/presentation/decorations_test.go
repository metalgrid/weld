package presentation

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("CSS-targeted Prism layers", func() {
	DescribeTable("matches dense Prism values for each reachable state and palette",
		func(fallback bool) {
			sources, err := css.ReadThemeFiles("../../themes/prism/base.css", "../../themes/prism/light.css", "../../themes/prism/dark.css")
			Expect(err).NotTo(HaveOccurred())
			if fallback {
				// Only the sparse planner bounds diagnostic source name lengths.
				sources[0].Name = strings.Repeat("x", maxSubjectNameBytes+1)
			}
			denseSpecs := []SubjectSpec{
				{Key: "window", Classes: []string{"window"}},
				{Key: "button", Classes: []string{"button"}, States: decorationStates(Hovered | Focused | Checked | Disabled)},
				{Key: "track", Classes: []string{"track"}, States: decorationStates(Focused | Disabled)},
				{Key: "status", Classes: []string{"prism", "syncing"}, States: decorationStates(Pressed)},
			}
			sparseSpecs := slices.Clone(denseSpecs)
			for i := range sparseSpecs {
				sparseSpecs[i].OmitDecorations = true
				sparseSpecs[i].OptionalDecorations = true
			}
			dense, err := NewSubjects(denseSpecs, css.ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			sparse, err := NewSparseSubjectsWithValidator(sparseSpecs, css.ThemeLight, nil)
			Expect(err).NotTo(HaveOccurred())
			for _, bindings := range []*Bindings{dense, sparse} {
				Expect(bindings.Reload(sources[:1], sources[1:2], sources[2:])).To(Succeed())
			}
			for _, theme := range []css.Theme{css.ThemeLight, css.ThemeDark} {
				Expect(dense.SwitchTheme(theme)).To(Succeed())
				Expect(sparse.SwitchTheme(theme)).To(Succeed())
				denseFrame, _ := dense.Snapshot()
				frame, _ := sparse.Snapshot()
				Expect(frame.data.palettes.plan == nil).To(Equal(fallback))
				for _, spec := range denseSpecs {
					for _, state := range append([]State{0}, spec.States...) {
						got, ok := frame.Lookup(spec.Key, state)
						Expect(ok).To(BeTrue())
						want, ok := denseFrame.Lookup(spec.Key, state)
						Expect(ok).To(BeTrue())
						Expect(got.Surface()).To(Equal(want.Surface()), "%s state %d", spec.Key, state)
						Expect(got.Fill()).To(Equal(want.Fill()), "%s state %d", spec.Key, state)
						for part, name := range partNames {
							Expect(got.Slots(Part(part))).To(Equal(want.Slots(Part(part))), "%s state %d part %s", spec.Key, state, name)
							if name != "" {
								named, found := got.PartSlots(name)
								Expect(named).To(Equal(got.Slots(Part(part))))
								if !reflect.DeepEqual(want.Slots(Part(part)), Slots{}) {
									Expect(found).To(BeTrue(), "%s state %d part %s", spec.Key, state, name)
								}
							}
						}
					}
				}
				window, _ := frame.Lookup("window", 0)
				_, hasMark := window.PartSlots("mark")
				Expect(hasMark).To(BeFalse())
				Expect(testing.AllocsPerRun(100, func() {
					binding, _ := frame.Lookup("status", Pressed)
					_ = binding.Surface()
					_ = binding.Fill()
					_ = binding.Slots(Highlight)
					_, _ = binding.PartSlots("mark")
				})).To(BeZero())
			}
		},
		Entry("with sparse representatives", false),
		Entry("with the same stylesheet text through dense fallback", true),
	)

	It("regroups on layer-only edits and rolls back a rejected inactive palette", func() {
		a := SubjectSpec{Key: "a", ID: "a", Type: "switch", States: []State{Focused}, OmitDecorations: true, OptionalDecorations: true,
			Parts: []string{"track"}, OptionalParts: []string{"thumb"}}
		b, plain := a, a
		b.Key, b.ID = "b", "b"
		plain.Key, plain.ID, plain.OptionalDecorations = "plain", "plain", false
		reject := errors.New("test rejected dark focus glow")
		bindings, err := NewSparseSubjectsWithValidator([]SubjectSpec{a, b, plain}, css.ThemeLight, func(f Frame) error {
			states, _ := f.HostStates("a")
			binding, _ := f.Lookup("a", Focused)
			if f.ActiveTheme() == css.ThemeDark && states&(1<<Focused) != 0 && binding.Slots(Glow).RGBA("background-color").R == 0xff {
				return reject
			}
			return nil
		})
		Expect(err).NotTo(HaveOccurred())
		base := sparseSource(`switch { background-color: #222; } switch::part(thumb) { width: 3px; }`)
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		old, _ := bindings.Snapshot()
		Expect(old.data.palettes.plan.Styles(css.ThemeLight).Len()).To(Equal(3))
		before, _ := old.Lookup("a", Focused)
		_, found := before.PartSlots("glow")
		Expect(found).To(BeFalse())
		Expect(bindings.Reload(base, nil, sparseSource(`#a:focus::part(glow) { background-color: #f00; }`))).To(MatchError(reject))
		current, _ := bindings.Snapshot()
		Expect(current).To(Equal(old))

		Expect(bindings.Reload(base, sparseSource(`switch::part(top) { background-color: #0000; }`),
			sparseSource(`#a:focus::part(glow) { background-color: #900; } #b:focus::part(mark) {}`))).To(Succeed())
		light, _ := bindings.Snapshot()
		Expect(light.Generation()).To(Equal(old.Generation() + 1))
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		dark, _ := bindings.Snapshot()
		Expect(dark.data.palettes.plan.Styles(css.ThemeDark).Len()).To(BeNumerically(">", 3))
		states, _ := dark.HostStates("a")
		Expect(states).To(Equal(uint64(1 | 1<<Focused)))
		states, _ = dark.HostStates("b")
		Expect(states).To(Equal(uint64(1)))
		focused, _ := dark.Lookup("a", Focused)
		Expect(focused.Slots(Glow).RGBA("background-color").R).To(Equal(uint8(0x99)))
		Expect(focused.Surface()).NotTo(Equal(before.Surface()))
		_, found = focused.PartSlots("top") // Active in the other palette.
		Expect(found).To(BeTrue())
		Expect(focused.Slots(Top)).To(BeZero())
		lightFocus, _ := light.Lookup("a", Focused)
		transparent, found := lightFocus.Slots(Top).Color("background-color")
		Expect(found).To(BeTrue())
		Expect(transparent.A).To(BeZero())
		thumb, found := focused.PartSlots("thumb")
		Expect(found).To(BeTrue())
		Expect(thumb.Pixels("width", 0)).To(Equal(float32(3)))
		track, found := focused.PartSlots("track")
		Expect(found).To(BeTrue())
		Expect(track).To(BeZero())
		other, _ := dark.Lookup("b", Focused)
		_, found = other.PartSlots("glow")
		Expect(found).To(BeFalse())
		_, found = other.PartSlots("mark") // An empty rule does not activate a layer.
		Expect(found).To(BeFalse())
		nonOptIn, _ := light.Lookup("plain", 0)
		_, found = nonOptIn.PartSlots("top")
		Expect(found).To(BeFalse())
		Expect(nonOptIn.Surface()).To(Equal(before.Surface()))

		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		merged, _ := bindings.Snapshot()
		Expect(merged.data.palettes.plan.Styles(css.ThemeDark).Len()).To(Equal(3))
		after, _ := merged.Lookup("a", Focused)
		Expect(after.Surface()).To(Equal(before.Surface()))
		Expect(focused.Slots(Glow).RGBA("background-color").R).To(Equal(uint8(0x99)))
		_, found = before.PartSlots("glow")
		Expect(found).To(BeFalse())
	})

	It("supports 4096 opted-in hosts without spending active name or subject budgets on absent layers", func() {
		specs := make([]SubjectSpec, css.MaxSparseHosts)
		for i := range specs {
			id := fmt.Sprintf("id-%04d", i)
			// Fill the aggregate active name budget with identities and fixed parts alone.
			class := strings.Repeat("x", maxSparseNameBytes/css.MaxSparseHosts-len(id)-len("switch")-len("trackthumb"))
			specs[i] = SubjectSpec{Key: id, ID: id, Type: "switch", Classes: []string{class}, Parts: []string{"track", "thumb"},
				OmitDecorations: true, OptionalDecorations: true}
		}
		bindings, err := NewSparseSubjectsWithValidator(specs, css.ThemeLight, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(&bindings.sparse.hosts[0].OptionalParts[0] == &bindings.sparse.hosts[len(specs)-1].OptionalParts[0]).To(BeTrue())
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		old, _ := bindings.Snapshot()
		Expect(old.data.palettes.plan.Styles(css.ThemeLight).Len()).To(Equal(2))
		last, ok := old.Lookup(specs[len(specs)-1].Key, 0)
		Expect(ok).To(BeTrue())
		_, found := last.PartSlots("top")
		Expect(found).To(BeFalse())
		Expect(bindings.Reload(sparseSource(`switch::part(top) { background-color: #fff; }`), nil, nil)).To(MatchError(ContainSubstring("aggregate host name size limit")))
		current, _ := bindings.Snapshot()
		Expect(current).To(Equal(old))
	})

	It("counts targeted typed layers in the expanded dense fallback limit", func() {
		const size = css.MaxSubjects / 2
		specs := make([]SubjectSpec, size)
		for i := range specs {
			id := fmt.Sprintf("id-%d", i)
			specs[i] = SubjectSpec{Key: id, ID: id, Type: "switch", OmitDecorations: true, OptionalDecorations: true}
		}
		bindings, err := NewSparseSubjectsWithValidator(specs, css.ThemeLight, nil)
		Expect(err).NotTo(HaveOccurred())
		base := []css.Source{{Name: strings.Repeat("x", maxSubjectNameBytes+1)}}
		Expect(bindings.Reload(base, nil, nil)).To(Succeed())
		old, _ := bindings.Snapshot()
		Expect(old.data.palettes.plan).To(BeNil())
		base[0].Text = `switch::part(fill) { background-color: #fff; }`
		Expect(bindings.Reload(base, nil, nil)).To(MatchError(ContainSubstring("dense fallback: presentation: registry subject limit")))
		current, _ := bindings.Snapshot()
		Expect(current).To(Equal(old))
	})

	It("rejects misuse of the sparse opt-in and still reserves all built-in names", func() {
		spec := SubjectSpec{Key: "key", OptionalDecorations: true}
		_, err := NewSubjects([]SubjectSpec{spec}, css.ThemeLight)
		Expect(err).To(MatchError(ContainSubstring("optional decorations require sparse registration")))
		_, err = NewSparseSubjectsWithValidator([]SubjectSpec{spec}, css.ThemeLight, nil)
		Expect(err).To(MatchError(ContainSubstring("requires OmitDecorations")))
		spec.OmitDecorations = true
		for _, name := range partNames[1:] {
			ordinary := spec
			ordinary.Parts = []string{name}
			_, err = NewSparseSubjectsWithValidator([]SubjectSpec{ordinary}, css.ThemeLight, nil)
			Expect(err).To(MatchError(ContainSubstring("reserved part")))
			ordinary.Parts, ordinary.OptionalParts = nil, []string{name}
			_, err = NewSparseSubjectsWithValidator([]SubjectSpec{ordinary}, css.ThemeLight, nil)
			Expect(err).To(MatchError(ContainSubstring("reserved part")))
		}
		spec.Parts = make([]string, maxSparseParts-len(partNames)+2)
		_, err = NewSparseSubjectsWithValidator([]SubjectSpec{spec}, css.ThemeLight, nil)
		Expect(err).To(MatchError(ContainSubstring("part count limit")))
	})
})

func decorationStates(mask State) []State {
	var states []State
	for state := State(1); state <= allStates; state++ {
		if state&^mask == 0 {
			states = append(states, state)
		}
	}
	return states
}

var _ = Describe("Dense presentation with selected built-ins", func() {
	It("keeps typed built-ins and named parts at the correct offsets in each state", func() {
		spec := SubjectSpec{Key: "key", Type: "switch", States: []State{Checked}, Parts: []string{"label"},
			OmitDecorations: true, activeDecorations: 1<<Highlight | 1<<Mark}
		bindings, err := NewSubjects([]SubjectSpec{spec}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sparseSource(`
			switch::part(top) { width: 1px; }
			switch::part(highlight) { width: 2px; }
			switch::part(mark) { width: 3px; }
			switch::part(label) { width: 4px; }
			switch:checked::part(mark) { width: 5px; }
		`), nil, nil)).To(Succeed())
		frame, _ := bindings.Snapshot()
		for state, markWidth := range map[State]float32{0: 3, Checked: 5} {
			binding, ok := frame.Lookup("key", state)
			Expect(ok).To(BeTrue())
			Expect(binding.Slots(Highlight).Pixels("width", 0)).To(Equal(float32(2)))
			Expect(binding.Slots(Mark).Pixels("width", 0)).To(Equal(markWidth))
			mark, ok := binding.PartSlots("mark")
			Expect(ok).To(BeTrue())
			Expect(mark).To(Equal(binding.Slots(Mark)))
			label, ok := binding.PartSlots("label")
			Expect(ok).To(BeTrue())
			Expect(label.Pixels("width", 0)).To(Equal(float32(4)))
			_, ok = binding.PartSlots("top")
			Expect(ok).To(BeFalse())
			Expect(binding.Slots(Top)).To(BeZero())
		}
	})
})
