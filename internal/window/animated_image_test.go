package window

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"math"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var animatedColors = [3]color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}}

func animatedGIF(loops int, delays ...int) ui.Animation {
	a, err := loadAnimatedGIF(loops, delays...)
	Expect(err).NotTo(HaveOccurred())
	return a
}

func loadAnimatedGIF(loops int, delays ...int) (ui.Animation, error) {
	palette := color.Palette{animatedColors[0], animatedColors[1], animatedColors[2]}
	frames := make([]*image.Paletted, len(delays))
	for i := range frames {
		frames[i] = image.NewPaletted(image.Rect(0, 0, 4, 2), palette)
		for px := range frames[i].Pix {
			frames[i].Pix[px] = uint8(i)
		}
	}
	var encoded bytes.Buffer
	if err := gif.EncodeAll(&encoded, &gif.GIF{Image: frames, Delay: delays, LoopCount: loops}); err != nil {
		return ui.Animation{}, err
	}
	return ui.LoadAnimationFS(fstest.MapFS{"test.gif": {Data: encoded.Bytes()}}, "test.gif")
}

func animationColors(commands []ui.PaintCommand) []color.RGBA {
	var colors []color.RGBA
	for _, c := range commands {
		if c.Type == ui.PaintImage {
			root, _ := imageasset.Resolve(c.Image.Image)
			colors = append(colors, color.RGBA{R: root.RGBA[0], G: root.RGBA[1], B: root.RGBA[2], A: root.RGBA[3]})
		}
	}
	return colors
}

type animatedScene struct {
	*testElement
	children []ui.Element
	visits   int
}

func (s *animatedScene) InputChildren(yield func(ui.Element, bool) bool) {
	s.visits++
	for _, child := range s.children {
		if !yield(child, true) {
			return
		}
	}
}

type animationPlatform struct {
	caretPlatform
	beforeDraw            func()
	textOwners, textAreas int
}

func (p *animationPlatform) DrawFrame(clear ui.Color, commands []ui.PaintCommand, capture bool) (sdl3.FrameResult, error) {
	if p.beforeDraw != nil {
		p.beforeDraw()
	}
	return p.caretPlatform.DrawFrame(clear, commands, capture)
}

func (p *animationPlatform) SetTextInput(intent ui.TextInputIntent) error {
	p.textOwners++
	return p.fakePlatform.SetTextInput(intent)
}

func (p *animationPlatform) SyncTextInputArea(frame *ui.PaintContext) error {
	p.textAreas++
	return p.fakePlatform.SyncTextInputArea(frame)
}

