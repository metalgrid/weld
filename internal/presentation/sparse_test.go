package presentation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/surface"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Sparse presentation bindings", func() {
	It("rejects invalid sparse registrations before the first reload", func() {
		valid := SubjectSpec{Key: "widget", ID: "id", Classes: []string{"a", "b"}, OmitDecorations: true}
		for _, tc := range []struct {
			edit func(*SubjectSpec)
			want string
		}{
			{func(s *SubjectSpec) { s.OmitDecorations = false }, "OmitDecorations"},
			{func(s *SubjectSpec) { s.States = []State{Checked | Disabled} }, "full power set"},
			{func(s *SubjectSpec) { s.States = []State{0} }, "duplicate state"},
			{func(s *SubjectSpec) { s.States = []State{0x80} }, "invalid state"},
			{func(s *SubjectSpec) { s.States = make([]State, 64) }, "state count limit"},
			{func(s *SubjectSpec) { s.Parts = []string{"fill"} }, "reserved part"},
			{func(s *SubjectSpec) { s.Parts = []string{"track", "track"} }, "duplicate"},
			{func(s *SubjectSpec) { s.Parts = []string{""} }, "invalid part name"},
			{func(s *SubjectSpec) { s.Parts = make([]string, maxSparseParts+1) }, "part count limit"},
			{func(s *SubjectSpec) { s.OptionalParts = []string{"fill"} }, "reserved part"},
			{func(s *SubjectSpec) { s.Parts, s.OptionalParts = []string{"row"}, []string{"row"} }, "duplicate"},
			{func(s *SubjectSpec) { s.OptionalParts = []string{strings.Repeat("p", maxSubjectNameBytes+1)} }, "optional part name size limit"},
			{func(s *SubjectSpec) { s.Parts, s.OptionalParts = []string{"fixed"}, make([]string, maxSparseParts) }, "part count limit"},
			{func(s *SubjectSpec) { s.Classes = make([]string, maxSubjectClasses+1) }, "class or name size limit"},
			{func(s *SubjectSpec) { s.Classes = []string{"bad\x00class"} }, "invalid class name"},
			{func(s *SubjectSpec) { s.Parts = []string{strings.Repeat("p", 4096)} }, "class or name size limit"},
			{func(s *SubjectSpec) { s.Key = strings.Repeat("k", maxKeyBytes+1) }, "key size limit"},
		} {
			spec := valid
			tc.edit(&spec)
			_, err := NewSparseSubjectsWithValidator([]SubjectSpec{spec}, css.ThemeLight, nil)
			Expect(err).To(MatchError(ContainSubstring(tc.want)))
		}
		_, err := NewSparseSubjectsWithValidator([]SubjectSpec{valid, valid}, css.ThemeLight, nil)
		Expect(err).To(MatchError(ContainSubstring("duplicate key")))
		duplicate := valid
		duplicate.Key, duplicate.Classes = "other", []string{"b", "a", "a"}
		_, err = NewSparseSubjectsWithValidator([]SubjectSpec{valid, duplicate}, css.ThemeLight, nil)
		Expect(err).To(MatchError(ContainSubstring("duplicate CSS identity")))
		_, err = NewSparseSubjectsWithValidator(make([]SubjectSpec, css.MaxSparseHosts+1), css.ThemeLight, nil)
		Expect(err).To(MatchError(ContainSubstring("sparse host limit")))
		_, err = NewSparseSubjectsWithValidator(nil, css.Theme(99), nil)
		Expect(err).To(MatchError(ContainSubstring("invalid theme")))

		specs := sparseTestHosts(1100)
		wide := strings.Repeat("x", 4000)
		for i := range specs {
			specs[i].Classes = []string{wide}
		}
		_, err = NewSparseSubjectsWithValidator(specs, css.ThemeLight, nil)
		Expect(err).To(MatchError(ContainSubstring("aggregate host name size limit")))
	})

	It("registers optional parts only when targeted and owns the capabilities across reloads", func() {
		specs := []SubjectSpec{{Key: "key", Type: "list", Parts: []string{"fixed"}, OptionalParts: []string{"row"}, OmitDecorations: true}}
		_, err := NewSubjects(specs, css.ThemeLight)
		Expect(err).To(MatchError(ContainSubstring("optional parts require sparse registration")))
		bindings, err := NewSparseSubjectsWithValidator(specs, css.ThemeLight, nil)
		Expect(err).NotTo(HaveOccurred())
		specs[0].OptionalParts[0] = "changed"
		row := `list::part(row) { color: #123; }`
		for _, prefix := range []string{"", sparseSelectorOverflow()} {
			Expect(bindings.Reload(sparseSource(prefix), nil, nil)).To(Succeed())
			frame, _ := bindings.Snapshot()
			binding, _ := frame.Lookup("key", 0)
			_, ok := binding.PartSlots("row")
			Expect(ok).To(BeFalse())
			// Custom drawing distinguishes a legal empty part from an unknown name.
			empty, registered := frame.LookupPart("key", "row", 0)
			Expect(registered).To(BeTrue())
			_, present := empty.Color("color")
			Expect(present).To(BeFalse())
			_, registered = frame.LookupPart("key", "changed", 0)
			Expect(registered).To(BeFalse())
			_, ok = binding.PartSlots("fixed")
			Expect(ok).To(BeTrue())
			Expect(bindings.Reload(sparseSource(prefix+row), nil, nil)).To(Succeed())
			frame, _ = bindings.Snapshot()
			binding, _ = frame.Lookup("key", 0)
			slots, ok := binding.PartSlots("row")
			Expect(ok).To(BeTrue())
			Expect(slots.RGBA("color").R).To(Equal(uint8(0x11)))
		}
	})

	It("resolves cursor keywords on sparse hosts and parts without applying defaults", func() {
		bindings, err := NewSparseSubjectsWithValidator([]SubjectSpec{{
			Key: "handle", Type: "slider", OmitDecorations: true, States: []State{Hovered},
			Parts: []string{"track"}, OptionalParts: []string{"thumb"},
		}}, css.ThemeLight, nil)
		Expect(err).NotTo(HaveOccurred())
		base := sparseSource(`
			:root { --resize: EW-Resize; }
			slider { cursor: default; }
			slider:hover { cursor: auto; }
			slider:hover::part(thumb) { cursor: var(--resize); }
		`)
		dark := sparseSource(`slider:hover { --resize: ns-resize; }`)
		Expect(bindings.Reload(base, nil, dark)).To(Succeed())
		light, _ := bindings.Snapshot()
		expectCursor := func(slots Slots, want string) {
			keyword, explicit := slots.Alignment("cursor")
			ExpectWithOffset(1, keyword).To(Equal(want))
			ExpectWithOffset(1, explicit).To(Equal(want != ""))
		}

		normal, ok := light.Lookup("handle", 0)
		Expect(ok).To(BeTrue())
		expectCursor(normal.Slots(Host), "default")
		thumb, ok := normal.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		expectCursor(thumb, "")

		hover, ok := light.Lookup("handle", Hovered)
		Expect(ok).To(BeTrue())
		expectCursor(hover.Slots(Host), "auto")
		track, ok := hover.PartSlots("track")
		Expect(ok).To(BeTrue())
		expectCursor(track, "")
		thumb, ok = hover.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		expectCursor(thumb, "ew-resize")

		for _, bad := range []struct{ css, message string }{
			{`slider:hover { --resize: wait; }`, "invalid value for property \"cursor\""},
			{`unregistered { cursor: wait; }`, "invalid value for property \"cursor\""},
			{`slider { cursor: url(arrow.cur), pointer; }`, "URL tokens are not supported"},
		} {
			err := bindings.Reload(base, nil, sparseSource(bad.css))
			Expect(err).To(MatchError(ContainSubstring("reload dark")))
			Expect(err).To(MatchError(ContainSubstring(bad.message)))
			current, _ := bindings.Snapshot()
			Expect(current).To(Equal(light))
		}

		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		darkFrame, _ := bindings.Snapshot()
		hover, ok = darkFrame.Lookup("handle", Hovered)
		Expect(ok).To(BeTrue())
		thumb, ok = hover.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		expectCursor(thumb, "ns-resize")
	})

	It("keeps exact sparse capabilities and exposes all registered states for legacy dense bindings", func() {
		specs := []SubjectSpec{{Key: "key", Type: "switch", OmitDecorations: true, States: []State{Disabled}}}
		bindings, err := NewSparseSubjectsWithValidator(specs, css.ThemeDark, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sparseSource(`switch:checked { background-color: #aa0000; }`), nil, nil)).To(Succeed())
		f, _ := bindings.Snapshot()
		mask, ok := f.HostStates("key")
		Expect(ok).To(BeTrue())
		Expect(mask).To(Equal(uint64(1)))
		_, ok = f.Lookup("key", Checked)
		Expect(ok).To(BeFalse())
		Expect(sparseTestRed(f, "key", Disabled)).To(BeZero())

		specs[0].States = []State{Focused | Pressed, allStates}
		bindings, err = NewSubjects(specs, css.ThemeDark)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		f, _ = bindings.Snapshot()
		mask, ok = f.HostStates("key")
		Expect(ok).To(BeTrue())
		Expect(mask).To(Equal(uint64(1) | 1<<(Focused|Pressed) | 1<<allStates))
	})

	It("keeps a thousand hosts compact and remaps them without changing retained frames", func() {
		specs := sparseTestHosts(1000)
		bindings, err := NewSparseSubjectsWithValidator(specs, css.ThemeLight, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.catalog).To(BeNil())
		Expect(bindings.registry).To(BeNil())
		specs[0].Classes[0], specs[0].Parts[0], specs[0].States[0] = "changed", "changed", 0
		specs[0] = SubjectSpec{}
		Expect(bindings.Reload(sparseSource(`switch { background-color: #120000; }`), nil, nil)).To(Succeed())
		old, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		Expect(old.data.palettes.plan.Styles(css.ThemeLight).Len()).To(Equal(2)) // Root and one shared host.
		Expect(old.data.palettes.catalog).To(BeNil())
		Expect(old.data.palettes.paint).To(BeZero())
		for i := range 1000 {
			key := fmt.Sprintf("key-%d", i)
			mask, ok := old.HostStates(key)
			Expect(ok).To(BeTrue())
			Expect(mask).To(Equal(uint64(1)))
			Expect(sparseTestRed(old, key, allStates)).To(Equal(uint8(0x12)))
		}

		Expect(bindings.Reload(sparseSource(`
			switch { background-color: #230000; }
			.control:checked { background-color: #340000; }
			#id-0:disabled { background-color: #450000; }
			switch:checked::part(track) { width: 23px; }
		`), nil, sparseSource(`switch:selected { background-color: #670000; }`))).To(Succeed())
		light, _ := bindings.Snapshot()
		Expect(light.Generation()).To(Equal(uint64(2)))
		mask, ok := light.HostStates("key-0")
		Expect(ok).To(BeTrue())
		Expect(mask).To(Equal(sparseTestStateBits(Checked | Disabled | Selected)))
		mask, ok = light.HostStates("key-999")
		Expect(ok).To(BeTrue())
		Expect(mask).To(Equal(sparseTestStateBits(Checked | Selected)))
		Expect(sparseTestRed(light, "key-0", Hovered|Checked)).To(Equal(uint8(0x34)))
		Expect(sparseTestRed(light, "key-0", Disabled)).To(Equal(uint8(0x45)))
		Expect(sparseTestRed(light, "key-999", Disabled)).To(Equal(uint8(0x23)))
		Expect(sparseTestRed(old, "key-0", Checked|Disabled)).To(Equal(uint8(0x12)))
		b, _ := light.Lookup("key-0", Checked)
		track, ok := b.PartSlots("track")
		Expect(ok).To(BeTrue())
		Expect(track.Pixels("width", 0)).To(Equal(float32(23)))
		thumb, ok := b.PartSlots("thumb")
		Expect(ok).To(BeTrue())
		Expect(thumb).To(BeZero())
		for _, invalid := range []string{"", "fill", "missing"} {
			_, ok = b.PartSlots(invalid)
			Expect(ok).To(BeFalse())
		}
		Expect(b.Slots(Part(255))).To(BeZero())
		Expect(b.Surface()).To(Equal(surface.NewStyle(b.Slots(Host).style, surface.Parts{})))
		Expect(b.Fill()).To(Equal(surface.NewFill(css.Style{})))
		_, ok = light.Lookup("key-0", 0x80)
		Expect(ok).To(BeFalse())
		_, ok = light.HostStates("missing")
		Expect(ok).To(BeFalse())
		Expect(testing.AllocsPerRun(100, func() {
			b, _ := light.Lookup("key-0", Checked)
			_ = b.Slots(Host).RGBA("background-color")
			_, _ = b.PartSlots("track")
			_, _ = b.PartSlots("thumb")
			_ = b.Surface()
			_ = b.Fill()
			_, _ = light.HostStates("key-0")
		})).To(BeZero())

		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		dark, _ := bindings.Snapshot()
		Expect(sparseTestRed(dark, "key-0", Selected)).To(Equal(uint8(0x67)))
		Expect(sparseTestRed(light, "key-0", Selected)).To(Equal(uint8(0x23)))
	})

	It("validates both palettes and keeps the old publication when the inactive one fails", func() {
		rejected := errors.New("test rejected inactive palette")
		var candidates []Frame
		bindings, err := NewSparseSubjectsWithValidator(sparseTestHosts(1), css.ThemeLight, func(f Frame) error {
			candidates = append(candidates, f)
			states, _ := f.HostStates("key-0")
			if states&(1<<Disabled) != 0 && sparseTestRed(f, "key-0", Disabled) == 0xff {
				return rejected
			}
			return nil
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
		old, _ := bindings.Snapshot()
		Expect(bindings.Reload(nil, nil, sparseSource(`switch:disabled { background-color: #ff0000; }`))).To(MatchError(rejected))
		Expect(candidates).To(HaveLen(4))
		Expect(candidates[2].ActiveTheme()).To(Equal(css.ThemeLight))
		Expect(candidates[3].ActiveTheme()).To(Equal(css.ThemeDark))
		got, _ := bindings.Snapshot()
		Expect(got).To(Equal(old))
		Expect(bindings.Reload(nil, nil, sparseSource(`switch { background-color: #770000; }`))).To(Succeed())
		Expect(sparseTestRed(candidates[3], "key-0", Disabled)).To(Equal(uint8(0xff)))
	})

	It("can move from sparse to dense and back when a file reload exceeds only the sparse limit", func() {
		var validated []uint64
		bindings, err := NewSparseSubjectsWithValidator(sparseTestHosts(1), css.ThemeLight, func(f Frame) error {
			states, _ := f.HostStates("key-0")
			validated = append(validated, states)
			return nil
		})
		Expect(err).NotTo(HaveOccurred())
		dir := GinkgoT().TempDir()
		base, light, dark := filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css")
		Expect(os.WriteFile(base, []byte(`switch { background-color: #110000; }`), 0600)).To(Succeed())
		Expect(os.WriteFile(light, nil, 0600)).To(Succeed())
		Expect(os.WriteFile(dark, []byte(`switch:checked { background-color: #220000; }`), 0600)).To(Succeed())
		Expect(bindings.ReloadFiles(base, light, dark)).To(Succeed())
		first, _ := bindings.Snapshot()
		Expect(first.data.palettes.plan).NotTo(BeNil())
		Expect(os.WriteFile(base, []byte(sparseSelectorOverflow()+`switch { background-color: #330000; }`), 0600)).To(Succeed())
		Expect(bindings.ReloadFiles(base, light, dark)).To(Succeed())
		dense, _ := bindings.Snapshot()
		Expect(dense.data.palettes.plan).To(BeNil())
		Expect(dense.data.palettes.catalog).NotTo(BeNil())
		Expect(validated).To(Equal([]uint64{sparseTestStateBits(Checked), sparseTestStateBits(Checked), ^uint64(0), ^uint64(0)}))
		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		Expect(os.WriteFile(base, []byte(`switch { background-color: #440000; }`), 0600)).To(Succeed())
		Expect(bindings.ReloadFiles(base, light, dark)).To(Succeed())
		last, _ := bindings.Snapshot()
		Expect(last.data.palettes.plan).NotTo(BeNil())
		Expect(last.ActiveTheme()).To(Equal(css.ThemeDark))
		Expect(last.Generation()).To(Equal(uint64(4)))
		Expect(sparseTestRed(last, "key-0", Disabled)).To(Equal(uint8(0x44)))
		Expect(sparseTestRed(last, "key-0", Checked)).To(Equal(uint8(0x22)))
		Expect(sparseTestRed(dense, "key-0", Checked)).To(Equal(uint8(0x33)))
		Expect(sparseTestRed(first, "key-0", Checked)).To(Equal(uint8(0x11)))
	})

	It("reports errors from the full dense retry, or refuses it if the full registry cannot fit", func() {
		limited := sparseSource(sparseSelectorOverflow())
		invalid := sparseSource(`switch { width: bogus; }`)
		for _, count := range []int{1, 1000} {
			bindings, err := NewSparseSubjectsWithValidator(sparseTestHosts(count), css.ThemeLight, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(bindings.Reload(nil, nil, nil)).To(Succeed())
			first, _ := bindings.Snapshot()
			err = bindings.Reload(limited, nil, invalid)
			Expect(errors.Is(err, css.ErrSparseLimit)).To(BeTrue())
			if count == 1 {
				Expect(err.Error()).To(ContainSubstring("dense fallback: css: reload dark"))
			} else {
				Expect(err.Error()).To(ContainSubstring("dense fallback: presentation: registry subject limit"))
			}
			current, _ := bindings.Snapshot()
			Expect(current).To(Equal(first))
			err = bindings.Reload(nil, nil, invalid)
			Expect(err).To(MatchError(HavePrefix("css: reload dark: ")))
			Expect(errors.Is(err, css.ErrSparseLimit)).To(BeFalse())
			Expect(err.Error()).NotTo(ContainSubstring("dense fallback"))
		}
	})

	It("keeps readers consistent while writers reload and switch themes", func() {
		bindings, err := NewSparseSubjectsWithValidator(sparseTestHosts(1), css.ThemeLight, nil)
		Expect(err).NotTo(HaveOccurred())
		light := sparseSource(`switch { background-color: #110000; }`)
		dark := sparseSource(`switch { background-color: #220000; }`)
		Expect(bindings.Reload(nil, light, dark)).To(Succeed())
		start := make(chan struct{})
		failures := make(chan error, 6)
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				<-start
				var generation uint64
				for range 2500 {
					f, _ := bindings.Snapshot()
					b, ok := f.Lookup("key-0", allStates)
					_, partOK := b.PartSlots("thumb")
					want := [...]uint8{0x11, 0x22}[f.ActiveTheme()]
					if !ok || !partOK || f.Generation() < generation || b.Slots(Host).RGBA("background-color").R != want {
						failures <- fmt.Errorf("inconsistent frame at generation %d", f.Generation())
						return
					}
					generation = f.Generation()
				}
			})
		}
		wg.Go(func() {
			<-start
			for i := range 20 {
				var base []css.Source
				if i%2 == 0 {
					base = []css.Source{{Name: strings.Repeat("x", 4097)}} // Triggers only the sparse source-name limit.
				}
				if err := bindings.Reload(base, light, dark); err != nil {
					failures <- err
					return
				}
			}
		})
		wg.Go(func() {
			<-start
			for i := range 250 {
				if err := bindings.SwitchTheme(css.Theme(i % 2)); err != nil {
					failures <- err
					return
				}
			}
		})
		close(start)
		wg.Wait()
		Expect(failures).To(BeEmpty())
	})
})

func sparseTestHosts(count int) []SubjectSpec {
	specs := make([]SubjectSpec, count)
	for i := range specs {
		states := make([]State, allStates)
		for j := range states {
			states[j] = State(j + 1)
		}
		specs[i] = SubjectSpec{
			Key: fmt.Sprintf("key-%d", i), ID: fmt.Sprintf("id-%d", i), Type: "switch", Classes: []string{"control"},
			OmitDecorations: true, States: states, Parts: []string{"track", "thumb"},
		}
	}
	return specs
}

func sparseTestStateBits(mask State) uint64 {
	var states uint64
	for s := State(0); s <= allStates; s++ {
		if s&^mask == 0 {
			states |= uint64(1) << s
		}
	}
	return states
}

func sparseSource(text string) []css.Source { return []css.Source{{Name: "test.css", Text: text}} }

func sparseTestRed(f Frame, key string, s State) uint8 {
	b, ok := f.Lookup(key, s)
	Expect(ok).To(BeTrue())
	return b.Slots(Host).RGBA("background-color").R
}

func sparseSelectorOverflow() string {
	return strings.Repeat(strings.Repeat("x,", css.MaxSelectorsPerRule-1)+"x{}\n", (16<<10)/css.MaxSelectorsPerRule+1)
}
