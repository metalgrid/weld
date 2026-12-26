package css

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Compile cascade", func() {
	It("ranks the strongest matching group member, then uses the last declaration per longhand", func() {
		r := mustRegistry(Subject{Type: "knob", ID: "volume", Classes: []string{"on"}}, Subject{Root: true})
		styles, err := Compile(r, []Source{{"base.css", `
			#missing, knob { text-color: #111; }
			#volume, knob { width: 10px; }
			knob.on { color: #222; width: 90px; }
			knob { padding: 1px 2px; padding-left: 3px; item-gap: 4px; }
			knob.on { padding-right: 5px; }
		`}, {"base-tweaks.css", `knob { gap: 6px; }`}}, []Source{{"theme.css", `
			knob { padding-top: 7px; padding: 8px; gap: 9px; }
			knob.on { text-color: #333; }
		`}, {"theme-tweaks.css", `knob { item-gap: 10px; padding-left: 11px; }`}})
		Expect(err).NotTo(HaveOccurred())
		Expect(styles.Len()).To(Equal(2))
		style, ok := styles.Style(0)
		Expect(ok).To(BeTrue())
		Expect(style.values).To(Equal(map[propertySlot]propertyValue{
			"color": rgbaValue{0x33, 0x33, 0x33, 255}, "width": lengthValue{px: 10},
			"gap": lengthValue{px: 10}, "padding-top": lengthValue{px: 8}, "padding-right": lengthValue{px: 5},
			"padding-bottom": lengthValue{px: 8}, "padding-left": lengthValue{px: 11},
		}))
		root, ok := styles.Style(1)
		Expect(ok).To(BeTrue())
		Expect(root.values).To(BeEmpty())
		for _, index := range []int{-1, 2} {
			_, ok := styles.Style(index)
			Expect(ok).To(BeFalse())
		}
	})

	It("inherits resolved variables from the exact host state and does not inherit typed properties", func() {
		r := mustRegistry(
			Subject{Part: "thumb", Type: "switch", Classes: []string{"compact", "on"}, Checked: true},
			Subject{Type: "switch", Classes: []string{"on", "compact"}},
			Subject{Root: true},
			Subject{Type: "switch", Classes: []string{"on", "compact", "on"}, Checked: true},
			Subject{Type: "switch", Part: "thumb", Classes: []string{"compact", "on"}},
		)
		styles, err := Compile(r, []Source{{"base.css", `
			:root { --Tone: #111; --fixed: var(--Tone); width: 99px; }
			switch { --Tone: #222; --host: var(--Tone); color: var(--fixed); }
			switch:checked { --Tone: #333; }
			switch::part(thumb) {
				--Tone: #444;
				background-color: var(--host);
				border-color: var(--Tone);
				selection-color: var(--fixed);
				width: var(--absent, var(--Width, 0px));
			}
			switch:checked::part(thumb) { width: auto; }
		`}}, []Source{{"theme.css", `:root { --Tone: #555; }`}})
		Expect(err).NotTo(HaveOccurred())
		for index, expected := range []map[propertySlot]propertyValue{
			{"background-color": rgbaValue{0x33, 0x33, 0x33, 255}, "border-color": rgbaValue{0x44, 0x44, 0x44, 255}, "selection-color": rgbaValue{0x55, 0x55, 0x55, 255}, "width": lengthValue{auto: true}},
			{"color": rgbaValue{0x55, 0x55, 0x55, 255}},
			{"width": lengthValue{px: 99}},
			{"color": rgbaValue{0x55, 0x55, 0x55, 255}},
			{"background-color": rgbaValue{0x22, 0x22, 0x22, 255}, "border-color": rgbaValue{0x44, 0x44, 0x44, 255}, "selection-color": rgbaValue{0x55, 0x55, 0x55, 255}, "width": lengthValue{}},
		} {
			style, _ := styles.Style(index)
			Expect(style.values).To(Equal(expected), "subject index %d", index)
		}
	})

	It("validates a matching declaration in each registered scope", func() {
		r := mustRegistry(Subject{Root: true}, Subject{Type: "knob"}, Subject{Type: "knob", Hover: true})
		styles, err := Compile(r, []Source{{"base.css", `
			:root { --width: 1px; }
			knob:hover { --width: #abc; width: 2px; }
		`}}, []Source{{"theme.css", `knob { width: var(--width); }`}})
		Expect(styles).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring(`theme.css:1:15: invalid value for property "width"`)))
	})

	It("does not evaluate shadowed or unregistered variables", func() {
		r := mustRegistry(Subject{Root: true}, Subject{Type: "knob"})
		styles, err := Compile(r, []Source{{"base.css", `
			other { --cycle: var(--cycle); color: #222; }
			:root { --cycle: var(--cycle); --cycle: #123; }
			knob { color: var(--cycle); }
		`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		style, _ := styles.Style(1)
		Expect(style.values["color"]).To(Equal(rgbaValue{0x11, 0x22, 0x33, 255}))
	})

	It("checks unused fallbacks without evaluating their variable names", func() {
		r := mustRegistry(Subject{Root: true})
		styles, err := Compile(r, []Source{{"base.css", `:root {
			--x: 1px;
			--safe: var(--x, var(--safe));
			--quoted: "var(bad)";
			width: var(--safe, var(--missing)); /* var(bad) */
		}`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		root, _ := styles.Style(0)
		Expect(root.values["width"]).To(Equal(lengthValue{px: 1}))
	})

	It("charges selector scans only against the exact part bucket", func() {
		subjects := []Subject{{Root: true}}
		for i := range MaxSubjects / 2 {
			subjects = append(subjects, Subject{Type: "knob", ID: fmt.Sprintf("knob-%d-%s", i, strings.Repeat("x", 512))})
		}
		r := mustRegistry(subjects...)
		const declaration = `knob { color: #123; }`
		styles, err := Compile(r, []Source{{"parts.css", strings.Repeat(`knob::part(unregistered), `, 32) + declaration}}, nil)
		Expect(err).NotTo(HaveOccurred())
		style, _ := styles.Style(1)
		Expect(style.values["color"]).To(Equal(rgbaValue{0x11, 0x22, 0x33, 255}))

		styles, err = Compile(r, []Source{{"hosts.css", strings.Repeat(`other, `, 32) + declaration}}, nil)
		Expect(styles).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("cascade work limit exceeded")))
	})

	It("charges nested variable syntax scans even in unregistered declarations", func() {
		r := mustRegistry(Subject{Root: true})
		const depth = 24
		text := "other { --x: " + strings.Repeat("var(--unused,", depth) +
			"/*" + strings.Repeat("x", 192<<10) + "*/1px" + strings.Repeat(")", depth) + " }"
		styles, err := Compile(r, []Source{{"large.css", text}}, nil)
		Expect(styles).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("cascade work limit exceeded")))
	})

	DescribeTable("rejects invalid input without returning a partial style vector",
		func(css, message string) {
			r := mustRegistry(Subject{Root: true}, Subject{Type: "knob"}, Subject{Type: "knob", Part: "thumb"})
			styles, err := Compile(r, []Source{{"invalid.css", css}}, nil)
			Expect(styles).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("invalid selector even when its block is empty", `other > knob {}`, "selector combinators"),
		Entry("invalid unmatched literal", `other { width: 10%; }`, "invalid value"),
		Entry("invalid expanded indicator size", `:root { --size: auto; } knob { indicator-size: var(--size, 1px); }`, `invalid value for property "indicator-size"`),
		Entry("indicator size with undefined variable", `knob { indicator-size: var(--missing); }`, "undefined variable"),
		Entry("unknown unmatched property", `other { font-weight: bold; }`, "unknown property"),
		Entry("unknown variable-dependent property", `other { font-weight: var(--absent); }`, "unknown property"),
		Entry("no validation scope even with a fallback", `knob:hover { width: var(--missing, 1px); }`, "no registered validation scope"),
		Entry("unregistered part", `knob::part(track) { width: var(--missing, 1px); }`, "no registered validation scope"),
		Entry("a matching member does not excuse a losing invalid declaration", `knob, other { width: var(--absent); width: 1px; }`, "undefined variable"),
		Entry("unused root cycle", `:root { --a: var(--b); --b: var(--a); }`, "variable cycle"),
		Entry("unused host cycle", `knob { --a: var(--a, 2px); }`, "variable cycle"),
		Entry("unused part cycle", `knob::part(thumb) { --a: var(--a); }`, "variable cycle"),
		Entry("host variable cannot see a part override", `knob { --a: var(--b); } knob::part(thumb) { --b: 1px; }`, "undefined variable"),
		Entry("root variable cannot see host override", `:root { --a: var(--b); } knob { --b: 1px; }`, "undefined variable"),
	)

	DescribeTable("reports original file positions rather than synthetic offsets",
		func(css, offending string, line, column int) {
			r := mustRegistry(Subject{Root: true}, Subject{Type: "knób"})
			styles, err := Compile(r, []Source{{"base.css", `:root { --bad: 1%; }`}}, []Source{{"theme.css", css}})
			Expect(styles).To(BeNil())
			d, ok := errors.AsType[*ParseDiagnostic](err)
			Expect(ok).To(BeTrue(), "%v", err)
			start := strings.Index(css, offending)
			Expect(start).To(BeNumerically(">=", 0))
			Expect(d.Name).To(Equal("theme.css"))
			Expect(d.Line).To(Equal(line))
			Expect(d.Column).To(Equal(column))
			Expect(d.Span).To(Equal(Span{start, start + len(offending)}))
			cause, ok := errors.AsType[*Diagnostic](d)
			if ok {
				Expect(cause.Span).To(Equal(d.Span))
			}
		},
		Entry("literal token", "/*λ*/\r\n    knob { width: 1%; }", "1%", 2, 19),
		Entry("expanded value from a different source", `knób { width: var(--bad) 2px; }`, "var(--bad) 2px", 1, 15),
		Entry("empty expansion", `knób { width: var(--absent,); }`, "var(--absent,)", 1, 15),
		Entry("undefined variable reference", `knób { width: 1px var(--absent); }`, "var(--absent)", 1, 19),
		Entry("malformed shadowed variable", `:root{--x:var(bad);--x:1px}`, "var(bad)", 1, 11),
		Entry("malformed unregistered variable", `other{--x:var(bad)}`, "var(bad)", 1, 11),
		Entry("malformed unevaluated fallback", `:root{--x:1px;width:var(--x,var(bad))}`, "var(bad)", 1, 29),
		Entry("nested case-insensitive spelling in an unused fallback", ":root { --x: 1px; }\r\nknób { width: VAR(--x, f(var(--y, VAR(bad)))); }", "VAR(bad)", 2, 35),
		Entry("invalid property name", `knób { bogus: var(--absent); }`, "bogus", 1, 8),
		Entry("selector token", `knób[foo] { width: 1px; }`, "[", 1, 5),
	)

	It("requires each part to have a host in the same class and interaction state", func() {
		for _, part := range []Subject{
			{Type: "slider", ID: "left", Part: "thumb", Classes: []string{"on"}},
			{Type: "switch", ID: "right", Part: "thumb", Classes: []string{"on"}},
			{Type: "switch", ID: "left", Part: "thumb", Classes: []string{"other"}},
			{Type: "switch", ID: "left", Part: "thumb", Classes: []string{"on"}, Hover: true},
			{Type: "switch", ID: "left", Part: "thumb", Classes: []string{"on"}, Focus: true},
			{Type: "switch", ID: "left", Part: "thumb", Classes: []string{"on"}, Active: true},
			{Type: "switch", ID: "left", Part: "thumb", Classes: []string{"on"}, Disabled: true},
			{Type: "switch", ID: "left", Part: "thumb", Classes: []string{"on"}, Checked: true},
			{Type: "switch", ID: "left", Part: "thumb", Classes: []string{"on"}, Selected: true},
		} {
			r, err := NewRegistry([]Subject{{Root: true}, {Type: "switch", ID: "left", Classes: []string{"on"}}, part})
			Expect(r).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring("no registered host")))
		}
	})

	It("rejects missing roots, duplicate indices and oversized registries", func() {
		Expect(NewRegistry([]Subject{{Type: "knob"}})).Error().To(MatchError(ContainSubstring("requires a root")))
		Expect(NewRegistry([]Subject{{Root: true}, {Root: true}})).Error().To(MatchError(ContainSubstring("exactly one root")))
		Expect(NewRegistry([]Subject{{Root: true}, {Classes: []string{"b", "a"}}, {Classes: []string{"a", "b", "a"}}})).Error().To(MatchError(ContainSubstring("duplicates")))
		Expect(NewRegistry(make([]Subject, MaxSubjects+1))).Error().To(MatchError(ContainSubstring("subject limit")))
		Expect(NewRegistry([]Subject{{Root: true, ID: strings.Repeat("x", maxSubjectNameBytes+1)}})).Error().To(MatchError(ContainSubstring("size limit")))
	})

	It("caps source count and aggregate source bytes across base and theme", func() {
		r := mustRegistry(Subject{Root: true})
		Expect(Compile(r, make([]Source, MaxSources), []Source{{}})).Error().To(MatchError(ContainSubstring("source count limit")))
		blob := "/*" + strings.Repeat("x", MaxSourceBytes-4) + "*/"
		base := []Source{{"a", blob}, {"b", blob}, {"c", blob}, {"d", blob}}
		styles, err := Compile(r, base, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(styles.Len()).To(Equal(1))
		Expect(Compile(r, base, []Source{{"extra.css", " "}})).Error().To(MatchError(ContainSubstring("extra.css:1:1: cascade aggregate source byte limit")))
	})

	It("shares the expansion budget across definitions, occurrences, sources and subjects", func() {
		r := mustRegistry(Subject{Root: true}, Subject{Type: "knob", ID: "a"}, Subject{Type: "knob", ID: "b"})
		// Sixteen property expansions alone fit; the custom definition is
		// expanded once more before the properties can use it.
		definition := ":root { --raw: 1px /*" + strings.Repeat("x", (64<<10)-64) + "*/ 2px; --p: var(--raw); }"
		decl := "padding: var(--p);"
		base := []Source{{"base.css", definition + "#a {" + strings.Repeat(decl, 8) + "}"}}
		Expect(Compile(r, base, nil)).Error().NotTo(HaveOccurred())
		theme := []Source{{"theme.css", "#b {" + strings.Repeat(decl, 8) + "}"}}
		Expect(Compile(r, []Source{{"vars.css", definition}}, theme)).Error().NotTo(HaveOccurred())
		Expect(Compile(r, base, theme)).Error().To(MatchError(ContainSubstring("expanded variable byte limit")))
	})

	It("caps aggregate matching even when no selectors match", func() {
		subjects := []Subject{{Root: true}}
		classes := make([]string, maxSubjectClasses)
		for i := range classes {
			classes[i] = fmt.Sprintf("%04d%s", i, strings.Repeat("x", 28))
		}
		for i := 1; i < MaxSubjects; i++ {
			subjects = append(subjects, Subject{Type: "knob", ID: fmt.Sprint(i), Classes: classes})
		}
		r := mustRegistry(subjects...)
		// The second class test is charged even if the first fails to match.
		text := strings.Repeat("knob.missing.other { width: 1px; }", 2)
		Expect(Compile(r, []Source{{"matching.css", text}}, nil)).Error().To(MatchError(ContainSubstring("cascade work limit")))
	})

	It("caps repeated declaration work before queuing matching rules", func() {
		subjects := []Subject{{Root: true}}
		for i := 1; i < MaxSubjects; i++ {
			subjects = append(subjects, Subject{Type: "knob", ID: fmt.Sprint(i)})
		}
		r := mustRegistry(subjects...)
		text := "knob {" + strings.Repeat("width:1px;", 1024) + "}"
		Expect(Compile(r, []Source{{"rules.css", text}}, nil)).Error().To(MatchError(ContainSubstring("rules.css:1:1: cascade work limit")))
	})

	It("caps repeated copies of a large inherited variable scope", func() {
		subjects := []Subject{{Root: true}}
		for i := 1; i < MaxSubjects; i++ {
			subjects = append(subjects, Subject{Type: "knob", ID: fmt.Sprint(i)})
		}
		r := mustRegistry(subjects...)
		var text strings.Builder
		text.WriteString(":root {")
		for i := range 512 {
			fmt.Fprintf(&text, "--inherited-variable-%d: 1;", i)
		}
		text.WriteString("} knob {--local: 2;}")
		Expect(Compile(r, []Source{{"inherit.css", text.String()}}, nil)).Error().To(MatchError(ContainSubstring("cascade work limit")))
	})
})

