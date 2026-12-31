package css

import (
	"image/color"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func mustPresent[T any](v T, ok bool) T {
	GinkgoHelper()
	Expect(ok).To(BeTrue())
	return v
}

var _ = Describe("Paint interpolation", func() {
	start := time.Unix(100, 0)
	style := func(body string) Style {
		GinkgoHelper()
		result, err := Compile(mustRegistry(Subject{Root: true}, Subject{Type: "button"}), []Source{{"a.css", "button {" + body + "}"}}, nil)
		Expect(err).NotTo(HaveOccurred())
		s, _ := result.Style(1)
		return s
	}
	It("uses CSS timing curves and exact endpoints", func() {
		for name, want := range map[Easing]float64{"linear": .5, "ease": .802403, "ease-in": .315357, "ease-out": .684643, "ease-in-out": .5} {
			Expect(eased(name, 0)).To(Equal(0.0))
			Expect(eased(name, 1)).To(Equal(1.0))
			Expect(eased(name, .5)).To(BeNumerically("~", want, 0.00001))
		}
	})
	It("delays without ticking, interpolates premultiplied colors and lands on the exact target", func() {
		from := style("color: transparent;")
		to := style("color:#f00; transition:color 100ms linear 50ms;")
		first, wake := to.Sample(start, from, Sample{}, nil)
		Expect(wake).To(Equal(start.Add(50 * time.Millisecond)))
		Expect(mustPresent(first.Style.Color("color"))).To(Equal(color.NRGBA{}))
		mid, _ := to.Sample(start.Add(100*time.Millisecond), to, first, nil)
		Expect(mustPresent(mid.Style.Color("color"))).To(Equal(color.NRGBA{R: 255, A: 128}))
		end, wake := to.Sample(start.Add(time.Second), to, mid, nil)
		Expect(wake).To(BeZero())
		Expect(mustPresent(end.Style.Color("color"))).To(Equal(color.NRGBA{R: 255, A: 255}))
		Expect(end.tracks).To(BeEmpty())
	})
	It("switches incompatible gradients immediately and wakes only once for zero duration with delay", func() {
		a := style("gradient:linear-gradient(to bottom,#000,#fff);color:#fff")
		b := style("gradient:linear-gradient(to right,#fff,#000);color:#000;transition:gradient 250ms,color 0ms 25ms")
		first, wake := b.Sample(start, a, Sample{}, nil)
		Expect(wake).To(Equal(start.Add(25 * time.Millisecond)))
		Expect(mustPresent(first.Style.Gradient()).Direction).To(Equal(GradientToRight))
		Expect(mustPresent(first.Style.Color("color")).R).To(Equal(uint8(255)))
		end, wake := b.Sample(wake, b, first, nil)
		Expect(wake).To(BeZero())
		Expect(mustPresent(end.Style.Color("color")).R).To(BeZero())
	})

	It("retargets only changed properties from the last displayed sample", func() {
		const timing = "transition: border-radius 100ms linear, background-color 200ms linear;"
		a := style(timing + "border-radius:0; background-color:#000")
		b := style(timing + "border-radius:20px; background-color:#fff")
		c := style(timing + "border-radius:0; background-color:#fff")
		first, _ := b.Sample(start, a, Sample{}, nil)
		mid, _ := b.Sample(start.Add(50*time.Millisecond), b, first, nil)
		reverse, _ := c.Sample(start.Add(70*time.Millisecond), b, mid, nil)
		Expect(mustPresent(reverse.Style.Length("border-radius"))).To(Equal(Length{PX: 10}))
		next, _ := c.Sample(start.Add(120*time.Millisecond), c, reverse, nil)
		Expect(mustPresent(next.Style.Length("border-radius"))).To(Equal(Length{PX: 5}))
		Expect(mustPresent(next.Style.Color("background-color"))).To(Equal(color.NRGBA{153, 153, 153, 255}))
	})
})
