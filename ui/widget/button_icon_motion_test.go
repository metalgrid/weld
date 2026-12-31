package widget_test

import (
	"testing/fstest"
	"time"

	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Button icon motion", func() {
	It("starts on addition and forgets playback on removal without interrupting the caption transition", func() {
		const theme = `
			@keyframes pulse { from { color: #000; } to { color: #fff; } }
			button { color: #000; transition: color 100ms linear; }
			button:hover { color: #fff; }
			button::part(icon) { color: #333; animation: pulse 100ms linear 20ms; }
		`
		start := time.Unix(1, 0)
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
		_, err := widget.LoadThemeFS(fstest.MapFS{"base": {Data: []byte(theme)}, "light": {}, "dark": {}}, "base", "light", "dark", button)
		Expect(err).NotTo(HaveOccurred())
		var frame motion.Frame
		ctx := &ui.LayoutContext{}
		motion.Bind(ctx, &frame)
		draw := func(ms int) ([]ui.PaintCommand, time.Time) {
			GinkgoHelper()
			frame.Begin(start.Add(time.Duration(ms)*time.Millisecond), false)
			_, err := button.Layout(ctx, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			button.Paint(paint)
			wake := frame.Deadline()
			frame.Commit()
			return paint.Commands(), wake
		}
		ink := func(text string, gray uint8) OmegaMatcher {
			return And(HaveField("Type", ui.PaintText), HaveField("Text", text),
				HaveField("Color", ui.Color{R: gray, G: gray, B: gray, A: 255}))
		}
		commands, wake := draw(0)
		Expect(commands).NotTo(ContainElement(HaveField("Text", "+")))
		Expect(wake).To(BeZero(), "a text-only button has no icon wake")

		button.SetIcon("", '+')
		frame.Begin(start.Add(10*time.Millisecond), false)
		_, err = button.Layout(ctx, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
		Expect(err).NotTo(HaveOccurred()) // Speculative layout does not start the icon.
		commands, wake = draw(50)
		Expect(commands).To(ContainElement(ink("+", 51)))
		Expect(wake).To(Equal(start.Add(70 * time.Millisecond)))
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		commands, _ = draw(70)
		Expect(commands).To(ContainElement(ink("+", 0)))
		Expect(commands).To(ContainElement(ink("Save", 0)))

		button.SetIcon("", 0)
		commands, wake = draw(120)
		Expect(commands).NotTo(ContainElement(HaveField("Text", "+")))
		Expect(commands).To(ContainElement(ink("Save", 128)))
		Expect(wake).To(Equal(start.Add(120*time.Millisecond + time.Second/60)))

		button.SetIcon("", '+')
		commands, _ = draw(130)
		Expect(commands).To(ContainElement(ink("+", 51)))
		Expect(commands).To(ContainElement(ink("Save", 153)))
		commands, wake = draw(175)
		Expect(commands).To(ContainElement(ink("+", 64)))
		Expect(commands).To(ContainElement(ink("Save", 255)))
		Expect(wake).NotTo(BeZero())

		button.SetIcon("", 0)
		commands, wake = draw(180)
		Expect(commands).NotTo(ContainElement(HaveField("Text", "+")))
		Expect(wake).To(BeZero(), "removal drops the remaining icon wakes")
	})
})