func mustRegistry(subjects ...Subject) *Registry {
	r, err := NewRegistry(subjects)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return r
}

func TestCascadeConcurrentReads(t *testing.T) {
	classes := []string{"ready"}
	r, err := NewRegistry([]Subject{{Root: true}, {Type: "knob", Classes: classes}})
	if err != nil {
		t.Fatal(err)
	}
	classes[0] = "changed-after-registration"
	sources := []Source{{"base.css", `.ready {width: 4px; color: #abc;}`}}
	styles, err := Compile(r, sources, nil)
	if err != nil {
		t.Fatal(err)
	}
	sources[0] = Source{"next.css", `.ready {width: 5px; color: #abc;}`}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 200 {
				style, ok := styles.Style(1)
				if !ok || style.values["width"] != (lengthValue{px: 4}) || style.values["color"] != (rgbaValue{0xaa, 0xbb, 0xcc, 255}) {
					t.Errorf("unexpected published style: %+v", style)
					return
				}
			}
		})
	}
	wg.Go(func() {
		next, err := Compile(r, sources, nil)
		if err != nil {
			t.Error(err)
			return
		}
		style, _ := next.Style(1)
		if style.values["width"] != (lengthValue{px: 5}) {
			t.Errorf("unexpected next style: %+v", style)
		}
	})
	wg.Wait()
}

