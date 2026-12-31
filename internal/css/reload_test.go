package css

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("CSS reload", func() {
	var registry *Registry
	var reloader *Reloader
	BeforeEach(func() {
		registry = mustRegistry(Subject{Root: true}, Subject{Type: "knob"})
		var err error
		reloader, err = NewReloader(registry, ThemeLight)
		Expect(err).NotTo(HaveOccurred())
	})

	It("requires a valid registry and theme, and does not switch before the first publication", func() {
		Expect(NewReloader(nil, ThemeLight)).Error().To(MatchError(ContainSubstring("valid registry")))
		Expect(NewReloader(&Registry{}, ThemeLight)).Error().To(MatchError(ContainSubstring("valid registry")))
		Expect(NewReloader(registry, Theme(255))).Error().To(MatchError(ContainSubstring("invalid theme 255")))
		Expect(reloader.SwitchTheme(ThemeDark)).To(MatchError(ContainSubstring("before successful reload")))
		bad := []Source{{"bad.css", `knob { width: 10%; }`}}
		Expect(reloader.Reload(bad, nil, nil)).To(MatchError(ContainSubstring("bad.css")))
		_, ok := reloader.Snapshot()
		Expect(ok).To(BeFalse())
		Expect(reloader.Reload(nil, nil, nil)).To(Succeed())
		first, ok := reloader.Snapshot()
		Expect(ok).To(BeTrue())
		Expect(first.Generation()).To(Equal(uint64(1)))
		Expect(first.ActiveTheme()).To(Equal(ThemeLight))
		Expect(first.Len()).To(Equal(2))
		Expect(first.Dirty(0)).To(Equal(DirtyAll))
		Expect(first.Dirty(1)).To(Equal(DirtyAll))
		Expect(reloader.SwitchTheme(Theme(255))).To(MatchError(ContainSubstring("invalid theme 255")))
		Expect(reloader.SwitchTheme(ThemeLight)).To(Succeed())
		current, ok := reloader.Snapshot()
		Expect(ok && current == first).To(BeTrue())
		for _, index := range []int{-1, first.Len()} {
			_, ok := first.Style(ThemeLight, index)
			Expect(ok).To(BeFalse())
			Expect(first.Dirty(index)).To(BeZero())
		}
		_, ok = first.Style(Theme(255), 0)
		Expect(ok).To(BeFalse())
		style, ok := first.Style(ThemeDark, 0)
		Expect(ok).To(BeTrue())
		Expect(style.values).To(BeEmpty())
	})

	It("rolls back both variants and selection when the inactive variant fails", func() {
		var err error
		reloader, err = NewReloader(registry, ThemeDark)
		Expect(err).NotTo(HaveOccurred())
		light := []Source{{"light.css", `knob { color: #123; }`}}
		dark := []Source{{"dark.css", `knob { color: #456; }`}}
		Expect(reloader.Reload(nil, light, dark)).To(Succeed())
		first, _ := reloader.Snapshot()
		Expect(first.ActiveTheme()).To(Equal(ThemeDark))
		Expect(reloader.SwitchTheme(ThemeLight)).To(Succeed())
		before, _ := reloader.Snapshot()

		badDark := []Source{{"broken-dark.css", `knob { color: var(--missing); }`}}
		newLight := []Source{{"light.css", `knob { width: 10px; }`}}
		err = reloader.Reload(nil, newLight, badDark)
		Expect(err).To(MatchError(ContainSubstring("reload dark: broken-dark.css:1:15:")))
		diagnostic, ok := errors.AsType[*ParseDiagnostic](err)
		Expect(ok).To(BeTrue())
		Expect(diagnostic.Name).To(Equal("broken-dark.css"))
		current, ok := reloader.Snapshot()
		Expect(ok && current == before).To(BeTrue())

		Expect(reloader.SwitchTheme(ThemeDark)).To(Succeed())
		after, _ := reloader.Snapshot()
		Expect(after.Generation()).To(Equal(before.Generation() + 1))
		for _, theme := range []Theme{ThemeLight, ThemeDark} {
			original, _ := first.Style(theme, 1)
			style, ok := after.Style(theme, 1)
			Expect(ok).To(BeTrue())
			Expect(style).To(Equal(original))
		}
	})

	DescribeTable("diffs typed values at the affected index only",
		func(before, after string, want DirtyFlags) {
			Expect(reloader.Reload([]Source{{"base.css", before}}, nil, nil)).To(Succeed())
			first, _ := reloader.Snapshot()
			Expect(reloader.Reload([]Source{{"base.css", after}}, nil, nil)).To(Succeed())
			next, _ := reloader.Snapshot()
			Expect(next.Generation()).To(Equal(first.Generation() + 1))
			Expect(next.Dirty(0)).To(BeZero())
			Expect(next.Dirty(1)).To(Equal(want))
			Expect(first.Dirty(1)).To(Equal(DirtyAll))
		},
		Entry("typed equivalents", `knob { text-color: #ABC; width: 2px; }`, `knob { color: #aabbcc; width: 2; }`, DirtyFlags(0)),
		Entry("paint change", `knob { color: #000; }`, `knob { color: #fff; }`, DirtyPaint),
		Entry("paint addition", ``, `knob { color: transparent; }`, DirtyPaint),
		Entry("paint removal", `knob { border-radius: 0px; }`, ``, DirtyPaint),
		Entry("cursor addition", ``, `knob { cursor: auto; }`, DirtyFlags(0)),
		Entry("cursor removal", `knob { cursor: pointer; }`, ``, DirtyFlags(0)),
		Entry("cursor change alongside paint", `knob { cursor: grab; color: #000; }`, `knob { cursor: grabbing; color: #fff; }`, DirtyPaint),
		Entry("geometry change alongside paint", `knob { color: #000; width: auto; }`, `knob { color: #fff; width: 0; }`, DirtyAll),
		Entry("geometry addition", ``, `knob { width: 0; }`, DirtyAll),
		Entry("geometry removal", `knob { width: 0; }`, ``, DirtyAll),
		Entry("indicator size typed equivalents", `knob { indicator-size: 4.5PX; }`, `knob { INDICATOR-SIZE: 4.5; }`, DirtyFlags(0)),
		Entry("indicator size change", `knob { indicator-size: 4px; }`, `knob { indicator-size: 5px; }`, DirtyAll),
		Entry("indicator size addition", ``, `knob { indicator-size: 0; }`, DirtyAll),
		Entry("indicator size removal", `knob { indicator-size: 0px; }`, ``, DirtyAll),
		Entry("transition typed equivalents", `knob { transition: color 160ms 10ms, gradient 250ms linear; }`, `knob { transition: GRADIENT .25s LINEAR, color .16s ease .01s; }`, DirtyFlags(0)),
		Entry("transition duration change", `knob { transition: color 10ms; }`, `knob { transition: color 20ms; }`, DirtyPaint),
		Entry("transition delay change", `knob { transition: color 10ms; }`, `knob { transition: color 10ms 5ms; }`, DirtyPaint),
		Entry("transition easing change", `knob { transition: color 10ms; }`, `knob { transition: color 10ms linear; }`, DirtyPaint),
		Entry("transition list removal", `knob { transition: color 10ms; }`, `knob { transition: none; }`, DirtyPaint),
		Entry("transition none addition", ``, `knob { transition: none; }`, DirtyPaint),
		Entry("transition none removal", `knob { transition: none; }`, ``, DirtyPaint),
	)

	It("ignores inactive changes until selection and compares against the previously active values", func() {
		light := []Source{{"light.css", `knob { color: #abc; }`}}
		Expect(reloader.Reload(nil, light, nil)).To(Succeed())
		dark := []Source{{"dark.css", `knob { color: #def; }`}}
		Expect(reloader.Reload(nil, light, dark)).To(Succeed())
		second, _ := reloader.Snapshot()
		Expect(second.Generation()).To(Equal(uint64(2)))
		Expect(second.Dirty(1)).To(BeZero())
		Expect(reloader.SwitchTheme(ThemeDark)).To(Succeed())
		third, _ := reloader.Snapshot()
		Expect(third.Generation()).To(Equal(uint64(3)))
		Expect(third.ActiveTheme()).To(Equal(ThemeDark))
		Expect(third.Dirty(1)).To(Equal(DirtyPaint))
		Expect(reloader.Reload(nil, light, dark)).To(Succeed())
		fourth, _ := reloader.Snapshot()
		Expect(fourth.Generation()).To(Equal(uint64(4)))
		Expect(fourth.ActiveTheme()).To(Equal(ThemeDark))
		Expect(fourth.Dirty(1)).To(BeZero())
	})

	It("switches precompiled track and thumb styles without mixing host states or retaining sources", func() {
		registry := mustRegistry(Subject{Root: true},
			Subject{Type: "switch"}, Subject{Type: "switch", Part: "track"}, Subject{Type: "switch", Part: "thumb"},
			Subject{Type: "switch", Checked: true}, Subject{Type: "switch", Checked: true, Part: "track"},
			Subject{Type: "switch", Checked: true, Part: "thumb"})
		reloader, err := NewReloader(registry, ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		base := []Source{{"base.css", `
			switch { --tone: #111; }
			switch:checked { --tone: #222; }
			switch::part(track) { background-color: var(--tone); }
			switch::part(thumb) { width: 8px; }
		`}}
		dark := []Source{{"dark.css", `
			switch:checked { --tone: #333; }
			switch:checked::part(thumb) { width: 9px; }
		`}}
		Expect(reloader.Reload(base, nil, dark)).To(Succeed())
		before, _ := reloader.Snapshot()
		base[0].Text, dark[0].Text = "{", "{"
		Expect(reloader.SwitchTheme(ThemeDark)).To(Succeed())
		after, _ := reloader.Snapshot()
		Expect(after.ActiveTheme()).To(Equal(ThemeDark))
		for i, want := range []DirtyFlags{0, 0, 0, 0, 0, DirtyPaint, DirtyAll} {
			Expect(after.Dirty(i)).To(Equal(want), "registry index %d", i)
		}
		for _, test := range []struct {
			snapshot Snapshot
			index    int
			slot     propertySlot
			value    propertyValue
		}{
			{before, 5, "background-color", rgbaValue{0x22, 0x22, 0x22, 255}},
			{before, 6, "width", lengthValue{px: 8}},
			{after, 2, "background-color", rgbaValue{0x11, 0x11, 0x11, 255}},
			{after, 3, "width", lengthValue{px: 8}},
			{after, 5, "background-color", rgbaValue{0x33, 0x33, 0x33, 255}},
			{after, 6, "width", lengthValue{px: 9}},
		} {
			style, ok := test.snapshot.Style(test.snapshot.ActiveTheme(), test.index)
			Expect(ok).To(BeTrue())
			Expect(style.values[test.slot]).To(Equal(test.value))
		}
	})

	It("reads snapshots without allocating", func() {
		Expect(reloader.Reload(nil, nil, nil)).To(Succeed())
		allocations := testing.AllocsPerRun(100, func() {
			snapshot, ok := reloader.Snapshot()
			if !ok || snapshot.Generation() != 1 || snapshot.Len() != 2 || snapshot.Dirty(1) != DirtyAll {
				panic("unexpected snapshot")
			}
			if _, ok := snapshot.Style(snapshot.ActiveTheme(), 1); !ok {
				panic("missing style")
			}
		})
		Expect(allocations).To(BeZero())
	})

	It("publishes coherent generations to concurrent readers while serializing reloads and switches", func() {
		light := []Source{{"light.css", `knob { color: #111; }`}}
		dark := []Source{{"dark.css", `knob { color: #222; }`}}
		Expect(reloader.Reload([]Source{{"base.css", `knob { width: 1px; }`}}, light, dark)).To(Succeed())
		const reloaders, readers, iterations = 2, 4, 50
		var readWG, writeWG sync.WaitGroup
		ready, stop := make(chan struct{}, readers), make(chan struct{})
		for range readers {
			readWG.Go(func() {
				defer GinkgoRecover()
				var generation uint64
				ready <- struct{}{}
				for {
					snapshot, ok := reloader.Snapshot()
					Expect(ok).To(BeTrue())
					Expect(snapshot.Generation()).To(BeNumerically(">=", generation))
					generation = snapshot.Generation()
					l, ok := snapshot.Style(ThemeLight, 1)
					Expect(ok).To(BeTrue())
					d, ok := snapshot.Style(ThemeDark, 1)
					Expect(ok).To(BeTrue())
					Expect(l.values["width"]).To(Equal(d.values["width"]))
					Expect(l.values["color"]).To(Equal(rgbaValue{0x11, 0x11, 0x11, 255}))
					Expect(d.values["color"]).To(Equal(rgbaValue{0x22, 0x22, 0x22, 255}))
					Expect(snapshot.ActiveTheme().valid()).To(BeTrue())
					Expect(snapshot.Dirty(1)).To(Or(Equal(DirtyAll), Equal(DirtyPaint)))
					select {
					case <-stop:
						return
					default:
					}
				}
			})
		}
		for range readers {
			<-ready
		}
		for writer := range reloaders {
			writeWG.Go(func() {
				defer GinkgoRecover()
				for i := range iterations {
					width := 2 + writer*iterations + i
					base := []Source{{"base.css", fmt.Sprintf("knob { width: %dpx; }", width)}}
					Expect(reloader.Reload(base, light, dark)).To(Succeed())
				}
			})
		}
		writeWG.Go(func() {
			defer GinkgoRecover()
			for i := range iterations {
				Expect(reloader.SwitchTheme([2]Theme{ThemeDark, ThemeLight}[i%2])).To(Succeed())
			}
		})
		writeWG.Wait()
		close(stop)
		readWG.Wait()
		last, ok := reloader.Snapshot()
		Expect(ok).To(BeTrue())
		Expect(last.Generation()).To(Equal(uint64(1 + (reloaders+1)*iterations)))
		Expect(last.ActiveTheme()).To(Equal(ThemeLight))
	})
})
