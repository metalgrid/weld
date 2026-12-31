package css

import (
	"image/color"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// SampleMotion runs a layout that presents immediately on the same clock tick.
func (s Style) SampleMotion(now time.Time, previous Style, last Sample, defaults, before *PaintDefaults, fresh bool) (Sample, time.Time) {
	sample, wake, first := s.StageMotion(now, previous, last, defaults, before, fresh)
	if first != 0 {
		sample = sample.PresentAnimation(now)
		if at := now.Add(first); wake.IsZero() || at.Before(wake) {
			wake = at
		}
	}
	return sample, wake
}

var _ = Describe("CSS keyframe compilation", func() {
	const pulse = `@keyframes pulse { from { color: #000; } to { color: #fff; } }`
	var registry *Registry
	BeforeEach(func() {
		var err error
		registry, err = NewRegistry([]Subject{{Root: true}, {Type: "button"}, {Type: "button", Part: "icon"}})
		Expect(err).NotTo(HaveOccurred())
	})

	DescribeTable("rejects invalid keyframes even when no widget uses them", func(src, message string) {
		styles, err := Compile(registry, []Source{{"base.css", src}}, nil)
		Expect(styles).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("base.css:1:")))
		Expect(err).To(MatchError(ContainSubstring(message)))
	},
		Entry("missing start", `@keyframes a { 50% {color:#000} to {color:#fff} }`, "both 0% and 100% endpoints"),
		Entry("missing end", `@keyframes a { from {color:#000} }`, "both 0% and 100% endpoints"),
		Entry("duplicate time", `@keyframes a { from {color:#000} 0% {color:#fff} to {color:#fff}}`, "duplicate keyframe position"),
		Entry("invalid time", `@keyframes a {100.1%{color:#fff}}`, "percentage between 0% and 100%"),
		Entry("rounded out-of-range time", `@keyframes a {from{color:#000}100.000000000000001%{color:#fff}}`, "percentage between 0% and 100%"),
		Entry("rounded but missing end", `@keyframes a {from{color:#000}99.999999999999999%{color:#fff}}`, "both 0% and 100% endpoints"),
		Entry("rounded but missing start", `@keyframes a {1e-9999999999999999999%{color:#000}to{color:#fff}}`, "both 0% and 100% endpoints"),
		Entry("negative underflow", `@keyframes a {-1e-9999999999999999999%{color:#000}to{color:#fff}}`, "percentage between 0% and 100%"),
		Entry("different paint slots", `@keyframes a {from{color:#000}to{border-color:#fff}}`, "same nonempty set"),
		Entry("empty paint slots", `@keyframes a {from{}to{}}`, "same nonempty set"),
		Entry("layout changes", `@keyframes a {from{width:3px}to{width:5px}}`, `unsupported keyframe property "width"`),
		Entry("shadow geometry", `@keyframes a {from{shadow:none}to{shadow:none}}`, `unsupported keyframe property "shadow"`),
		Entry("unresolved root variable", `@keyframes a {from{color:var(--ink)}to{color:#fff}} button{--ink:#000}`, `undefined variable "--ink"`),
		Entry("invalid overridden definition", `@keyframes pulse {from{color:red}to{color:#fff}}`+pulse, "invalid value"),
		Entry("nested definition", `button {--custom: @keyframes;}`, "only supported at the top level"),
	)

	DescribeTable("rejects malformed or unavailable animations", func(value, message string) {
		styles, err := Compile(registry, []Source{{"base.css", pulse + "unregistered { animation: " + value + " }"}}, nil)
		Expect(styles).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring(message)))
	},
		Entry("unknown animation even in an unmatched rule", "missing 1s", "undefined keyframes"),
		Entry("name case mismatch", "Pulse 1s", "undefined keyframes"),
		Entry("missing duration", "pulse", "missing animation duration"),
		Entry("zero duration", "pulse 0ms", "must be positive and at most 60s"),
		Entry("negative duration", "pulse -1ms", "must be positive and at most 60s"),
		Entry("excessive duration", "pulse 61s", "must be positive and at most 60s"),
		Entry("bad easing", "pulse 1s steps", "unsupported animation easing"),
		Entry("negative delay", "pulse 1s -1ms", "delay must be between 0ms and 60s"),
		Entry("excessive delay", "pulse 1s 61s", "delay must be between 0ms and 60s"),
		Entry("fractional count", "pulse 1s 1.5", "positive integer or infinite"),
		Entry("zero count", "pulse 1s 0", "positive integer or infinite"),
		Entry("count before delay", "pulse 1s 2 3ms", "after animation iteration count"),
		Entry("two animations", "pulse 1s, pulse 1s", "animation fields"),
		Entry("none with duration", "none 1s", "none cannot have timing fields"),
	)

	It("charges shared rule and declaration limits for inner blocks", func() {
		_, err := Parse("rules.css", `@keyframes a {`+strings.Repeat(`0%{}`, MaxRules)+`}`)
		Expect(err).To(MatchError(ContainSubstring("rule limit exceeded")))
		_, err = Parse("declarations.css", `@keyframes a {from{`+strings.Repeat(`color:#000;`, MaxDeclarations)+`}} a{color:#fff}`)
		Expect(err).To(MatchError(ContainSubstring("declaration limit exceeded")))
	})

	It("resolves forward references, palette replacements, and subject-local timing without inheriting playback", func() {
		base := []Source{{"base.css", `button{--anim:pulse 60s 60s 18446744073709551615;animation:var(--anim)}` + pulse}}
		variant := []Source{{"dark.css", `:root{--ink:#f00} @keyframes pulse{to{color:var(--ink)}from{text-color:#000}}`}}
		styles, err := Compile(registry, base, variant)
		Expect(err).NotTo(HaveOccurred())
		host, _ := styles.Style(1)
		part, _ := styles.Style(2)
		Expect(part.HasMotion()).To(BeFalse())
		Expect(host.animation().timing).To(Equal(Transition{Duration: time.Minute, Delay: time.Minute, Easing: "ease"}))
		start := time.Unix(100, 0)
		first, wake := host.SampleMotion(start, Style{}, Sample{}, nil, nil, true)
		Expect(wake).To(Equal(start.Add(time.Minute)))
		mid, wake := host.SampleMotion(wake.Add(90*time.Second), host, first, nil, nil, false)
		Expect(mustPresent(mid.Style.Color("color"))).To(Equal(color.NRGBA{R: 205, A: 255}))
		Expect(wake.IsZero()).To(BeFalse())
	})

	It("samples paint without changing geometry or either compiled snapshot", func() {
		styles, err := Compile(registry, []Source{{"base.css", `
button {width:40px; border-width:2px; shadow:1 2 3 4 #123; animation:paint 100ms linear}
@keyframes paint {
  from { background-color:#000; selection-color:#000; color:#000; border-color:#000; shadow-color:transparent; border-radius:0px; gradient:linear-gradient(to bottom,#000,#f00) }
  to { background-color:#fff; selection-color:#fff; color:#fff; border-color:#fff; shadow-color:#00f; border-radius:8px; gradient:linear-gradient(to bottom,#fff,#00f) }
}
`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		host, _ := styles.Style(1)
		t0 := time.Unix(100, 0)
		first, _ := host.SampleMotion(t0, Style{}, Sample{}, nil, nil, true)
		mid, _ := host.SampleMotion(t0.Add(50*time.Millisecond), host, first, nil, nil, false)
		for _, name := range []string{"background-color", "selection-color", "color", "border-color"} {
			Expect(mustPresent(mid.Style.Color(name))).To(Equal(color.NRGBA{R: 128, G: 128, B: 128, A: 255}), name)
			_, ok := host.Color(name)
			Expect(ok).To(BeFalse(), name)
		}
		Expect(mustPresent(mid.Style.Color("shadow-color"))).To(Equal(color.NRGBA{B: 255, A: 128}))
		Expect(mustPresent(mid.Style.Shadow())).To(Equal(mustPresent(host.Shadow())))
		Expect(mustPresent(mid.Style.Length("border-radius")).PX).To(Equal(float32(4)))
		Expect(mustPresent(mid.Style.Length("width")).PX).To(Equal(float32(40)))
		Expect(mustPresent(mid.Style.Length("border-width")).PX).To(Equal(float32(2)))
		gradient := mustPresent(mid.Style.Gradient())
		Expect(gradient.From).To(Equal(color.NRGBA{R: 128, G: 128, B: 128, A: 255}))
		Expect(gradient.To).To(Equal(color.NRGBA{R: 128, B: 128, A: 255}))
	})

	It("keeps near-endpoint stops distinct from exact endpoints", func() {
		styles, err := Compile(registry, []Source{{"base.css", `@keyframes a {
			-0e9999999999999999999% {color:#000}
			1e-9999999999999999999% {color:#111}
			99.999999999999999% {color:#eee}
			+0.00100e5% {color:#fff}
		} button {animation:a 100ms linear}`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		host, _ := styles.Style(1)
		Expect(host.animation().frames.stops).To(HaveLen(4))
	})

	It("switches incompatible gradients at the eased segment midpoint", func() {
		styles, err := Compile(registry, []Source{{"base.css", `
button {gradient:linear-gradient(to bottom,#444,#555); animation:paint 200ms linear}
@keyframes paint {
  from {gradient:none}
  50% {gradient:linear-gradient(to bottom,#000,#f00)}
  to {gradient:linear-gradient(to right,#fff,#00f)}
}`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		host, _ := styles.Style(1)
		t0 := time.Unix(100, 0)
		sample, _ := host.SampleMotion(t0, Style{}, Sample{}, nil, nil, true)
		stops := host.animation().frames.stops
		gradient := slices.Index(transitionTargets[:], "gradient")
		for _, tc := range []struct{ ms, stop int }{{49, 0}, {50, 1}, {149, 1}, {150, 2}} {
			sample, _ = host.SampleMotion(t0.Add(time.Duration(tc.ms)*time.Millisecond), host, sample, nil, nil, false)
			Expect(mustPresent(sample.Style.Gradient())).To(Equal(stops[tc.stop].paint[gradient]), "at %dms", tc.ms)
		}
		sample, wake := host.SampleMotion(t0.Add(200*time.Millisecond), host, sample, nil, nil, false)
		Expect(wake.IsZero()).To(BeTrue())
		Expect(mustPresent(sample.Style.Gradient())).To(Equal(mustPresent(host.Gradient())))
	})

	It("uses segment-local easing and a single delay, then leaves normal paint at exact completion", func() {
		styles, err := Compile(registry, []Source{{"base.css", `
button {color:#123; animation: pulse 100ms ease-in 30ms 2}
@keyframes pulse { to {color:#000} 25% {color:#fff} 0% {color:#000} }
`}}, nil)
		Expect(err).NotTo(HaveOccurred())
		host, _ := styles.Style(1)
		t0 := time.Unix(100, 0)
		sample, wake := host.SampleMotion(t0, Style{}, Sample{}, nil, nil, true)
		Expect(wake).To(Equal(t0.Add(30 * time.Millisecond)))
		Expect(mustPresent(sample.Style.Color("color"))).To(Equal(color.NRGBA{R: 17, G: 34, B: 51, A: 255}))
		for _, tc := range []struct {
			offset int
			gray   uint8
		}{{30, 0}, {55, 255}, {130, 0}, {155, 255}} {
			sample, wake = host.SampleMotion(t0.Add(time.Duration(tc.offset)*time.Millisecond), host, sample, nil, nil, false)
			Expect(mustPresent(sample.Style.Color("color")).R).To(Equal(tc.gray))
			Expect(wake.IsZero()).To(BeFalse())
		}
		sample, _ = host.SampleMotion(t0.Add(192*time.Millisecond+500*time.Microsecond), host, sample, nil, nil, false)
		// Halfway through the 25%-to-100% segment, not halfway through the full iteration.
		Expect(mustPresent(sample.Style.Color("color")).R).To(BeNumerically("~", 175, 3))
		sample, wake = host.SampleMotion(t0.Add(229*time.Millisecond), host, sample, nil, nil, false)
		Expect(wake).To(Equal(t0.Add(230 * time.Millisecond)))
		end, wake := host.SampleMotion(wake, host, sample, nil, nil, false)
		Expect(wake.IsZero()).To(BeTrue())
		Expect(mustPresent(end.Style.Color("color")).R).To(Equal(uint8(17)))
		_, wake = host.SampleMotion(t0.Add(2*time.Hour), host, end, nil, nil, false)
		Expect(wake.IsZero()).To(BeTrue())
	})
})