var _ = Describe("Window animated images", func() {
	const ms = time.Millisecond
	start := time.Unix(1, 0)
	var now time.Time
	var p *animationPlatform
	var w *window
	var root *animatedScene
	var anim ui.Animation
	var picture *widget.AnimatedImage
	var layouts int

	BeforeEach(func() {
		now, layouts = start, 0
		anim = animatedGIF(1, 8, 19, 11) // Two 380 ms passes.
		picture = widget.NewAnimatedImage("animated", anim)
		p = &animationPlatform{caretPlatform: caretPlatform{fakePlatform: fakePlatform{size: testViewport}}}
		root = &animatedScene{testElement: &testElement{id: "root"}, children: []ui.Element{picture}}
		root.layout = func(ctx *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
			layouts++
			_, err := ctx.MeasureText("static text", "", 12)
			Expect(err).NotTo(HaveOccurred())
			return picture.Layout(ctx, bounds)
		}
		root.paint = picture.Paint
		var err error
		w, err = newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		w.motion.now = func() time.Time { return now }
	})

	It("anchors autoplay after presentation, skips overdue frames on retry, and never reconciles input for a stable tick", func() {
		p.skips = 1
		p.beforeDraw = func() { now = now.Add(5 * ms) }
		Expect(w.draw(p.size)).To(BeFalse())
		Expect(w.deadlines.Next()).To(BeZero())
		Expect(w.images.active).To(BeEmpty())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))

		now = now.Add(100 * ms)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(Equal(now.Add(80 * ms)))
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))
		visits, owners, areas := root.visits, p.textOwners, p.textAreas
		w.dirty = false
		now = w.deadlines.Next()
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.dirty).To(BeTrue())
		p.skips = p.frames + 1
		Expect(w.draw(p.size)).To(BeFalse())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		Expect(w.deadlines.Next()).To(BeZero(), "only the scheduler's presentation retry remains")

		now = now.Add(200 * ms)
		next := start.Add(490 * ms) // First presentation at 110; next pass at 490.
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[2:3]))
		Expect(w.deadlines.Next()).To(Equal(next))
		Expect(layouts).To(Equal(1))
		Expect(p.measures).To(Equal(1))
		Expect(root.visits).To(Equal(visits))
		Expect(p.textOwners).To(Equal(owners))
		Expect(p.textAreas).To(Equal(areas))
	})

	It("does not skip real input and accessibility work queued after an image tick", func() {
		transport := &fakeAccessibilityTransport{}
		w.a11y = &windowAccessibility{
			options:   accessibilityOptions{title: "Animated"},
			transport: transport,
			handoff:   semantics.NewActionHandoff(p.Wake),
		}
		Expect(w.draw(p.size)).To(BeTrue())
		w.dirty = false
		now = w.deadlines.Next()
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		visits := root.visits
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(root.visits).To(Equal(visits), "an unchanged image tick does not refresh input or accessibility")

		w.dirty = false
		now = w.deadlines.Next()
		Expect(w.deadlines.RunDue(now)).To(Succeed())
		Expect(w.Post(func() error { return nil })).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Wake: true})).To(Succeed())
		Expect(w.a11y.frameDirty).To(BeTrue())
		visits = root.visits
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(root.visits).To(BeNumerically(">", visits))
		Expect(w.a11y.frameDirty).To(BeFalse())
		Expect(w.a11y.frame.viewport).To(Equal(ui.Rect{Width: testViewport.Width, Height: testViewport.Height}))
	})

	It("plays the file's two passes independently when widgets share one asset", func() {
		other := widget.NewAnimatedImage("other", anim)
		other.Pause()
		Expect(other.Layout(nil, ui.Constraints{Max: testViewport})).Error().NotTo(HaveOccurred())
		root.paint = func(ctx *ui.PaintContext) {
			picture.Paint(ctx)
			x := ctx.Child(ui.Point{X: 10})
			other.Paint(x)
			ctx.Append(x.Commands())
		}
		Expect(w.draw(p.size)).To(BeTrue())
		first, second := p.commands[0].Image.Image, p.commands[1].Image.Image
		Expect(first == second).To(BeTrue(), "both widgets use the same immutable frame")
		now = start.Add(380 * ms)
		other.Play()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal([]color.RGBA{animatedColors[0], animatedColors[0]}))
		now = start.Add(660 * ms)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal([]color.RGBA{animatedColors[2], animatedColors[2]}))
		Expect(w.deadlines.Next()).To(Equal(start.Add(760 * ms)))
		now = start.Add(760 * ms)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal([]color.RGBA{animatedColors[2], animatedColors[0]}))
	})

	DescribeTable("freezes after final command visibility, including a failed show attempt", func(mode string) {
		var hidden bool
		root.paint = func(ctx *ui.PaintContext) {
			if hidden && mode == "omitted" {
				return
			}
			var sourceOrigin ui.Point
			if hidden && mode == "off viewport" {
				sourceOrigin.X = testViewport.Width
			}
			// The widget never sees the clip used by the final Append.
			source := ui.NewPaintContext(sourceOrigin)
			picture.Paint(source)
			if hidden && mode == "appended under clip" {
				clipped := ctx.Child(ui.Point{})
				clipped.SetClip(ui.Rect{X: testViewport.Width, Width: 1, Height: 1})
				clipped.Append(source.Commands())
				ctx.Append(clipped.Commands())
				return
			}
			ctx.Append(source.Commands())
		}
		Expect(w.draw(p.size)).To(BeTrue())
		now = start.Add(100 * ms)
		hidden = true
		p.beforeDraw = func() { now = now.Add(10 * ms) }
		Expect(w.draw(p.size)).To(BeTrue())
		p.beforeDraw = nil
		Expect(p.commands).To(BeEmpty())
		Expect(w.images.active).To(BeEmpty())
		Expect(w.deadlines.Next()).To(BeZero())
		now = now.Add(time.Second)
		hidden = false
		p.skips = p.frames + 1
		Expect(w.draw(p.size)).To(BeFalse())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		Expect(w.deadlines.Next()).To(BeZero())
		now = now.Add(time.Second)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		Expect(w.deadlines.Next()).To(Equal(now.Add(160 * ms)))
	}, Entry("after a late Append clip", "appended under clip"), Entry("outside the viewport", "off viewport"), Entry("when an ancestor omits its commands", "omitted"))

	DescribeTable("keeps the presented image clock running through unsuccessful absence", func(clipped bool) {
		hidden := false
		root.paint = func(ctx *ui.PaintContext) {
			if !hidden {
				picture.Paint(ctx)
			} else if clipped {
				source := ui.NewPaintContext(ui.Point{})
				picture.Paint(source)
				child := ctx.Child(ui.Point{})
				child.SetClip(ui.Rect{X: testViewport.Width, Width: 1, Height: 1})
				child.Append(source.Commands())
				ctx.Append(child.Commands())
			}
		}
		Expect(w.draw(p.size)).To(BeTrue())
		hidden = true
		p.skips = 3
		for _, elapsed := range []time.Duration{50 * ms, 90 * ms} {
			now = start.Add(elapsed)
			Expect(w.draw(p.size)).To(BeFalse())
			Expect(p.commands).To(BeEmpty())
			Expect(w.deadlines.Next()).To(BeZero(), "only the presentation retry should drive the next attempt")
		}
		hidden = false
		now = start.Add(110 * ms)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		Expect(w.deadlines.Next()).To(Equal(now.Add(160 * ms)))
	}, Entry("when an ancestor omits the image", false), Entry("when a late Append clip removes the image", true))

	It("freezes even if hide and show events arrive before the next drawable probe", func() {
		Expect(w.draw(p.size)).To(BeTrue())
		now = start.Add(50 * ms)
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true, CancelPointer: true})).To(Succeed())
		Expect(w.deadlines.Next()).To(BeZero())
		now = now.Add(time.Second)
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true})).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))
		Expect(w.deadlines.Next()).To(Equal(now.Add(30 * ms)))
	})

	It("suspends on drawable loss and reduced motion and drops registrations at replacement", func() {
		Expect(w.draw(p.size)).To(BeTrue())
		now = start.Add(100 * ms)
		p.size = ui.Size{}
		Expect(w.frameSize()).To(BeZero())
		Expect(w.draw(p.size)).To(BeFalse())
		Expect(w.deadlines.Next()).To(BeZero())
		now = now.Add(time.Second)
		p.size = testViewport
		Expect(w.frameSize()).To(Equal(testViewport))
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		Expect(w.deadlines.Next()).To(Equal(now.Add(170 * ms)))

		now = now.Add(10 * ms)
		w.setReducedMotion(true)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))
		Expect(w.deadlines.Next()).To(BeZero())
		now = now.Add(time.Second)
		w.setReducedMotion(false)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		Expect(w.deadlines.Next()).To(Equal(now.Add(160 * ms)))

		replacement := widget.NewAnimatedImage(picture.ID(), anim)
		Expect(w.replaceRoot(replacement)).To(Succeed())
		Expect(w.images.active).To(BeEmpty())
		Expect(w.deadlines.Next()).To(BeZero())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))
	})

	It("preserves position across speed, pause, loop override and restart, and rewinds on stop", func() {
		Expect(w.draw(p.size)).To(BeTrue())
		now = start.Add(30 * ms)
		Expect(picture.SetSpeed(2)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(Equal(start.Add(55 * ms)))
		for _, rate := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
			Expect(picture.SetSpeed(rate)).To(MatchError(ContainSubstring("positive and finite")))
		}
		now = start.Add(75 * ms)
		picture.Pause()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		Expect(w.deadlines.Next()).To(BeZero())
		now = now.Add(time.Second)
		picture.Play()
		picture.SetLoop(false)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(Equal(now.Add(75 * ms)))
		now = w.deadlines.Next()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[2:3]))
		Expect(w.deadlines.Next()).To(BeZero(), "holding the final frame needs no repeated presentation")
		now = now.Add(60 * ms)
		picture.SetLoop(true)
		picture.Play()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))
		now = now.Add(500 * ms) // 1,000 ms source time, past the original two passes.
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
		picture.Stop()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))
		Expect(w.deadlines.Next()).To(BeZero())
	})

	It("saturates very slow waits and skips huge numbers of passes without overflow", func() {
		Expect(picture.SetSpeed(math.SmallestNonzeroFloat64)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(Equal(start.Add(time.Duration(math.MaxInt64))))
		now = now.Add(time.Second)
		Expect(picture.SetSpeed(1)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(Equal(now.Add(80 * ms)))

		Expect(picture.SetSpeed(math.MaxFloat64)).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(w.deadlines.Next()).To(Equal(now.Add(ms)))
		now = w.deadlines.Next()
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[2:3]))
		Expect(w.deadlines.Next()).To(BeZero())

		picture.SetLoop(true)
		picture.Play()
		Expect(w.draw(p.size)).To(BeTrue())
		now = now.Add(time.Second)
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(HaveLen(1))
		Expect(w.deadlines.Next()).To(Equal(now.Add(ms)))
	})

	It("does not wake for a one-frame sequence", func() {
		Expect(w.replaceRoot(widget.NewAnimatedImage("single", animatedGIF(0, 1)))).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		Expect(animationColors(p.commands)).To(Equal(animatedColors[:1]))
		Expect(w.deadlines.Next()).To(BeZero())
		Expect(w.images.active).To(BeEmpty())
	})

	It("cancels the live image clock on application close", func() {
		var source dispatcherSource
		d := newApplicationDispatcher(&source, func(applicationWindowOptions) (applicationPlatform, error) {
			return p, nil
		}, source.wake, func() bool { return true })
		d.now = func() time.Time { return now }
		source.timed = func(delay time.Duration) (applicationEvent, bool, error) {
			Expect(delay).To(Equal(80 * ms))
			Expect(w.images.active).To(HaveLen(1))
			Expect(p.frames).To(Equal(1))
			return applicationEvent{target: p, close: true}, true, nil
		}
		Expect(d.run(func() error {
			h, err := d.app.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) { return root, nil })
			Expect(err).NotTo(HaveOccurred())
			w = h.core.Load()
			w.motion.now = d.now
			return nil
		})).To(Succeed())
		Expect(p.frames).To(Equal(1))
		Expect(w.images.active).To(BeEmpty())
		Expect(w.deadlines.Next()).To(BeZero())
	})

	It("shares the RunApp scheduler with CSS and caret without starving either", func() {
		var source dispatcherSource
		used := false
		d := newApplicationDispatcher(&source, func(applicationWindowOptions) (applicationPlatform, error) {
			Expect(used).To(BeFalse())
			used = true
			return p, nil
		}, source.wake, func() bool { return true })
		d.now = func() time.Time { return now }
		p.focus = true
		picture = widget.NewAnimatedImage("animated", animatedGIF(-1, 10, 10, 10))
		field := widget.NewInputBox("field", widget.NewTextState(), widget.Style{FontSize: 10, TextColor: testCaretColor}, nil)
		root.children = []ui.Element{picture, field}
		root.layout = func(c *ui.LayoutContext, bounds ui.Constraints) (ui.Size, error) {
			layouts++
			if layouts == 1 {
				motion.From(c).Wake(start.Add(100 * ms))
			}
			_, err := picture.Layout(c, bounds)
			Expect(err).NotTo(HaveOccurred())
			return field.Layout(c, bounds)
		}
		root.paint = func(c *ui.PaintContext) { picture.Paint(c); field.Paint(c) }
		var waits, visits, owners int
		source.timed = func(delay time.Duration) (applicationEvent, bool, error) {
			waits++
			switch waits {
			case 1:
				Expect(layouts).To(Equal(1))
				Expect(delay).To(Equal(100 * ms))
			case 2:
				Expect(layouts).To(Equal(2), "simultaneous CSS work must not take the image-only path")
				Expect(delay).To(Equal(100 * ms))
				Expect(animationColors(p.commands)).To(Equal(animatedColors[1:2]))
				visits, owners = root.visits, p.textOwners
			case 3:
				Expect(layouts).To(Equal(2))
				Expect(root.visits).To(Equal(visits))
				Expect(p.textOwners).To(Equal(owners))
				Expect(animationColors(p.commands)).To(Equal(animatedColors[2:3]))
				Expect(p.area.Owner).To(Equal(field.ID()))
				Expect(delay).To(Equal(300 * ms))
			default:
				Expect(waits).To(Equal(4))
				Expect(delay).To(Equal(500 * ms))
				for _, c := range p.commands {
					Expect(c.Type == ui.PaintRect && c.Color == testCaretColor).To(BeFalse(), "the shared caret deadline hid the caret")
				}
				return applicationEvent{quit: true}, true, nil
			}
			now = now.Add(delay)
			return applicationEvent{}, false, nil
		}
		Expect(d.run(func() error {
			h, err := d.app.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) { return root, nil })
			Expect(err).NotTo(HaveOccurred())
			w = h.core.Load()
			w.motion.now = d.now
			return w.router.Focus(field.ID())
		})).To(Succeed())
		Expect(waits).To(Equal(4))
		Expect(p.frames).To(Equal(4))
		Expect(w.deadlines.Next()).To(BeZero())
		Expect(w.images.active).To(BeEmpty())
	})
})

