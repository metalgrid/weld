package css

import (
	"image/color"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Compiled visual effects", func() {
	It("types generated effect declarations through variable expansion", func() {
		registry := mustRegistry(Subject{Root: true}, Subject{Type: "button"}, Subject{Type: "label"})
		styles, err := Compile(registry, []Source{{"effects.css", `
			:root {
				--direction: to/**/right; --stop: #01020304;
				--shadow: -128PX +128 64px 0 #09080706;
				--off: none;
			}
			button {
				gradient: LINEAR-GRADIENT(var(--direction), var(--stop), var(--unset, transparent));
				shadow: var(--shadow);
			}
			label { gradient: var(--off); shadow: NoNe; }
		`}}, nil)
		Expect(err).NotTo(HaveOccurred())

		root, _ := styles.Style(0)
		Expect(root.Gradient()).To(BeZero())
		Expect(root.Shadow()).To(BeZero())
		button, _ := styles.Style(1)
		gradient, ok := button.Gradient()
		Expect(ok).To(BeTrue())
		Expect(gradient).To(Equal(Gradient{Direction: GradientToRight, From: color.NRGBA{R: 1, G: 2, B: 3, A: 4}}))
		shadow, ok := button.Shadow()
		Expect(ok).To(BeTrue())
		Expect(shadow).To(Equal(Shadow{X: -128, Y: 128, Blur: 64}))
		ink, ok := button.Color("shadow-color")
		Expect(ok).To(BeTrue())
		Expect(ink).To(Equal(color.NRGBA{R: 9, G: 8, B: 7, A: 6}))
		label, _ := styles.Style(2)
		gradient, ok = label.Gradient()
		Expect(ok).To(BeTrue())
		Expect(gradient).To(Equal(Gradient{None: true}))
		shadow, ok = label.Shadow()
		Expect(ok).To(BeTrue())
		Expect(shadow).To(Equal(Shadow{None: true}))
		Expect(label.Color("shadow-color")).To(BeZero())
	})

	It("ranks effect geometry and the embedded shadow color in their canonical slots", func() {
		registry := mustRegistry(
			Subject{Root: true}, Subject{Type: "button", ID: "save"},
			Subject{Type: "button"}, Subject{Type: "button", Hover: true},
		)
		styles, err := Compile(registry, []Source{{"base.css", `
			#save { shadow-color: #111; gradient: none; }
			button { shadow-color: #222; shadow: 0 4 6 1 #333; }
			button:hover { shadow: 1 2 3 4 #444; }
		`}}, []Source{{"variant.css", `
			button { shadow-color: #555; gradient: linear-gradient(to bottom, #123, #456); }
			button:hover { shadow: none; }
		`}})
		Expect(err).NotTo(HaveOccurred())
		for i, red := range []uint8{0x11, 0x55, 0x44} {
			style, _ := styles.Style(i + 1)
			ink, ok := style.Color("shadow-color")
			Expect(ok).To(BeTrue())
			Expect(ink.R).To(Equal(red))
			gradient, ok := style.Gradient()
			Expect(ok).To(BeTrue())
			Expect(gradient.None).To(Equal(i == 0))
			shadow, ok := style.Shadow()
			Expect(ok).To(BeTrue())
			if i == 2 {
				Expect(shadow).To(Equal(Shadow{None: true}))
			} else {
				Expect(shadow).To(Equal(Shadow{Y: 4, Blur: 6, Spread: 1}))
			}
		}
		// With equal specificity, a later shorthand replaces an earlier longhand.
		styles, err = Compile(registry, []Source{{"order.css", `button { shadow-color: #111; shadow: 0 4 6 1 #123; }`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		button, _ := styles.Style(2)
		ink, ok := button.Color("shadow-color")
		Expect(ok).To(BeTrue())
		Expect(ink).To(Equal(color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}))
	})

	DescribeTable("rejects malformed or out-of-range effects even when overridden",
		func(declarations, message string) {
			registry := mustRegistry(Subject{Root: true}, Subject{Type: "button"})
			styles, err := Compile(registry, []Source{{"effects.css", `button {` + declarations + `; gradient: none; shadow: none; }`}}, nil)
			Expect(styles).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("unsupported direction", `gradient: linear-gradient(to left, #123, #456)`, `property "gradient"`),
		Entry("missing stop", `gradient: linear-gradient(to bottom, #123)`, `property "gradient"`),
		Entry("extra stop", `gradient: linear-gradient(to bottom, #123, #456, #789)`, `property "gradient"`),
		Entry("invalid color", `gradient: linear-gradient(to right, #123, black)`, `property "gradient"`),
		Entry("positions are not supported", `gradient: linear-gradient(to right, #123 0%, #456)`, `property "gradient"`),
		Entry("adjacent direction words after expansion", `--prefix: to; gradient: linear-gradient(var(--prefix)right, #123, #456)`, `expected a separator`),
		Entry("adjacent offset numbers after expansion", `--x: 1px; shadow: var(--x)+2px 6 1 #123`, `expected a separator`),
		Entry("no color", `shadow: 1 2 6 1`, `property "shadow"`),
		Entry("extra radius", `shadow: 0 4 6 1 4 #123`, `property "shadow"`),
		Entry("x bound", `shadow: 129 0 6 1 #123`, `property "shadow"`),
		Entry("y bound", `shadow: 0 -129 6 1 #123`, `property "shadow"`),
		Entry("nonfinite offset", `shadow: 1e40 0 6 1 #123`, `property "shadow"`),
		Entry("incorrect unit", `shadow: 0 4em 6 1 #123`, `property "shadow"`),
		Entry("negative blur", `shadow: 0 4 -1 1 #123`, `property "shadow"`),
		Entry("blur bound", `shadow: 0 4 65 1 #123`, `property "shadow"`),
		Entry("negative spread underflow", `shadow: 0 4 6 -1e-100px #123`, `property "shadow"`),
		Entry("spread bound", `shadow: 0 4 6 65 #123`, `property "shadow"`),
		Entry("shadow-color is not a switch", `shadow-color: none`, `property "shadow-color"`),
	)

	DescribeTable("invalidates layout only for changes to shadow geometry",
		func(before, after string, want DirtyFlags) {
			r, err := NewReloader(mustRegistry(Subject{Root: true}, Subject{Type: "button"}), ThemeLight)
			Expect(err).NotTo(HaveOccurred())
			for _, declarations := range []string{before, after} {
				Expect(r.Reload([]Source{{"effects.css", `button {` + declarations + `}`}}, nil, nil)).To(Succeed())
			}
			snapshot, _ := r.Snapshot()
			Expect(snapshot.Dirty(0)).To(BeZero())
			Expect(snapshot.Dirty(1)).To(Equal(want))
		},
		Entry("shorthand color", `shadow: 0 4 6 1 #123;`, `shadow: 0 4 6 1 #456;`, DirtyPaint),
		Entry("longhand color", `shadow: 0 4 6 1 #123;`, `shadow: 0 4 6 1 #123; shadow-color: transparent;`, DirtyPaint),
		Entry("geometry", `shadow: 0 4 6 1 #123;`, `shadow: 0 4 6 2 #123;`, DirtyAll),
		Entry("shadow cleared", `shadow: 0 4 6 1 #123;`, `shadow: none;`, DirtyAll),
		Entry("explicit none differs from absence", ``, `shadow: none;`, DirtyAll),
		Entry("gradient direction", `gradient: linear-gradient(to bottom, #123, #456);`, `gradient: linear-gradient(to right, #123, #456);`, DirtyPaint),
		Entry("gradient cleared", `gradient: linear-gradient(to right, #123, #456);`, `gradient: none;`, DirtyPaint),
		Entry("canonical equivalents", `shadow: -0 4px 6 1 #1234; gradient: linear-gradient(to right, #1234, #abc);`,
			`shadow: 0 4 6px 1 #11223344; GRADIENT: LINEAR-GRADIENT(TO RIGHT,#11223344,#aabbccff);`, DirtyFlags(0)),
	)
})
