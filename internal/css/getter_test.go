package css

import (
	"image/color"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Style accessors", func() {
	Context("with a compiled style", func() {
		var style Style

		BeforeEach(func() {
			registry := mustRegistry(Subject{Root: true}, Subject{Type: "label"})
			styles, err := Compile(registry, []Source{{"label.css", `
				:root { --indicator: +.5PX; }
				label {
					INDICATOR-SIZE: var(--indicator);
					TEXT-COLOR: #81234500;
					background-color: #1238;
					selection-color: transparent;
					border-color: #abc;
					font-size: 13.5px;
					ITEM-GAP: 4px;
					padding: 1px 2px 3px 4px;
					width: auto;
					height: 0px;
					flex-grow: 0;
					flex-shrink: 0.5;
					align-items: FLEX-END;
					justify-content: space-between;
				}
			`}}, nil)
			Expect(err).NotTo(HaveOccurred())
			var ok bool
			style, ok = styles.Style(1)
			Expect(ok).To(BeTrue())
		})

		It("returns straight RGBA channels, including fully transparent colors", func() {
			for slot, want := range map[string]color.NRGBA{
				"color":            {R: 0x81, G: 0x23, B: 0x45},
				"background-color": {R: 0x11, G: 0x22, B: 0x33, A: 0x88},
				"selection-color":  {},
				"border-color":     {R: 0xaa, G: 0xbb, B: 0xcc, A: 0xff},
			} {
				got, ok := style.Color(slot)
				Expect(ok).To(BeTrue(), slot)
				Expect(got).To(Equal(want), slot)
			}
		})

		It("distinguishes pixels, explicit zero, automatic size, and absence", func() {
			for slot, want := range map[string]Length{
				"font-size":      {PX: 13.5},
				"gap":            {PX: 4},
				"indicator-size": {PX: 0.5},
				"padding-top":    {PX: 1},
				"padding-right":  {PX: 2},
				"padding-bottom": {PX: 3},
				"padding-left":   {PX: 4},
				"width":          {Auto: true},
				"height":         {},
			} {
				got, ok := style.Length(slot)
				Expect(ok).To(BeTrue(), slot)
				Expect(got).To(Equal(want), slot)
			}
			Expect(style.Length("min-width")).To(BeZero())
		})

		It("returns factors and canonical alignment keywords", func() {
			grow, ok := style.Factor("flex-grow")
			Expect(ok).To(BeTrue())
			Expect(grow).To(BeZero())

			shrink, ok := style.Factor("flex-shrink")
			Expect(ok).To(BeTrue())
			Expect(shrink).To(Equal(float32(0.5)))

			align, ok := style.Alignment("align-items")
			Expect(ok).To(BeTrue())
			Expect(align).To(Equal("end"))

			justify, ok := style.Alignment("justify-content")
			Expect(ok).To(BeTrue())
			Expect(justify).To(Equal("space-between"))
		})

		It("does not accept aliases, case variants, or shorthands as read keys", func() {
			Expect(style.Color("text-color")).To(BeZero())
			Expect(style.Color("COLOR")).To(BeZero())
			Expect(style.Length("item-gap")).To(BeZero())
			Expect(style.Length("INDICATOR-SIZE")).To(BeZero())
			Expect(style.Length("padding")).To(BeZero())
		})

		It("returns zero and false for absent slots and slots of another kind", func() {
			Expect(style.Color("missing")).To(BeZero())
			Expect(style.Length("missing")).To(BeZero())
			Expect(style.Factor("missing")).To(BeZero())
			Expect(style.Alignment("missing")).To(BeZero())

			Expect(style.Color("height")).To(BeZero())
			Expect(style.Length("flex-grow")).To(BeZero())
			Expect(style.Factor("align-items")).To(BeZero())
			Expect(style.Alignment("color")).To(BeZero())
		})
	})

	It("reads an explicit zero indicator size without defaulting an absent slot", func() {
		registry := mustRegistry(Subject{Root: true}, Subject{Type: "switch"})
		styles, err := Compile(registry, []Source{{"switch.css", `
			:root { indicator-size: var(--absent, -0px); }
		`}}, nil)
		Expect(err).NotTo(HaveOccurred())

		root, _ := styles.Style(0)
		size, present := root.Length("indicator-size")
		Expect(present).To(BeTrue())
		Expect(size).To(Equal(Length{}))

		host, _ := styles.Style(1)
		size, present = host.Length("indicator-size")
		Expect(present).To(BeFalse())
		Expect(size).To(Equal(Length{}))
	})

	It("returns zero and false for every accessor on a zero Style", func() {
		var style Style
		Expect(style.Color("color")).To(BeZero())
		Expect(style.Length("width")).To(BeZero())
		Expect(style.Factor("flex-grow")).To(BeZero())
		Expect(style.Alignment("align-items")).To(BeZero())
	})
})

func BenchmarkStyle1000Labels(b *testing.B) {
	registry, err := NewRegistry([]Subject{{Root: true}, {Type: "label"}})
	if err != nil {
		b.Fatal(err)
	}
	styles, err := Compile(registry, []Source{{"label.css", `
		label { color: #1238; font-size: 14px; padding: 2px; }
	`}}, nil)
	if err != nil {
		b.Fatal(err)
	}

	const labels = 1000
	var checksum uint64
	b.ReportAllocs()
	for b.Loop() {
		// All labels share the same registered style identity.
		for range labels {
			style, _ := styles.Style(1)
			ink, _ := style.Color("color")
			size, _ := style.Length("font-size")
			padding, _ := style.Length("padding-left")
			checksum += uint64(ink.A) + uint64(size.PX) + uint64(padding.PX)
		}
	}
	if want := uint64(b.N) * labels * (0x88 + 14 + 2); checksum != want {
		b.Fatalf("style checksum = %d, want %d", checksum, want)
	}
}
