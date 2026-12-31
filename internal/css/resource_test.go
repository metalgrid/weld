package css

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("CSS resource properties", func() {
	var registry *Registry

	BeforeEach(func() {
		registry = mustRegistry(Subject{Root: true}, Subject{Type: "button", ID: "save"},
			Subject{Type: "button", ID: "save", Part: "label"}, Subject{Type: "button", ID: "save", Part: "icon"})
	})

	It("preserves names and cascades each slot independently without inheriting it", func() {
		base := []Source{{"base.css", `
			:root { --face: 'Body Face'; --skin-key: "Rest"; }
			button { FONT-FAMILY: "Default"; background-image: skin(/*key*/ var(--skin-key)); }
			#save { font-family: var(--face); }
			button::part(label) { font-family: var(--missing, "Label É"); }
		`}}
		variant := []Source{{"variant.css", `
			button { font-family: "Lower Specificity"; background-image: none; }
			button::part(label) { background-image: var(--missing, skin('none')); }
		`}}
		styles, err := Compile(registry, base, variant)
		Expect(err).NotTo(HaveOccurred())
		host, _ := styles.Style(1)
		name, present := host.FontFamily()
		Expect(name).To(Equal("Body Face"))
		Expect(present).To(BeTrue())
		name, present = host.SkinName()
		Expect(name).To(BeEmpty())
		Expect(present).To(BeTrue())
		Expect(host.Alignment("font-family")).To(BeZero())
		Expect(host.Alignment("background-image")).To(BeZero())

		label, _ := styles.Style(2)
		name, present = label.FontFamily()
		Expect(name).To(Equal("Label É"))
		Expect(present).To(BeTrue())
		name, present = label.SkinName()
		Expect(name).To(Equal("none"))
		Expect(present).To(BeTrue())

		icon, _ := styles.Style(3)
		Expect(icon.FontFamily()).To(BeZero())
		Expect(icon.SkinName()).To(BeZero())
	})

	It("accepts up to 4096 name bytes rather than 4096 runes", func() {
		name := strings.Repeat("é", 2048)
		styles, err := Compile(registry, []Source{{"theme.css", `button { font-family: "` + name + `"; background-image: skin("` + name + `"); }`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		style, _ := styles.Style(1)
		face, present := style.FontFamily()
		Expect(present).To(BeTrue())
		Expect(face).To(Equal(name))
		skin, present := style.SkinName()
		Expect(present).To(BeTrue())
		Expect(skin).To(Equal(name))
	})

	DescribeTable("rejects unsafe or empty quoted keys in either property", func(name, diagnostic string) {
		for _, declaration := range []string{`font-family: "` + name + `"`, `background-image: skin("` + name + `")`} {
			styles, err := Compile(registry, []Source{{"theme.css", "button { " + declaration + "; }"}}, nil)
			Expect(err).To(MatchError(ContainSubstring(diagnostic)))
			Expect(styles).To(BeNil())
		}
	},
		Entry("empty", "", "invalid"),
		Entry("Unicode whitespace only", " \u00a0\t", "invalid"),
		Entry("slash", "some/name", "invalid"),
		Entry("backslash", `some\name`, "invalid"),
		Entry("colon", "some:name", "invalid"),
		Entry("hex escape", `\42 ody`, "invalid"),
		Entry("NUL", "bad\x00name", "NUL byte is not allowed"),
		Entry("invalid UTF-8", "bad\xffname", "invalid UTF-8"),
		Entry("over 4096 bytes", strings.Repeat("é", 2048)+"x", "invalid"),
	)

	DescribeTable("rejects unsupported syntax", func(declaration, diagnostic string) {
		styles, err := Compile(registry, []Source{{"theme.css", "#unmatched { " + declaration + "; }"}}, nil)
		Expect(err).To(MatchError(ContainSubstring(diagnostic)))
		Expect(styles).To(BeNil())
	},
		Entry("font shorthand", `font: 12px "Body"`, `unknown property "font"`),
		Entry("background shorthand", `background: skin("Rest")`, `unknown property "background"`),
		Entry("unquoted family", `font-family: Body`, `invalid value for property "font-family"`),
		Entry("none is not a family keyword", `font-family: none`, `invalid value for property "font-family"`),
		Entry("family list", `font-family: "A", "B"`, `too many values for property "font-family"`),
		Entry("bare skin name", `background-image: "Rest"`, "expected skin() or none"),
		Entry("missing skin argument", `background-image: skin()`, "expected skin() or none"),
		Entry("unquoted skin argument", `background-image: skin(Rest)`, "invalid skin name"),
		Entry("multiple skin arguments", `background-image: skin("A", "B")`, `too many values for property "background-image"`),
		Entry("multiple images", `background-image: skin("A"), skin("B")`, `too many values for property "background-image"`),
		Entry("whitespace splits function token", `background-image: skin ("Rest")`, `too many values for property "background-image"`),
		Entry("uppercase function is not skin()", `background-image: SKIN("Rest")`, "expected skin() or none"),
		Entry("uppercase keyword is not none", `background-image: NONE`, "expected skin() or none"),
		Entry("URL", `background-image: url("Rest")`, "URL"),
	)

	It("does not re-lex tokens joined by variable substitution", func() {
		styles, err := Compile(registry, []Source{{"theme.css", `button { --function: skin; background-image: var(--function)("Rest"); }`}}, nil)
		Expect(err).To(MatchError(ContainSubstring(`property "background-image"`)))
		Expect(styles).To(BeNil())
	})

	It("resolves host states and optional parts in both sparse palettes", func() {
		hosts := []SparseHost{{Subject: Subject{Type: "button"}, Allowed: StateHover | StateActive, OptionalParts: []string{"icon"}}}
		base := []Source{{"base.css", `
			button { background-image: skin("Rest"); }
			button:hover { background-image: skin("Hover"); }
			button:active { background-image: none; }
			button::part(icon) { font-family: "Icons"; }
		`}}
		dark := []Source{{"dark.css", `button::part(icon) { font-family: "DarkIcons"; }`}}
		plan, err := CompileSparse(hosts, base, nil, dark)
		Expect(err).NotTo(HaveOccurred())

		for state, want := range map[State]string{0: "Rest", StateHover: "Hover", StateHover | StateActive: ""} {
			i, ok := plan.Lookup(0, state, "")
			Expect(ok).To(BeTrue())
			style, ok := plan.Styles(ThemeLight).Style(i)
			Expect(ok).To(BeTrue())
			name, present := style.SkinName()
			Expect(present).To(BeTrue())
			Expect(name).To(Equal(want))
		}
		i, ok := plan.Lookup(0, StateHover, "icon")
		Expect(ok).To(BeTrue())
		for palette, want := range map[Theme]string{ThemeLight: "Icons", ThemeDark: "DarkIcons"} {
			style, ok := plan.Styles(palette).Style(i)
			Expect(ok).To(BeTrue())
			name, present := style.FontFamily()
			Expect(present).To(BeTrue())
			Expect(name).To(Equal(want))
			Expect(style.SkinName()).To(BeZero())
		}
	})

	It("keeps the previous snapshot when the inactive palette has invalid resource syntax", func() {
		reloader, err := NewReloader(registry, ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		base := []Source{{"base.css", `button { font-family: "Body"; background-image: skin("Rest"); }`}}
		Expect(reloader.Reload(base, nil, nil)).To(Succeed())
		before, ok := reloader.Snapshot()
		Expect(ok).To(BeTrue())

		light := []Source{{"light.css", `button { font-family: "New"; }`}}
		dark := []Source{{"dark.css", `button { background-image: skin(Invalid); }`}}
		Expect(reloader.Reload(base, light, dark)).To(MatchError(ContainSubstring("css: reload dark")))
		after, ok := reloader.Snapshot()
		Expect(ok).To(BeTrue())
		Expect(after.Generation()).To(Equal(before.Generation()))
		style, _ := after.Style(ThemeLight, 1)
		name, present := style.FontFamily()
		Expect(present).To(BeTrue())
		Expect(name).To(Equal("Body"))

		Expect(reloader.Reload(base, light, nil)).To(Succeed())
		style, _ = before.Style(ThemeLight, 1)
		name, present = style.FontFamily()
		Expect(present).To(BeTrue())
		Expect(name).To(Equal("Body"))
	})

	It("invalidates geometry on font changes and only paint on skin changes", func() {
		reloader, err := NewReloader(registry, ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		for _, step := range []struct {
			declarations string
			dirty        DirtyFlags
		}{
			{``, DirtyAll},
			{`font-family: "Body";`, DirtyAll},
			{`font-family: 'Body'; background-image: none;`, DirtyPaint},
			{`font-family: "Body"; background-image: skin("Rest");`, DirtyPaint},
			{`font-family: "Body"; background-image: skin('Rest');`, 0},
			{`font-family: "Body"; background-image: skin('rest');`, DirtyPaint},
			{`font-family: "body"; background-image: skin('rest');`, DirtyAll},
			{`background-image: skin('rest');`, DirtyAll},
			{``, DirtyPaint},
		} {
			Expect(reloader.Reload([]Source{{"base.css", "button { " + step.declarations + " }"}}, nil, nil)).To(Succeed())
			snapshot, ok := reloader.Snapshot()
			Expect(ok).To(BeTrue())
			Expect(snapshot.Dirty(1)).To(Equal(step.dirty), step.declarations)
		}
	})
})