func TestFastAnimatedImageScheduling(t *testing.T) {
	for _, loop := range []string{"Run", "RunApp"} {
		for _, tc := range []struct {
			name  string
			loops int
			speed float64
			waits int
			frame int
		}{
			{name: "infinite whole passes per ns", loops: 0, speed: 20_000_000},
			{name: "infinite sub-resolution changes", loops: 0, speed: 10_000_011, waits: 2, frame: 1},
			{name: "finite whole passes per ns", loops: -1, speed: 20_000_000, waits: 1, frame: 1},
		} {
			t.Run(loop+"/"+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					a, err := loadAnimatedGIF(tc.loops, 1, 1)
					if err != nil {
						t.Fatal(err)
					}
					picture := widget.NewAnimatedImage("animated", a)
					if err := picture.SetSpeed(tc.speed); err != nil {
						t.Fatal(err)
					}
					p := &animationPlatform{caretPlatform: caretPlatform{fakePlatform: fakePlatform{size: testViewport}}}
					var waits, idle int
					p.beforeDraw = func() {
						if p.frames >= 2 {
							t.Fatal("redrew without waiting or after final frame")
						}
						time.Sleep(5 * time.Nanosecond)
					}
					checkFrame := func(frame int) {
						t.Helper()
						got := animationColors(p.commands)
						if len(got) != 1 || got[0] != animatedColors[frame] {
							t.Fatalf("frame colors = %v, want frame %d", got, frame)
						}
					}
					timed := func(d time.Duration) bool {
						waits++
						if d != time.Millisecond || waits > tc.waits || p.frames != waits {
							t.Fatalf("timed wait %d = %v after %d draws", waits, d, p.frames)
						}
						if waits > 1 {
							checkFrame(tc.frame)
							return true
						}
						checkFrame(0)
						time.Sleep(d)
						return false
					}
					blocked := func() {
						idle++
						checkFrame(tc.frame)
					}
					if loop == "Run" {
						p.timed = func(d time.Duration) (sdl3.EventResult, bool, error) {
							if timed(d) {
								return sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}, true, nil
							}
							return sdl3.EventResult{}, false, nil
						}
						p.wait = func() (sdl3.EventResult, error) {
							blocked()
							return sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}, nil
						}
						err = runWindow(p, ui.Color{A: 255}, accessibilityOptions{}, func(*Handle) (ui.Element, error) {
							return picture, nil
						})
					} else {
						var source dispatcherSource
						source.timed = func(d time.Duration) (applicationEvent, bool, error) {
							quit := timed(d)
							return applicationEvent{quit: quit}, quit, nil
						}
						source.idle = func() (applicationEvent, error) {
							blocked()
							return applicationEvent{quit: true}, nil
						}
						d := newApplicationDispatcher(&source, func(applicationWindowOptions) (applicationPlatform, error) {
							return p, nil
						}, source.wake, func() bool { return true })
						err = d.run(func() error {
							_, err := d.app.newWindow(applicationWindowOptions{}, func(*Handle) (ui.Element, error) {
								return picture, nil
							})
							return err
						})
					}
					if err != nil {
						t.Fatal(err)
					}
					wantFrames, wantIdle := 1, 1
					if tc.waits != 0 {
						wantFrames = 2
					}
					if tc.waits == 2 {
						wantIdle = 0
					}
					if waits != tc.waits || idle != wantIdle || p.frames != wantFrames {
						t.Fatalf("timed waits=%d, blocking waits=%d, draws=%d; want %d, %d, %d", waits, idle, p.frames, tc.waits, wantIdle, wantFrames)
					}
				})
			})
		}
	}
}

