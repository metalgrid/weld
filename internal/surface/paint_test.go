package surface_test

import (
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSurface(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "CSS surface painting")
}

var _ = Describe("CSS surface painting", func() {
	var ctx *ui.PaintContext
	var p surface.Painter
	BeforeEach(func() {
		ctx = ui.NewPaintContext(ui.Point{})
		p = surface.Painter{Context: ctx}
	})

	It("keeps shadow, glow, border, inner gradient, highlight, and fill in paint order", func() {
		styles := compile(`
			.sample { border-radius: 12px; border-width: 2px; border-color: #0000ff; background-color: #000000; }
			.sample::part(top) { background-color: #ffffff; }
			.sample::part(shadow) { background-color: #00000080; height: 7px; width: 3px; margin-top: 2px; }
			.sample::part(glow) { background-color: #0000ff40; }
			.sample::part(highlight) { background-color: #ffffff80; height: 4px; }
			.sample::part(fill) { color: #ffffff; background-color: #0000ff; }
		`)
		r := ui.Rect{X: 10, Y: 20, Width: 40, Height: 20}
		p.Surface(r, styles.base)
		p.Fill(ui.Rect{X: 11, Y: 21, Width: 38, Height: 18}, styles.fill, .5)
		white, black, blue := ui.Color{R: 255, G: 255, B: 255, A: 255}, ui.Color{A: 255}, ui.Color{B: 255, A: 255}
		Expect(ctx.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintShadow, Rect: r, Color: ui.Color{A: 128}, Shadow: ui.Shadow{Radius: 10, Blur: 7, Spread: 3, Offset: ui.Point{Y: 2}}},
			{Type: ui.PaintShadow, Rect: r, Color: ui.Color{B: 255, A: 64}, Shadow: ui.Shadow{Radius: 10, Blur: 4}},
			{Type: ui.PaintRoundedRect, Rect: r, Color: blue, RoundedRect: ui.RoundedRect{Radius: 10}},
			{Type: ui.PaintGradient, Rect: ui.Rect{X: 12, Y: 22, Width: 36, Height: 16}, RoundedRect: ui.RoundedRect{Radius: 8},
				Gradient: ui.Gradient{From: white, To: black, Direction: ui.GradientToBottom}},
			{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 18, Y: 22, Width: 24, Height: 4}, Color: ui.Color{R: 255, G: 255, B: 255, A: 128}, RoundedRect: ui.RoundedRect{Radius: 2}},
			{Type: ui.PaintGradient, Rect: ui.Rect{X: 11, Y: 21, Width: 19, Height: 18}, RoundedRect: ui.RoundedRect{Radius: 9},
				Gradient: ui.Gradient{From: white, To: blue, Direction: ui.GradientToBottom}},
		}))
	})

	It("omits only effects crossing the viewport and keeps the context clip on all commands", func() {
		styles := compile(`
			.sample { background-color: #ffffff; }
			.sample::part(fill) { background-color: #ffffff; }
			.sample::part(shadow) { background-color: #000000; height: 5px; }
			.sample::part(glow) { background-color: #0000ff; height: 2px; }
		`)
		clip := ui.Rect{X: 4, Y: 4, Width: 20, Height: 18}
		ctx = ctx.Child(ui.Point{X: 10, Y: 20})
		ctx.SetClip(clip)
		p = surface.Painter{Context: ctx, EffectsClip: &clip}
		p.Surface(ui.Rect{X: 6, Y: 6, Width: 10, Height: 10}, styles.base)
		p.Surface(ui.Rect{X: 6, Y: 20, Width: 10, Height: 10}, styles.base)
		p.Fill(ui.Rect{X: 6, Y: 20, Width: 10, Height: 10}, styles.fill, .5)
		local := func(x, y, w, h float32) ui.Rect { return ui.Rect{X: x + 10, Y: y + 20, Width: w, Height: h} }
		translatedClip := new(local(4, 4, 20, 18))
		white := ui.Color{R: 255, G: 255, B: 255, A: 255}
		Expect(ctx.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintShadow, Rect: local(6, 6, 10, 10), Color: ui.Color{B: 255, A: 255}, Shadow: ui.Shadow{Blur: 2}, Clip: translatedClip},
			{Type: ui.PaintRect, Rect: local(6, 6, 10, 10), Color: white, Clip: translatedClip},
			{Type: ui.PaintRect, Rect: local(6, 20, 10, 10), Color: white, Clip: translatedClip},
			{Type: ui.PaintRoundedRect, Rect: local(6, 20, 5, 10), Color: white, RoundedRect: ui.RoundedRect{Radius: 2.5}, Clip: translatedClip},
		}))
	})

	It("skips transparent solids, borders, and effects without shrinking the background", func() {
		styles := compile(`
			.sample { background-color: #ffffff; border-width: 4px; border-color: transparent; }
			.sample::part(highlight), .sample::part(shadow), .sample::part(glow) { background-color: transparent; }
			.sample::part(fill) { background-color: transparent; }
		`)
		r := ui.Rect{Width: 10, Height: 10}
		p.Surface(r, styles.base)
		p.Solid(r, ui.Color{R: 255}, 0)
		p.Fill(r, styles.fill, 1)
		p.Fill(r, compile(`.sample::part(fill) { background-color: #ffffff; }`).fill, 0)
		p.Surface(ui.Rect{Width: 10}, styles.base)
		Expect(ctx.Commands()).To(Equal([]ui.PaintCommand{{Type: ui.PaintRect, Rect: r, Color: ui.Color{R: 255, G: 255, B: 255, A: 255}}}))
	})

	It("prioritizes nine-tile, CSS top, host gradient, and solid backgrounds", func() {
		r := ui.Rect{Width: 40, Height: 20}
		hostGradient := &ui.Gradient{From: ui.Color{R: 1, A: 255}, To: ui.Color{B: 255, A: 255}, Direction: ui.GradientToRight}
		image := &ui.NineTile{Path: "button.png", Slice: ui.Edges{Left: 2}}
		withImage := compile(`.sample { background-color: #0000ff; }
			.sample::part(top) { background-color: #ffffff; }`).base.WithBackground(ui.Color{G: 255, A: 255}, 4, hostGradient, image)
		withTop := compile(`.sample { background-color: #0000ff; }
			.sample::part(top) { background-color: #ffffff; }`).base.WithBackground(ui.Color{G: 255, A: 255}, 4, hostGradient, nil)
		withGradient := compile(`.sample {}`).base.WithBackground(ui.Color{G: 255, A: 255}, 4, hostGradient, nil)
		withSolid := compile(`.sample {}`).base.WithBackground(ui.Color{G: 255, A: 255}, 0, nil, nil)
		p.Surface(r, withImage)
		p.Surface(r, withTop)
		p.Surface(r, withGradient)
		p.Surface(r, withSolid)
		Expect(ctx.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintNineTile, Rect: r, NineTile: image},
			{Type: ui.PaintGradient, Rect: r, RoundedRect: ui.RoundedRect{Radius: 4},
				Gradient: ui.Gradient{From: ui.Color{R: 255, G: 255, B: 255, A: 255}, To: ui.Color{B: 255, A: 255}}},
			{Type: ui.PaintRoundedRect, Rect: r, Color: ui.Color{G: 255, A: 255}, RoundedRect: ui.RoundedRect{Radius: 4}},
			{Type: ui.PaintGradient, Rect: r, Color: ui.Color{G: 255, A: 255}, RoundedRect: ui.RoundedRect{Radius: 4}, Gradient: *hostGradient},
			{Type: ui.PaintRect, Rect: r, Color: ui.Color{G: 255, A: 255}},
		}))
	})

	It("keeps resolved CSS color and radius ahead of host fallbacks and owns optional payloads", func() {
		styles := compile(`.sample { background-color: transparent; border-radius: 0px; }`).base
		hostGradient := &ui.Gradient{From: ui.Color{R: 1, A: 255}, To: ui.Color{B: 255, A: 255}}
		image := &ui.NineTile{Path: "original.png", Slice: ui.Edges{Left: 2}}
		styled := styles.WithBackground(ui.Color{G: 255, A: 255}, 8, hostGradient, image)
		hostGradient.Direction = ui.GradientToRight
		image.Path = "changed.png"
		p.Surface(ui.Rect{Width: 20, Height: 10}, styled)
		commands := ctx.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Type).To(Equal(ui.PaintNineTile))
		Expect(commands[0].NineTile).To(Equal(&ui.NineTile{Path: "original.png", Slice: ui.Edges{Left: 2}}))

		ctx = ui.NewPaintContext(ui.Point{})
		p.Context = ctx
		styled = styles.WithBackground(ui.Color{G: 255, A: 255}, 8, hostGradient, nil)
		p.Surface(ui.Rect{Width: 20, Height: 10}, styled)
		Expect(ctx.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintGradient, Rect: ui.Rect{Width: 20, Height: 10}, Color: ui.Color{},
				Gradient: ui.Gradient{From: ui.Color{R: 1, A: 255}, To: ui.Color{B: 255, A: 255}, Direction: ui.GradientToRight}},
		}))
	})

	It("can replace every interior background source without removing other layers", func() {
		styles := compile(`
			.sample { border-radius: 4px; border-width: 1px; border-color: #111; background-color: #222; }
			.sample::part(top) { background-color: #333; }
			.sample::part(highlight) { background-color: #444; }
		`)
		styled := styles.base.WithBackground(ui.Color{}, 0, &ui.Gradient{}, &ui.NineTile{Path: "track.png"})
		r := ui.Rect{Width: 40, Height: 20}
		ink := ui.Color{R: 0x55, G: 0x55, B: 0x55, A: 255}
		p.Surface(r, styled.WithSolidBackground(ink))
		commands := ctx.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[1]).To(Equal(ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 1, Y: 1, Width: 38, Height: 18},
			Color: ink, RoundedRect: ui.RoundedRect{Radius: 3}}))
		p.Surface(r, styled.WithSolidBackground(ui.Color{}))
		Expect(ctx.Commands()[3:]).To(Equal([]ui.PaintCommand{commands[0], commands[2]}))
	})

	It("distinguishes an omitted fill from either explicitly transparent stop", func() {
		Expect(compile(`.sample {}`).fill.HasStops()).To(BeFalse())
		Expect(compile(`.sample::part(fill) { color: transparent; }`).fill.HasStops()).To(BeTrue())
		Expect(compile(`.sample::part(fill) { background-color: transparent; }`).fill.HasStops()).To(BeTrue())
	})

	It("reports only visible CSS decorations through HasLayers", func() {
		Expect(surface.Style{}.HasLayers()).To(BeFalse())
		Expect(compile(`.sample { background-color: #ffffff; border-radius: 4px; }`).base.HasLayers()).To(BeFalse())
		for _, source := range []string{
			`.sample { border-width: 1px; border-color: #ff0000; }`,
			`.sample::part(top) { background-color: #ffffff; }`,
			`.sample::part(highlight) { background-color: #ffffff; }`,
			`.sample::part(shadow) { background-color: #00000080; }`,
			`.sample::part(glow) { background-color: #0000ff40; }`,
		} {
			Expect(compile(source).base.HasLayers()).To(BeTrue(), source)
		}
	})

	It("keeps explicitly transparent gradient stops and uses a lone fill color as a solid", func() {
		styles := compile(`
			.sample { background-color: #0000ff; }
			.sample::part(top) { background-color: transparent; }
			.sample::part(fill) { color: #0000ff; background-color: transparent; }
		`)
		r := ui.Rect{Width: 20, Height: 12}
		p.Surface(r, styles.base)
		p.Fill(r, styles.fill, .5)
		p.Fill(r, compile(`.sample::part(fill) { color: #0000ff; border-radius: 0px; }`).fill, .5)
		blue := ui.Color{B: 255, A: 255}
		filled := ui.Rect{Width: 10, Height: 12}
		Expect(ctx.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintGradient, Rect: r, Gradient: ui.Gradient{To: blue}},
			{Type: ui.PaintGradient, Rect: filled, Gradient: ui.Gradient{From: blue}, RoundedRect: ui.RoundedRect{Radius: 5}},
			{Type: ui.PaintRect, Rect: filled, Color: blue},
		}))
	})
})

type sampleStyles struct {
	base surface.Style
	fill surface.Fill
}

func compile(source string) sampleStyles {
	subjects := []css.Subject{{Root: true}}
	parts := [...]string{"", "top", "shadow", "glow", "highlight", "fill"}
	for _, part := range parts {
		subjects = append(subjects, css.Subject{Classes: []string{"sample"}, Part: part})
	}
	registry, err := css.NewRegistry(subjects)
	Expect(err).NotTo(HaveOccurred())
	styles, err := css.Compile(registry, []css.Source{{Name: "test.css", Text: source}}, nil)
	Expect(err).NotTo(HaveOccurred())
	resolved := make(map[string]css.Style, len(parts))
	for i, part := range parts {
		style, ok := styles.Style(i + 1)
		Expect(ok).To(BeTrue())
		resolved[part] = style
	}
	return sampleStyles{
		base: surface.NewStyle(resolved[""], surface.Parts{
			Top: resolved["top"], Shadow: resolved["shadow"], Glow: resolved["glow"], Highlight: resolved["highlight"],
		}),
		fill: surface.NewFill(resolved["fill"]),
	}
}
