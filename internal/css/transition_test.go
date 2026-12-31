package css

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("CSS transitions", func() {
	It("compiles the supported paint properties into canonical timings", func() {
		registry := mustRegistry(Subject{Root: true}, Subject{Type: "knob"})
		styles, err := Compile(registry, []Source{{"base.css", `
			knob { TrAnSiTiOn: COLOR 0ms, background-color/**/160ms EASE-OUT,
				selection-color .2s ease-in, border-color 2e2ms ease-in-out 17.5ms,
				shadow-color 1ms 60S, border-radius 120ms linear, gradient 60000ms; }
		`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		root, _ := styles.Style(0)
		Expect(root.Transitions()).To(BeNil())
		style, _ := styles.Style(1)
		timings := style.Transitions()
		Expect(timings).NotTo(BeNil())
		for name, want := range map[string]Transition{
			"color":            {Easing: "ease"},
			"background-color": {Duration: 160 * time.Millisecond, Easing: "ease-out"},
			"selection-color":  {Duration: 200 * time.Millisecond, Easing: "ease-in"},
			"border-color":     {Duration: 200 * time.Millisecond, Delay: 17500 * time.Microsecond, Easing: "ease-in-out"},
			"shadow-color":     {Duration: time.Millisecond, Delay: time.Minute, Easing: "ease"},
			"border-radius":    {Duration: 120 * time.Millisecond, Easing: "linear"},
			"gradient":         {Duration: time.Minute, Easing: "ease"},
		} {
			got, ok := timings.Lookup(name)
			Expect(ok).To(BeTrue(), name)
			Expect(got).To(Equal(want), name)
		}
		got, ok := timings.Lookup("width")
		Expect(ok).To(BeFalse())
		Expect(got).To(BeZero())

		*timings = Transitions{}
		_, ok = style.Transitions().Lookup("color")
		Expect(ok).To(BeTrue(), "changing a returned copy must not change the style")
	})

	DescribeTable("rejects an invalid list without returning any assignments",
		func(raw, message string) {
			assignments, err := compileProperty("transition", propertyTestTokens(raw))
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(assignments).To(BeNil())
		},
		Entry("empty", "", "empty transition entry"),
		Entry("leading comma", ",color 1ms", "empty transition entry"),
		Entry("trailing comma", "color 1ms, /**/", "empty transition entry"),
		Entry("empty middle item", "color 1ms,, gradient 2ms", "empty transition entry"),
		Entry("repeated property", "color 0ms, COLOR 1ms", "duplicate transition property"),
		Entry("mixed none", "color 1ms, none", "unsupported transition property"),
		Entry("none with a duration", "none 1ms", "unsupported transition property"),
		Entry("wildcard", "all 1ms", "unsupported transition property"),
		Entry("layout", "width 1ms", "unsupported transition property"),
		Entry("shadow geometry", "shadow 1ms", "unsupported transition property"),
		Entry("skin", "background-image 1ms", "unsupported transition property"),
		Entry("missing duration", "color", "missing transition duration"),
		Entry("easing before duration", "color ease 1ms", "transition duration"),
		Entry("unitless zero", "color 0", "transition duration"),
		Entry("unsupported unit", "color 1us", "transition duration"),
		Entry("negative duration", "color -1ms", "transition duration"),
		Entry("negative beyond floating-point range", "color -1e-9999s", "transition duration"),
		Entry("overlong duration", "color 60.0001s", "transition duration"),
		Entry("overflowing duration", "color 1e9999s", "transition duration"),
		Entry("unsupported easing", "color 1ms step-start", "unsupported transition easing"),
		Entry("easing function", "color 1ms steps(2)", "separator"),
		Entry("negative delay", "color 1ms ease -1ms", "transition delay"),
		Entry("overlong delay", "color 1ms linear 60001ms", "transition delay"),
		Entry("easing after delay", "color 1ms 2ms linear", "unexpected field after transition delay"),
		Entry("extra field", "color 1ms ease 2ms auto", "too many fields"),
	)

	It("cascades a list as one declaration and distinguishes none from absence", func() {
		registry := mustRegistry(Subject{Root: true}, Subject{Type: "knob"}, Subject{Type: "knob", Hover: true}, Subject{Type: "knob", Part: "rim"})
		styles, err := Compile(registry, []Source{{"base.css", `
			knob { transition: color 1ms, gradient 2ms; }
			knob:hover { transition: NoNe; }
			knob { transition: border-color 3ms; }
		`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		plain, _ := styles.Style(1)
		_, found := plain.Transitions().Lookup("border-color")
		Expect(found).To(BeTrue())
		_, found = plain.Transitions().Lookup("gradient")
		Expect(found).To(BeFalse())
		hovered, _ := styles.Style(2)
		Expect(hovered.Transitions()).NotTo(BeNil())
		Expect(*hovered.Transitions()).To(BeZero())
		part, _ := styles.Style(3)
		Expect(part.Transitions()).To(BeNil())
		_, found = part.Transitions().Lookup("color")
		Expect(found).To(BeFalse())
	})

	It("expands transition lists in sparse host and part scopes for each palette", func() {
		hosts := []SparseHost{{Subject: Subject{Type: "knob"}, Allowed: StateHover, OptionalParts: []string{"rim"}}}
		base := []Source{{"base.css", `
			:root { --duration: 50ms; }
			knob { --timings: background-color var(--duration), gradient 1s; transition: var(--timings); }
			knob:hover { --duration: 80ms; }
			knob:hover::part(rim) { transition: var(--missing, border-color var(--duration) linear, shadow-color 2s); }
		`}}
		dark := []Source{{"dark.css", `knob:hover { --duration: .12s; }`}}
		plan, err := CompileSparse(hosts, base, nil, dark)
		Expect(err).NotTo(HaveOccurred())
		for _, c := range []struct {
			theme Theme
			state State
			part  string
			name  string
			want  Transition
		}{
			{ThemeLight, 0, "", "background-color", Transition{Duration: 50 * time.Millisecond, Easing: "ease"}},
			{ThemeLight, StateHover, "", "background-color", Transition{Duration: 80 * time.Millisecond, Easing: "ease"}},
			{ThemeDark, StateHover, "rim", "border-color", Transition{Duration: 120 * time.Millisecond, Easing: "linear"}},
			{ThemeDark, StateHover, "rim", "shadow-color", Transition{Duration: 2 * time.Second, Easing: "ease"}},
		} {
			index, ok := plan.Lookup(0, c.state, c.part)
			Expect(ok).To(BeTrue())
			style, ok := plan.Styles(c.theme).Style(index)
			Expect(ok).To(BeTrue())
			got, ok := style.Transitions().Lookup(c.name)
			Expect(ok).To(BeTrue())
			Expect(got).To(Equal(c.want))
		}
		badDark := []Source{{"broken.css", `knob:focus::part(rim) { transition: width 20ms; }`}}
		badPlan, err := CompileSparse(hosts, base, nil, badDark)
		Expect(err).To(MatchError(ContainSubstring("unsupported transition property")))
		Expect(badPlan).To(BeNil())
	})

	It("rolls back both palettes when an expanded transition loses a field separator", func() {
		registry := mustRegistry(Subject{Root: true}, Subject{Type: "knob"})
		r, err := NewReloader(registry, ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		good := []Source{{"base.css", `knob { transition: color 1ms; }`}}
		Expect(r.Reload(good, nil, nil)).To(Succeed())
		before, _ := r.Snapshot()
		badDark := []Source{{"broken.css", `knob { --name: color; transition: var(--name)150ms; }`}}
		newLight := []Source{{"light.css", `knob { transition: none; }`}}
		err = r.Reload(good, newLight, badDark)
		Expect(err).To(MatchError(ContainSubstring("expected a separator")))
		Expect(err).To(MatchError(ContainSubstring("reload dark: broken.css:1:35:")))
		after, ok := r.Snapshot()
		Expect(ok && after == before).To(BeTrue())
	})
})