func FuzzCompileCascade(f *testing.F) {
	f.Add(`:root { --p: 1px var(--q, 2px); } knob { padding: var(--p); }`, `knob:hover::part(thumb) { color: #abc; }`)
	f.Add(`knob { --a: var(--b); --b: var(--a); }`, `knob { width: var(--a); }`)
	f.Add(`knob, #unregistered { text-color: #abcd; }`, `knob { color: #1234; }`)
	r, err := NewRegistry([]Subject{
		{Root: true}, {Type: "knob"}, {Type: "knob", Hover: true}, {Type: "knob", Hover: true, Part: "thumb"},
	})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, base, theme string) {
		styles, err := Compile(r, []Source{{"base.css", base}}, []Source{{"theme.css", theme}})
		if err == nil {
			if styles == nil || styles.Len() != 4 {
				t.Fatal("successful compile did not produce all subjects")
			}
			return
		}
		if styles != nil {
			t.Fatal("compile returned partial styles")
		}
		d, ok := errors.AsType[*ParseDiagnostic](err)
		if !ok {
			t.Fatalf("compile error has no source location: %v", err)
		}
		var source string
		switch d.Name {
		case "base.css":
			source = base
		case "theme.css":
			source = theme
		default:
			t.Fatalf("unexpected diagnostic source: %v", d)
		}
		if d.Span.Start < 0 || d.Span.End < d.Span.Start || d.Span.End > len(source) || d.Line < 1 || d.Column < 1 {
			t.Fatalf("invalid diagnostic location: %+v (%+v)", d, d.Span)
		}
	})
}
