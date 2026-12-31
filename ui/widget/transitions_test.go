package widget_test

import (
	"strings"
	"testing/fstest"
	"time"

	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File theme transitions", func() {
	var b *widget.Button
	var files fstest.MapFS
	var frame motion.Frame
	var ctx *ui.LayoutContext
	var limits ui.Constraints
	load := func(base string) *widget.FileTheme {
		ginkgo.GinkgoHelper()
		files["base"] = &fstest.MapFile{Data: []byte(base)}
		t, err := widget.LoadThemeFS(files, "base", "light", "dark", b)
		Expect(err).NotTo(HaveOccurred())
		return t
	}
	draw := func(ms int) []ui.PaintCommand {
		ginkgo.GinkgoHelper()
		frame.Begin(time.Unix(100, 0).Add(time.Duration(ms)*time.Millisecond), frame.Reduced)
		_, err := b.Layout(ctx, limits)
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		paint.EnableAccessibilityBounds()
		b.Paint(paint)
		frame.Commit()
		return paint.Commands()
	}
	ink := func(commands []ui.PaintCommand, text string) ui.Color {
		ginkgo.GinkgoHelper()
		for _, c := range commands {
			if c.Text == text && c.Type == ui.PaintText {
				return c.Color
			}
		}
		ginkgo.Fail("missing run " + text)
		return ui.Color{}
	}
	ginkgo.BeforeEach(func() {
		style := widget.DefaultStyle()
		style.TextColor = ui.Color{A: 255}
		b = widget.NewButton("save", "Save", style, func() {})
		frame = motion.Frame{}
		ctx = &ui.LayoutContext{}
		motion.Bind(ctx, &frame)
		limits = ui.Constraints{Max: ui.Size{Width: 400, Height: 200}}
		files = fstest.MapFS{"light": {}, "dark": {}}
	})
	ginkgo.It("animates from constructor defaults and ignores unpresented input layouts", func() {
		theme := load(`button{transition:color 100ms linear} button:hover{color:#fff}`)
		Expect(ink(draw(0), "Save")).To(Equal(ui.Color{A: 255}))
		b.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(ink(draw(10), "Save").R).To(BeZero())
		Expect(ink(draw(60), "Save").R).To(Equal(uint8(128)))
		target, err := theme.HostStyle(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(target.TextColor.R).To(Equal(uint8(255)))
		frame.Begin(frame.Now.Add(30*time.Millisecond), false)
		_, err = b.Layout(ctx, limits)
		Expect(err).NotTo(HaveOccurred())
		b.SetStateMetadata(ui.StateMetadata{})
		Expect(ink(draw(100), "Save").R).To(Equal(uint8(128)))
		Expect(ink(draw(150), "Save").R).To(Equal(uint8(64)))
		Expect(ink(draw(200), "Save").R).To(BeZero())
	})
	ginkgo.It("switches palettes, snaps successful reloads and respects reduced motion", func() {
		files["dark"].Data = []byte("button{color:#fff}")
		theme := load("button{color:#000;transition:color 1s linear}")
		draw(0)
		Expect(theme.SetDark(true)).To(Succeed())
		draw(10)
		Expect(ink(draw(510), "Save").R).To(Equal(uint8(128)))
		files["light"].Data = []byte("button{transition:width 1s}")
		Expect(theme.Reload()).To(HaveOccurred())
		Expect(ink(draw(610), "Save").R).To(Equal(uint8(153)))
		files["light"].Data = nil
		files["dark"].Data = []byte("button{color:#ff0000}")
		Expect(theme.Reload()).To(Succeed())
		Expect(ink(draw(620), "Save")).To(Equal(ui.Color{R: 255, A: 255}))
		Expect(theme.SetDark(false)).To(Succeed())
		draw(630)
		frame.Reduced = true
		Expect(ink(draw(640), "Save")).To(Equal(ui.Color{A: 255}))
		frame.Reduced = false
		Expect(ink(draw(650), "Save")).To(Equal(ui.Color{A: 255}))
	})
	ginkgo.It("keeps the first frame and reattached widgets immediate", func() {
		base := "button{color:#000;transition:color 100ms linear}button:focus{color:#fff}"
		load(base)
		b.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(ink(draw(0), "Save").R).To(Equal(uint8(255)))
		b.SetStateMetadata(ui.StateMetadata{})
		draw(10)
		load(base)
		Expect(ink(draw(20), "Save").R).To(BeZero())
	})
	ginkgo.It("keeps an icon fade from moving the caption or changing the hit area", func() {
		b.SetIcon("", '+')
		load(`button::part(icon){color:transparent;transition:color 100ms linear}button:hover::part(icon){color:#fff}`)
		var bounds, caption ui.Rect
		for _, ms := range []int{0, 10, 60, 110, 120, 170, 220} {
			b.SetStateMetadata(ui.StateMetadata{Hover: ms >= 10 && ms <= 110})
			frame.Begin(time.Unix(100, 0).Add(time.Duration(ms)*time.Millisecond), false)
			_, err := b.Layout(ctx, limits)
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			paint.EnableAccessibilityBounds()
			b.Paint(paint)
			frame.Commit()
			box, ok := paint.AccessibilityBounds(b.ID())
			Expect(ok).To(BeTrue())
			if ms == 0 {
				bounds = box
			}
			Expect(box).To(Equal(bounds), "at %dms", ms)
			for _, cmd := range paint.Commands() {
				if cmd.Text == "Save" {
					if ms == 0 {
						caption = cmd.Rect
					}
					Expect(cmd.Rect).To(Equal(caption))
				}
			}
			if ms == 60 || ms == 170 {
				Expect(ink(paint.Commands(), "+").A).To(Equal(uint8(128)))
			}
		}
	})
	ginkgo.It("uses the inherited text color when the icon part has no color", func() {
		b.SetIcon("", '+')
		load(`button{color:#000}button::part(icon){transition:color 100ms linear}button:hover::part(icon){color:#fff}`)
		draw(0)
		b.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(ink(draw(10), "+").R).To(BeZero())
		Expect(ink(draw(60), "+").R).To(Equal(uint8(128)))
		draw(110)
		b.SetStateMetadata(ui.StateMetadata{})
		Expect(ink(draw(120), "+").R).To(Equal(uint8(255)))
		Expect(ink(draw(170), "+").R).To(Equal(uint8(128)))
		Expect(ink(draw(220), "+").R).To(BeZero())
		Expect(frame.Deadline()).To(BeZero())
	})
	ginkgo.It("takes over an inherited icon fade from the last presented host color", func() {
		b.SetIcon("", '+')
		load(`button{color:#000;transition:color 100ms linear}button:hover{color:#fff}button::part(icon){transition:color 100ms linear}button:active::part(icon){color:#f00}`)
		draw(0)
		b.SetStateMetadata(ui.StateMetadata{Hover: true})
		draw(10)
		mid := ink(draw(60), "+")
		Expect(mid.G).To(Equal(uint8(128)))
		b.SetStateMetadata(ui.StateMetadata{Hover: true, Active: true})
		Expect(ink(draw(70), "+")).To(Equal(mid))
		Expect(ink(draw(120), "+").G).To(Equal(uint8(64)))
	})
	ginkgo.It("returns plain switch parts to their constructor fills", func() {
		style := widget.DefaultStyle()
		style.TextColor = ui.Color{A: 255}
		control := widget.NewSwitch("lamp", "Lamp", widget.NewSwitchState(), style, nil)
		files["base"] = &fstest.MapFile{Data: []byte(`switch{color:#f00}switch::part(thumb){transition:background-color 100ms linear}switch:hover::part(thumb){background-color:#fff}`)}
		_, err := widget.LoadThemeFS(files, "base", "light", "dark", control)
		Expect(err).NotTo(HaveOccurred())
		for i, want := range []uint8{0, 0, 128, 255, 255, 128, 0} {
			control.SetStateMetadata(ui.StateMetadata{Hover: i >= 1 && i <= 3})
			frame.Begin(time.Unix(100, int64(i)*int64(50*time.Millisecond)), false)
			_, err := control.Layout(ctx, limits)
			Expect(err).NotTo(HaveOccurred())
			p := ui.NewPaintContext(ui.Point{})
			control.Paint(p)
			frame.Commit()
			Expect(p.Commands()[1].Color.R).To(Equal(want), "frame %d", i)
		}
	})
	ginkgo.It("uses the laid out switch track for the default radius", func() {
		control := widget.NewSwitch("lamp", "Lamp", widget.NewSwitchState(), widget.DefaultStyle(), nil)
		files["base"] = &fstest.MapFile{Data: []byte(`switch{width:40px;height:20px;transition:border-radius 100ms linear} switch:hover{border-radius:4px}`)}
		_, err := widget.LoadThemeFS(files, "base", "light", "dark", control)
		Expect(err).NotTo(HaveOccurred())
		for i, want := range []float32{10, 10, 7, 4, 4, 7, 10} {
			control.SetStateMetadata(ui.StateMetadata{Hover: i >= 1 && i <= 3})
			frame.Begin(time.Unix(100, int64(i)*int64(50*time.Millisecond)), false)
			_, err := control.Layout(ctx, limits)
			Expect(err).NotTo(HaveOccurred())
			p := ui.NewPaintContext(ui.Point{})
			control.Paint(p)
			frame.Commit()
			Expect(p.Commands()[0].RoundedRect.Radius).To(Equal(want), "frame %d", i)
		}
	})
	ginkgo.It("interpolates the same host and optional parts on sparse and dense plans", func() {
		for _, overflow := range []string{"", strings.Repeat(strings.Repeat("x,", 63)+"x{}\n", 257)} {
			b.SetIcon("", '+')
			b.SetStateMetadata(ui.StateMetadata{})
			load(overflow + `
 button{border-width:2px;border-color:#000;border-radius:4px;shadow:0 2px 3px 1px #0000;gradient:linear-gradient(to bottom,#000,#f00);
 transition:border-color 100ms linear,border-radius 100ms linear,shadow-color 100ms linear,gradient 100ms linear}
 button:active{border-color:#fff;border-radius:12px;shadow-color:#00f;gradient:linear-gradient(to bottom,#fff,#00f)}
 button::part(icon){color:#000;transition:color 100ms linear}
 button:active::part(icon){color:#0f0}
 `)
			draw(0)
			b.SetStateMetadata(ui.StateMetadata{Active: true})
			draw(10)
			mid := draw(60)
			Expect(ink(mid, "+")).To(Equal(ui.Color{G: 128, A: 255}))
			Expect(mid).To(ContainElement(And(HaveField("Type", ui.PaintShadow), HaveField("Color", ui.Color{B: 255, A: 128}), HaveField("Shadow", ui.Shadow{Offset: ui.Point{Y: 2}, Blur: 3, Spread: 1, Radius: 8}))))
			Expect(mid).To(ContainElement(And(HaveField("Type", ui.PaintRoundedRect), HaveField("Color", ui.Color{R: 128, G: 128, B: 128, A: 255}), HaveField("RoundedRect.Radius", float32(8)))))
			Expect(mid).To(ContainElement(And(HaveField("Type", ui.PaintGradient), HaveField("Gradient.From", ui.Color{R: 128, G: 128, B: 128, A: 255}))))
		}
	})
})
