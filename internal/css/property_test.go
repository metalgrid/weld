package css

import (
	"errors"
	"strings"
	"unsafe"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Compile property", func() {
	DescribeTable("normalizes color spellings to straight RGBA",
		func(raw string, want rgbaValue) {
			Expect(compileProperty("color", propertyTestTokens(raw))).To(Equal([]assignment{{"color", want}}))
		},
		Entry("short RGB", "#AbC", rgbaValue{0xaa, 0xbb, 0xcc, 0xff}),
		Entry("short RGBA", "#1a2B", rgbaValue{0x11, 0xaa, 0x22, 0xbb}),
		Entry("long RGB", "#1234AB", rgbaValue{0x12, 0x34, 0xab, 0xff}),
		Entry("long RGBA", "#AB001278", rgbaValue{0xab, 0x00, 0x12, 0x78}),
		Entry("transparent", "TrAnSpArEnT", rgbaValue{}),
		Entry("transparent black hex", "#0000", rgbaValue{}),
	)

	It("assigns aliases to the same comparable slot and value", func() {
		text, err := compileProperty("TeXt-CoLoR", propertyTestTokens("#123"))
		Expect(err).NotTo(HaveOccurred())
		color, err := compileProperty("color", propertyTestTokens("#112233ff"))
		Expect(err).NotTo(HaveOccurred())
		Expect(text[0] == color[0]).To(BeTrue())

		gap, err := compileProperty("gap", propertyTestTokens("+.5PX"))
		Expect(err).NotTo(HaveOccurred())
		itemGap, err := compileProperty("ITEM-GAP", propertyTestTokens("5e-1"))
		Expect(err).NotTo(HaveOccurred())
		Expect(gap[0] == itemGap[0]).To(BeTrue())
		Expect(gap[0]).To(Equal(assignment{"gap", lengthValue{px: 0.5}}))
	})

	It("recognizes property names before their values can be expanded", func() {
		slot, syntax, _ := lookupProperty("TeXt-CoLoR")
		Expect(slot).To(Equal(propertySlot("color")))
		Expect(syntax).To(Equal(colorSyntax))
		_, _, sides := lookupProperty("padding")
		Expect(sides).To(Equal([4]propertySlot{"padding-top", "padding-right", "padding-bottom", "padding-left"}))
		slot, _, _ = lookupProperty("unsupported")
		Expect(slot).To(BeEmpty())
	})

	It("does not keep the declaration name backed by the stylesheet", func() {
		source := "button { width: 1px; /*" + strings.Repeat("x", 4096) + "*/ }"
		sheet, err := Parse("theme.css", source)
		Expect(err).NotTo(HaveOccurred())
		d := sheet.Rule(0).Declaration(0)
		name := d.Name().Text()
		got, err := compileProperty(name, d.Value())
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal([]assignment{{"width", lengthValue{px: 1}}}))
		Expect(unsafe.StringData(string(got[0].slot)) == unsafe.StringData(name)).To(BeFalse())
	})

	It("does not keep alignment keywords backed by the expanded value buffer", func() {
		for _, keyword := range []string{"space-between", "space-around", "space-evenly"} {
			input := propertyTestTokens(keyword + " /*" + strings.Repeat("x", 4096) + "*/")
			got, err := compileProperty("justify-content", input)
			Expect(err).NotTo(HaveOccurred(), keyword)
			Expect(got).To(Equal([]assignment{{"justify-content", keywordValue(keyword)}}))
			value := got[0].value.(keywordValue)
			Expect(unsafe.StringData(string(value)) == unsafe.StringData(input.source)).To(BeFalse(), keyword)
		}
	})

	DescribeTable("expands side values in cascade order",
		func(raw string, top, right, bottom, left float32) {
			for _, name := range []string{"padding", "margin"} {
				Expect(compileProperty(name, propertyTestTokens(raw))).To(Equal([]assignment{
					{propertySlot(name + "-top"), lengthValue{px: top}},
					{propertySlot(name + "-right"), lengthValue{px: right}},
					{propertySlot(name + "-bottom"), lengthValue{px: bottom}},
					{propertySlot(name + "-left"), lengthValue{px: left}},
				}))
			}
		},
		Entry("one value", "  /* start */ 3px /* end */ ", float32(3), float32(3), float32(3), float32(3)),
		Entry("two values separated by a comment", "3px/**/4px", float32(3), float32(4), float32(3), float32(4)),
		Entry("three values", "3 4 5", float32(3), float32(4), float32(5), float32(4)),
		Entry("four values", "3\t4PX 5 6px", float32(3), float32(4), float32(5), float32(6)),
	)

	It("compiles length longhands and classifies their invalidation", func() {
		for _, name := range []string{
			"padding-top", "padding-right", "padding-bottom", "padding-left",
			"margin-top", "margin-right", "margin-bottom", "margin-left",
			"gap", "indicator-size", "font-size", "border-width", "border-radius",
		} {
			got, err := compileProperty(name, propertyTestTokens("1.25px"))
			Expect(err).NotTo(HaveOccurred(), name)
			Expect(got).To(Equal([]assignment{{propertySlot(name), lengthValue{px: 1.25}}}))
			Expect(got[0].slot.affectsGeometry()).To(Equal(name != "border-radius"), name)
		}
	})

	It("classifies each color as paint-only", func() {
		for _, name := range []string{"color", "background-color", "selection-color", "border-color"} {
			got, err := compileProperty(name, propertyTestTokens("#1234"))
			Expect(err).NotTo(HaveOccurred(), name)
			Expect(got).To(Equal([]assignment{{propertySlot(name), rgbaValue{0x11, 0x22, 0x33, 0x44}}}))
			Expect(got[0].slot.affectsGeometry()).To(BeFalse(), name)
		}
	})

	It("keeps auto distinct from explicit zero for all sizing axes", func() {
		for _, name := range []string{"width", "height", "min-width", "min-height", "max-width", "max-height"} {
			auto, err := compileProperty(name, propertyTestTokens("AuTo"))
			Expect(err).NotTo(HaveOccurred(), name)
			zero, err := compileProperty(name, propertyTestTokens("-0px"))
			Expect(err).NotTo(HaveOccurred(), name)
			Expect(auto[0] == zero[0]).To(BeFalse(), name)
			Expect(auto[0]).To(Equal(assignment{propertySlot(name), lengthValue{auto: true}}))
			Expect(zero[0]).To(Equal(assignment{propertySlot(name), lengthValue{px: 0}}))
			Expect(compileProperty(name, propertyTestTokens("2e1px"))).To(Equal([]assignment{{propertySlot(name), lengthValue{px: 20}}}), name)
			Expect(auto[0].slot.affectsGeometry()).To(BeTrue(), name)
		}
	})

	DescribeTable("types flex factors and alignment as geometric changes",
		func(name, raw string, want propertyValue) {
			got, err := compileProperty(name, propertyTestTokens(raw))
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal([]assignment{{propertySlot(name), want}}))
			Expect(got[0].slot.affectsGeometry()).To(BeTrue())
		},
		Entry("zero grow", "flex-grow", "0", factorValue(0)),
		Entry("fractional shrink", "flex-shrink", "1.25", factorValue(1.25)),
		Entry("cross-axis stretch", "align-items", "stretch", keywordValue("stretch")),
		Entry("cross-axis start", "align-items", "FLEX-START", keywordValue("start")),
		Entry("cross-axis end", "align-items", "end", keywordValue("end")),
		Entry("main-axis start", "justify-content", "start", keywordValue("start")),
		Entry("main-axis end", "justify-content", "flex-end", keywordValue("end")),
		Entry("main-axis center", "justify-content", "CENTER", keywordValue("center")),
		Entry("space between", "justify-content", "space-between", keywordValue("space-between")),
		Entry("space around", "justify-content", "space-around", keywordValue("space-around")),
		Entry("space evenly", "justify-content", "space-evenly", keywordValue("space-evenly")),
	)

	DescribeTable("compiles one canonical cursor keyword",
		func(raw, want string) {
			input := propertyTestTokens(raw + " /*" + strings.Repeat("x", 4096) + "*/")
			got, err := compileProperty("CuRsOr", input)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(HaveLen(1))
			style := Style{values: map[propertySlot]propertyValue{got[0].slot: got[0].value}}
			keyword, ok := style.Alignment("cursor")
			Expect(ok).To(BeTrue())
			Expect(keyword).To(Equal(want))
			Expect(unsafe.StringData(keyword) == unsafe.StringData(input.source)).To(BeFalse())
		},
		Entry("auto", "auto", "auto"),
		Entry("default arrow", "DEFAULT", "default"),
		Entry("pointer", "pointer", "pointer"),
		Entry("text", "text", "text"),
		Entry("horizontal resize", "EW-Resize", "ew-resize"),
		Entry("vertical resize", "ns-resize", "ns-resize"),
		Entry("grab", "grab", "grab"),
		Entry("grabbing", "grabbing", "grabbing"),
		Entry("not allowed", "not-allowed", "not-allowed"),
		Entry("progress", "progress", "progress"),
	)

	DescribeTable("rejects unsupported or malformed declarations without partial assignments",
		func(name, raw, offending, message string) {
			got, err := compileProperty(name, propertyTestTokens(raw))
			Expect(got).To(BeNil())
			d, ok := errors.AsType[*Diagnostic](err)
			Expect(ok).To(BeTrue(), "expected a property diagnostic, got %v", err)
			Expect(d.Message).To(ContainSubstring(message))
			start := strings.Index(raw, offending)
			Expect(d.Span).To(Equal(Span{start, start + len(offending)}))
		},
		Entry("unknown name", "display", "block", "block", "unknown property"),
		Entry("non-ASCII property name", "flex-shrinK", "1", "1", "unknown property"),
		Entry("empty range", "padding", "", "", "missing value"),
		Entry("trivia-only range", "padding", " /**/ ", " /**/ ", "missing value"),
		Entry("bad color digits", "color", "#1gz", "#1gz", "invalid value"),
		Entry("bad color width", "color", "#abcde", "#abcde", "invalid value"),
		Entry("named color", "color", "red", "red", "invalid value"),
		Entry("color function", "color", "rgb(1,2,3)", "rgb(", "invalid value"),
		Entry("color split by a comment", "color", "#ab/**/c", "#ab", "invalid value"),
		Entry("valid color followed by separated digits", "color", "#abc/**/0", "0", "too many values"),
		Entry("keyword split by a comment", "width", "au/**/to", "au", "invalid value"),
		Entry("dimension split by a comment", "width", "12/**/px", "px", "too many values"),
		Entry("scalar digits split by a comment", "width", "1/**/2", "2", "too many values"),
		Entry("adjacent shorthand numbers", "margin", "1px+2px", "+2px", "expected a separator"),
		Entry("comma before a side", "margin", "1px, 2px", ",", "expected a separator"),
		Entry("fifth side", "padding", "1 2 3 4 5", "5", "too many values"),
		Entry("one bad side", "margin", "1px -2px 3px", "-2px", "invalid value"),
		Entry("negative underflow", "width", "-1e-100px", "-1e-100px", "invalid value"),
		Entry("float32 overflow", "height", "1e40px", "1e40px", "invalid value"),
		Entry("non-finite keyword", "height", "NaN", "NaN", "invalid value"),
		Entry("percentage", "width", "100%", "100%", "invalid value"),
		Entry("other unit", "gap", "1em", "1em", "invalid value"),
		Entry("Go hex float", "gap", "0x1p2px", "0x1p2px", "invalid value"),
		Entry("Go digit separator", "gap", "1_2px", "1_2px", "invalid value"),
		Entry("auto outside axis sizing", "padding", "auto", "auto", "invalid value"),
		Entry("automatic indicator size", "indicator-size", "auto", "auto", "invalid value"),
		Entry("negative indicator size", "indicator-size", "-1", "-1", "invalid value"),
		Entry("negative indicator size underflow", "indicator-size", "-1e-100px", "-1e-100px", "invalid value"),
		Entry("indicator size overflow", "indicator-size", "1e40px", "1e40px", "invalid value"),
		Entry("non-finite indicator size", "indicator-size", "NaN", "NaN", "invalid value"),
		Entry("percentage indicator size", "indicator-size", "30%", "30%", "invalid value"),
		Entry("relative indicator size", "indicator-size", "2em", "2em", "invalid value"),
		Entry("calculated indicator size", "indicator-size", "calc(2px)", "calc(", "invalid value"),
		Entry("multiple indicator sizes", "indicator-size", "2px 3px", "3px", "too many values"),
		Entry("unexpanded variable", "width", "var(--size)", "var(", "invalid value"),
		Entry("sized flex factor", "flex-grow", "1px", "1px", "invalid value"),
		Entry("negative flex factor", "flex-shrink", "-0.1", "-0.1", "invalid value"),
		Entry("main-axis keyword for align-items", "align-items", "space-around", "space-around", "invalid value"),
		Entry("cross-axis keyword for justify-content", "justify-content", "stretch", "stretch", "invalid value"),
		Entry("unsupported alignment", "align-items", "baseline", "baseline", "invalid value"),
		Entry("unsupported cursor keyword", "cursor", "wait", "wait", "invalid value"),
		Entry("quoted cursor keyword", "cursor", `"pointer"`, `"pointer"`, "invalid value"),
		Entry("multiple cursor keywords", "cursor", "grab grabbing", "grabbing", "too many values"),
	)

	It("reports the original byte offsets for a token in a parsed declaration", func() {
		const source = ".按钮 { width: 1/**/px; }"
		sheet, err := Parse("theme.css", source)
		Expect(err).NotTo(HaveOccurred())
		d := sheet.Rule(0).Declaration(0)
		got, err := compileProperty(d.Name().Text(), d.Value())
		Expect(got).To(BeNil())
		diagnostic, ok := errors.AsType[*Diagnostic](err)
		Expect(ok).To(BeTrue())
		start := strings.Index(source, "px")
		Expect(diagnostic.Span).To(Equal(Span{start, start + len("px")}))
	})
})

func propertyTestTokens(raw string) TokenRange {
	doc, err := Lex(raw)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return TokenRange{doc.Source, doc.Tokens}
}
