package widget_test

import (
	"image"
	"io/fs"
	"testing/fstest"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

type resourceThemeFS struct {
	files  fstest.MapFS
	sealed bool
}

func (s *resourceThemeFS) Open(name string) (fs.File, error) {
	if s.sealed {
		ginkgo.Fail("unexpected theme or resource file read: " + name)
	}
	return s.files.Open(name)
}

func (s *resourceThemeFS) load(options widget.ThemeOptions, elements ...ui.Element) (*widget.FileTheme, error) {
	return options.LoadThemeFS(s, "base.css", "light.css", "dark.css", elements...)
}

func newResourceThemeFS(base, light, dark string) *resourceThemeFS {
	return &resourceThemeFS{files: fstest.MapFS{
		"base.css":  {Data: []byte(base)},
		"light.css": {Data: []byte(light)},
		"dark.css":  {Data: []byte(dark)},
	}}
}

type resourceThemeFixture struct {
	options     widget.ThemeOptions
	measurement *ui.LayoutContext
	measured    map[string]string
}

func newResourceThemeFixture() *resourceThemeFixture {
	ginkgo.GinkgoHelper()
	var fixture resourceThemeFixture
	faceFiles := fstest.MapFS{
		"body.ttf":    {Data: goregular.TTF},
		"caption.ttf": {Data: gobold.TTF},
		"glyph.ttf":   {Data: goitalic.TTF},
		"mono.ttf":    {Data: gomono.TTF},
	}
	fixture.options.Fonts = make(map[string]ui.Font, len(faceFiles))
	for _, name := range []string{"body", "caption", "glyph", "mono"} {
		face, err := ui.LoadFontFS(faceFiles, name+".ttf")
		Expect(err).NotTo(HaveOccurred())
		fixture.options.Fonts[name] = face
	}
	fixture.options.Skins = make(map[string]ui.NineSlice)
	for index, name := range []string{"typed", "rest", "hover", "pressed"} {
		pixels := image.NewRGBA(image.Rect(0, 0, 12, 12))
		for i := 0; i < len(pixels.Pix); i += 4 {
			pixels.Pix[i], pixels.Pix[i+3] = byte(index*50), 255
		}
		img, err := ui.NewImage(pixels)
		Expect(err).NotTo(HaveOccurred())
		skin, err := ui.NewNineSlice(img, ui.SliceInsets{Top: 2, Right: 2, Bottom: 2, Left: 2}, 1)
		Expect(err).NotTo(HaveOccurred())
		fixture.options.Skins[name] = skin
	}
	fixture.measured = make(map[string]string)
	fixture.measurement = &ui.LayoutContext{Measure: func(text, name string, size float32) (ui.Size, error) {
		fixture.measured[text] = name
		return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 7, Height: size}, nil
	}}
	return &fixture
}

func (f *resourceThemeFixture) expectRuns(commands []ui.PaintCommand, caption, icon string) []ui.PaintCommand {
	ginkgo.GinkgoHelper()
	var runs []ui.PaintCommand
	for _, cmd := range commands {
		if cmd.Type == ui.PaintText {
			runs = append(runs, cmd)
		}
	}
	Expect(runs).To(ConsistOf(
		And(HaveField("Text", "Save"), HaveField("FontPath", caption)),
		And(HaveField("Text", "+"), HaveField("FontPath", icon)),
	))
	Expect(f.measured).To(HaveKeyWithValue("Save", caption))
	Expect(f.measured).To(HaveKeyWithValue("+", icon))
	return runs
}

func (f *resourceThemeFixture) expectSkin(commands []ui.PaintCommand, name string) {
	ginkgo.GinkgoHelper()
	// Compare source views, not destination geometry or renderer pixels.
	sourceImages := func(commands []ui.PaintCommand) []ui.Image {
		var images []ui.Image
		for _, cmd := range commands {
			if cmd.Type == ui.PaintImage {
				Expect(cmd.Image).NotTo(BeNil())
				images = append(images, cmd.Image.Image)
			}
		}
		return images
	}
	want := ui.NewPaintContext(ui.Point{})
	Expect(want.DrawNineSlice(f.options.Skins[name], ui.Rect{Width: 100, Height: 60})).To(Succeed())
	Expect(sourceImages(commands)).To(ConsistOf(sourceImages(want.Commands())))
	Expect(commands).NotTo(ContainElement(HaveField("Type", ui.PaintNineTile)))
}