func TestSingleWindowAnimatedImages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const ms = time.Millisecond
		a, err := loadAnimatedGIF(-1, 8, 19, 11)
		if err != nil {
			t.Fatal(err)
		}
		p := &animationPlatform{caretPlatform: caretPlatform{fakePlatform: fakePlatform{size: testViewport, skips: 1}}}
		w, err := newWindow(p, widget.NewAnimatedImage("animated", a))
		if err != nil {
			t.Fatal(err)
		}
		var waits, idle int
		p.timed = func(delay time.Duration) (sdl3.EventResult, bool, error) {
			waits++
			switch waits {
			case 1:
				if delay != 16*ms || !w.deadlines.Next().IsZero() {
					t.Fatalf("first failed presentation requested wait %v with deadlines %v", delay, w.deadlines.Next())
				}
				time.Sleep(delay)
			case 2:
				if delay != 80*ms {
					t.Fatalf("first image wait = %v, want 80ms", delay)
				}
				time.Sleep(280 * ms) // A late wake should skip the second frame.
			default:
				t.Fatalf("unexpected timed wait %d (%v)", waits, delay)
			}
			return sdl3.EventResult{}, false, nil
		}
		p.wait = func() (sdl3.EventResult, error) {
			idle++
			got := animationColors(p.commands)
			if p.frames != 3 || len(got) != 1 || got[0] != animatedColors[2] {
				t.Fatalf("blocking idle after %d attempts with image colors %v", p.frames, got)
			}
			return sdl3.EventResult{Event: ui.Event{Type: ui.EventQuit}}, nil
		}
		if err := w.run(); err != nil {
			t.Fatal(err)
		}
		if idle != 1 || waits != 2 || !w.deadlines.Next().IsZero() || len(w.images.active) != 0 {
			t.Fatalf("incorrect idle or teardown: blocking waits=%d timed waits=%d active=%d", idle, waits, len(w.images.active))
		}
	})
}