var _ = ginkgo.Describe("Public CSS font and skin resources", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 300, Height: 150}}
	paint := func(element ui.Element) []ui.PaintCommand {
		context := ui.NewPaintContext(ui.Point{})
		element.Paint(context)
		return context.Commands()
	}

	ginkgo.It("keeps typed resources for absent declarations but exposes fills for explicit none", func() {
		f := newResourceThemeFixture()
		style := widget.DefaultStyle()
		style.FontPath = "body"
		style.BackgroundColor = ui.Color{R: 80, G: 20, B: 40, A: 255}
		style.Background = &ui.NineTile{Path: "legacy.png", Slice: ui.Edges{Left: 2}}
		button := widget.NewButton("save", "Save", style, nil)
		button.SetIcon("mono", '+')
		button.SetSkin(f.options.Skins["typed"])
		assets := newResourceThemeFS(`button#save:hover { background-image: none; }`, "", "")
		_, err := assets.load(f.options, button)
		Expect(err).NotTo(HaveOccurred())

		layout := func(want ui.StateMetadata) []ui.PaintCommand {
			ginkgo.GinkgoHelper()
			button.SetStateMetadata(want)
			clear(f.measured)
			_, err := button.Layout(f.measurement, constraints)
			Expect(err).NotTo(HaveOccurred())
			commands := paint(button)
			f.expectRuns(commands, "body", "mono")
			return commands
		}
		absent, hover := ui.StateMetadata{}, ui.StateMetadata{Hover: true}
		f.expectSkin(layout(absent), "typed")
		fills := func(commands []ui.PaintCommand) {
			ginkgo.GinkgoHelper()
			Expect(commands).NotTo(ContainElement(HaveField("Type", Or(Equal(ui.PaintImage), Equal(ui.PaintNineTile)))))
			Expect(commands).To(ContainElement(And(
				HaveField("Type", Or(Equal(ui.PaintRect), Equal(ui.PaintRoundedRect))),
				HaveField("Color", style.BackgroundColor),
			)))
		}
		fills(layout(hover))
		f.expectSkin(layout(absent), "typed")

		button.SetSkin(ui.NineSlice{})
		Expect(layout(absent)).To(ContainElement(And(
			HaveField("Type", ui.PaintNineTile), HaveField("NineTile", style.Background),
		)))
		fills(layout(hover))
	})

	ginkgo.It("uses a host face for the caption, and bypasses both CSS resources in LayoutResolved", func() {
		f := newResourceThemeFixture()
		style := widget.DefaultStyle()
		style.FontPath = "body"
		button := widget.NewButton("save", "Save", style, nil)
		button.SetIcon("mono", '+')
		button.SetSkin(f.options.Skins["typed"])
		label := widget.NewLabel("title", "Heading", style)
		assets := newResourceThemeFS(`
			button { font-family: "caption"; background-image: skin("rest"); }
			label { font-family: "go-mono"; }
		`, "", "")
		_, err := assets.load(f.options, button, label)
		Expect(err).NotTo(HaveOccurred())

		_, err = label.Layout(f.measurement, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(f.measured).To(HaveKeyWithValue("Heading", "go-mono"))
		Expect(paint(label)).To(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("FontPath", "go-mono"))))

		_, err = button.Layout(f.measurement, constraints)
		Expect(err).NotTo(HaveOccurred())
		f.expectSkin(paint(button), "rest")
		f.expectRuns(paint(button), "caption", "mono")

		clear(f.measured)
		explicit := style
		explicit.FontPath = "glyph"
		_, err = button.LayoutResolved(f.measurement, constraints, explicit)
		Expect(err).NotTo(HaveOccurred())
		f.expectSkin(paint(button), "typed")
		f.expectRuns(paint(button), "glyph", "mono")

		clear(f.measured)
		_, err = button.Layout(f.measurement, constraints)
		Expect(err).NotTo(HaveOccurred())
		f.expectSkin(paint(button), "rest")
		f.expectRuns(paint(button), "caption", "mono")
	})

	ginkgo.It("cascades caption, icon and state skins without shifting text, focus layers or pointer bounds", func() {
		f := newResourceThemeFixture()
		clicks := 0
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), func() { clicks++ })
		button.SetSkin(f.options.Skins["typed"])
		button.SetIcon("mono", '+')
		root := ui.NewStack("root", button)
		assets := newResourceThemeFS(`
			button { width: 80px; height: 40px; font-family: "body";
				border-width: 2px; border-color: #123; background-image: skin("typed"); }
			button#save { background-image: skin("rest"); }
			button#save:hover { background-image: skin("hover"); }
			button#save:active { background-image: skin("pressed"); }
			button#save:focus { border-color: #456; }
			button::part(label) { font-family: "mono"; }
			button#save::part(label) { font-family: "caption"; }
			button#save::part(icon) { font-family: "glyph"; }
			button::part(highlight) { background-color: #fff; height: 2px; }
		`, `button { background-image: skin("typed"); }
			button::part(label) { font-family: "body"; }`, "")
		_, err := assets.load(f.options, button)
		Expect(err).NotTo(HaveOccurred())
		assets.sealed = true
		var router ui.Router
		Expect(router.Register(root)).To(Succeed())
		Expect(router.Register(button)).To(Succeed())
		inside := ui.Point{X: 79, Y: 39}
		route := func(kind ui.EventType, point ui.Point) bool {
			ginkgo.GinkgoHelper()
			handled, err := router.Route(ui.Event{Target: root.ID(), Type: kind, Pointer: point})
			Expect(err).NotTo(HaveOccurred())
			return handled
		}
		check := func(skin string, border ui.Color) []ui.PaintCommand {
			ginkgo.GinkgoHelper()
			clear(f.measured)
			Expect(root.Layout(f.measurement, constraints)).To(Equal(ui.Size{Width: 80, Height: 40}))
			frame := ui.NewPaintContext(ui.Point{})
			frame.EnableAccessibilityBounds()
			root.Paint(frame)
			bounds, ok := frame.AccessibilityBounds(button.ID())
			Expect(ok).To(BeTrue())
			Expect(bounds).To(Equal(ui.Rect{Width: 80, Height: 40}))
			commands := frame.Commands()
			f.expectSkin(commands, skin)
			borderAt, firstImage, lastImage, highlightAt, firstText := -1, -1, -1, -1, -1
			for i, command := range commands {
				switch command.Type {
				case ui.PaintRect, ui.PaintRoundedRect:
					switch command.Color {
					case border:
						borderAt = i
					case ui.Color{R: 255, G: 255, B: 255, A: 255}:
						highlightAt = i
					}
				case ui.PaintImage:
					if firstImage == -1 {
						firstImage = i
					}
					lastImage = i
				case ui.PaintText:
					if firstText == -1 {
						firstText = i
					}
				}
			}
			Expect(borderAt).To(BeNumerically(">=", 0))
			Expect(firstImage).To(BeNumerically(">", borderAt))
			Expect(highlightAt).To(BeNumerically(">", lastImage))
			Expect(firstText).To(BeNumerically(">", highlightAt))
			runs := f.expectRuns(commands, "caption", "glyph")
			clear(f.measured)
			root.Paint(ui.NewPaintContext(ui.Point{}))
			Expect(f.measured).To(BeEmpty(), "steady paint does not measure text again")
			return runs
		}
		unfocused := ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
		focused := ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
		rest := check("rest", unfocused)
		route(ui.EventPointerMove, inside)
		Expect(check("hover", unfocused)).To(Equal(rest))
		Expect(route(ui.EventPointerDown, inside)).To(BeTrue())
		Expect(router.Focused()).To(Equal(button.ID()))
		Expect(check("pressed", focused)).To(Equal(rest))
		Expect(route(ui.EventPointerUp, inside)).To(BeTrue())
		Expect(clicks).To(Equal(1))
		Expect(check("hover", focused)).To(Equal(rest))
		outside := ui.Point{X: 80, Y: 39}
		route(ui.EventPointerMove, outside)
		Expect(route(ui.EventPointerDown, outside)).To(BeFalse())
		Expect(route(ui.EventPointerUp, outside)).To(BeFalse())
		Expect(clicks).To(Equal(1))
		Expect(check("rest", focused)).To(Equal(rest))

		button.SetIcon("", 0)
		Expect(root.Layout(f.measurement, constraints)).To(Equal(ui.Size{Width: 80, Height: 40}))
		Expect(paint(root)).NotTo(ContainElement(And(HaveField("Type", ui.PaintText), HaveField("FontPath", "glyph"))),
			"an icon-part face does not supply a glyph")
	})

	ginkgo.DescribeTable("rejects an interaction-dependent face on a widget",
		func(rule string) {
			f := newResourceThemeFixture()
			button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
			button.SetIcon("mono", '+')
			assets := newResourceThemeFS(`button { font-family: "body"; }`, "", rule)
			_, err := assets.load(f.options, button)
			Expect(err).To(MatchError(ContainSubstring("font-family")))
		},
		ginkgo.Entry("host on hover", `button:hover { font-family: "caption"; }`),
		ginkgo.Entry("label on focus", `button:focus::part(label) { font-family: "caption"; }`),
		ginkgo.Entry("icon on press", `button:active::part(icon) { font-family: "glyph"; }`),
	)

	ginkgo.It("retains custom host and part resources in old frames across palette switches and reloads", func() {
		f := newResourceThemeFixture()
		f.options.Subjects = []widget.StyleSubject{{
			Key: "panel", Type: "panel", ID: "main", Parts: []string{"badge", "cleared", "empty"},
		}}
		assets := newResourceThemeFS(`
			panel { font-family: "body"; background-image: skin("typed"); }
			panel#main { font-family: var(--face); background-image: var(--skin); }
			panel#main::part(badge) { font-family: "glyph"; background-image: skin("typed"); }
			panel#main::part(cleared) { background-image: none; }
		`, `:root { --face: "caption"; --skin: skin("rest"); }`,
			`:root { --face: "mono"; --skin: skin("hover"); }`)
		theme, err := assets.load(f.options)
		Expect(err).NotTo(HaveOccurred())
		oldLight := theme.Styles()
		rest, hover, pressed := f.options.Skins["rest"], f.options.Skins["hover"], f.options.Skins["pressed"]
		typed := f.options.Skins["typed"]
		check := func(frame widget.StyleFrame, face string, skin ui.NineSlice) {
			ginkgo.GinkgoHelper()
			host, ok := frame.Lookup("panel", 0)
			Expect(ok).To(BeTrue())
			family, present := host.FontFamily()
			Expect(present).To(BeTrue())
			Expect(family).To(Equal(face))
			resolved, present := host.Skin()
			Expect(present).To(BeTrue())
			Expect(resolved).To(Equal(skin))
			badge, ok := frame.Part("panel", "badge", 0)
			Expect(ok).To(BeTrue())
			family, present = badge.FontFamily()
			Expect(present).To(BeTrue())
			Expect(family).To(Equal("glyph"))
			resolved, present = badge.Skin()
			Expect(present).To(BeTrue())
			Expect(resolved).To(Equal(typed))
			cleared, ok := frame.Part("panel", "cleared", 0)
			Expect(ok).To(BeTrue())
			resolved, present = cleared.Skin()
			Expect(present).To(BeTrue())
			Expect(resolved).To(Equal(ui.NineSlice{}))
			empty, ok := frame.Part("panel", "empty", 0)
			Expect(ok).To(BeTrue())
			_, present = empty.FontFamily()
			Expect(present).To(BeFalse())
			_, present = empty.Skin()
			Expect(present).To(BeFalse())
		}
		check(oldLight, "caption", rest)

		clear(f.options.Fonts)
		clear(f.options.Skins)
		assets.sealed = true
		Expect(theme.SetDark(true)).To(Succeed())
		oldDark := theme.Styles()
		check(oldDark, "mono", hover)
		check(oldLight, "caption", rest)

		assets.sealed = false
		assets.files["dark.css"].Data = []byte(`:root { --face: "body"; --skin: skin("pressed"); }`)
		Expect(theme.Reload()).To(Succeed(), "reload uses the original registries")
		assets.sealed = true
		check(theme.Styles(), "body", pressed)
		check(oldDark, "mono", hover)
		check(oldLight, "caption", rest)
	})

	ginkgo.DescribeTable("rejects an invalid inactive palette without publishing either replacement",
		func(badDark, invalid string) {
			f := newResourceThemeFixture()
			button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
			button.SetIcon("mono", '+')
			assets := newResourceThemeFS(`button { font-family: var(--face); background-image: var(--skin); }`,
				`:root { --face: "body"; --skin: skin("rest"); }`,
				`:root { --face: "caption"; --skin: skin("hover"); }`)
			theme, err := assets.load(f.options, button)
			Expect(err).NotTo(HaveOccurred())
			check := func(face, skin string) {
				ginkgo.GinkgoHelper()
				clear(f.measured)
				_, err := button.Layout(f.measurement, constraints)
				Expect(err).NotTo(HaveOccurred())
				commands := paint(button)
				f.expectRuns(commands, face, "mono")
				f.expectSkin(commands, skin)
			}
			check("body", "rest")
			assets.files["light.css"].Data = []byte(`:root { --face: "glyph"; --skin: skin("pressed"); }`)
			assets.files["dark.css"].Data = []byte(badDark)
			Expect(theme.Reload()).To(MatchError(And(ContainSubstring("dark"), ContainSubstring(invalid))))
			assets.sealed = true
			check("body", "rest")
			Expect(theme.SetDark(true)).To(Succeed())
			check("caption", "hover")
		},
		ginkgo.Entry("unknown font", `:root { --face: "unregistered-face"; --skin: skin("hover"); }`, "unregistered-face"),
		ginkgo.Entry("unknown skin", `:root { --face: "caption"; --skin: skin("unregistered-skin"); }`, "unregistered-skin"),
		ginkgo.Entry("URL instead of a registered skin", `:root { --face: "caption"; --skin: url("file:///local.png"); }`, "URL"),
	)

	ginkgo.DescribeTable("rejects invalid registry entries even when CSS does not use them",
		func(kind, name string, zero bool) {
			f := newResourceThemeFixture()
			switch kind {
			case "font":
				face := f.options.Fonts["body"]
				if zero {
					face = ui.Font{}
				}
				f.options.Fonts[name] = face
			case "skin":
				skin := f.options.Skins["rest"]
				if zero {
					skin = ui.NineSlice{}
				}
				f.options.Skins[name] = skin
			}
			assets := newResourceThemeFS("", "", "")
			_, err := assets.load(f.options, widget.NewButton("save", "Save", widget.DefaultStyle(), nil))
			Expect(err).To(MatchError(ContainSubstring(kind)))
		},
		ginkgo.Entry("zero font", "font", "broken-face", true),
		ginkgo.Entry("font path", "font", "assets/body.ttf", false),
		ginkgo.Entry("built-in font collision", "font", "go-mono", false),
		ginkgo.Entry("zero skin", "skin", "broken-skin", true),
		ginkgo.Entry("skin path", "skin", "assets/rest.png", false),
		ginkgo.Entry("blank skin name", "skin", " ", false),
	)
})
