package widget_test

import (
	"reflect"
	"runtime"
	"testing/fstest"
	"time"
	"weak"

	"github.com/metalgrid/weld/internal/cursorstyle"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type cursorTestElement struct{ id ui.ID }

func (e cursorTestElement) ID() ui.ID { return e.id }

func (cursorTestElement) Layout(*ui.LayoutContext, ui.Constraints) (ui.Size, error) {
	return ui.Size{Width: 20, Height: 10}, nil
}

func (cursorTestElement) Paint(*ui.PaintContext)                      {}
func (cursorTestElement) HandleEvent(*ui.EventContext, ui.Event) bool { return false }

type cursorTestMetadata struct{ style ui.StyleMetadata }

func (m cursorTestMetadata) StyleMetadata() ui.StyleMetadata { return m.style }

type customCursorHost struct {
	widget.CursorStyle
	cursorTestElement
	cursorTestMetadata
}

type statefulCursorHost struct {
	customCursorHost
	state ui.StateMetadata
}

func (e *statefulCursorHost) StateMetadata() ui.StateMetadata { return e.state }

type cursorHostMissingMetadata struct {
	widget.CursorStyle
	cursorTestElement
}

type cursorHostMissingSlot struct {
	cursorTestElement
	cursorTestMetadata
}

type cursorHostNilSlot struct {
	*widget.CursorStyle
	cursorTestElement
	cursorTestMetadata
}

func newCustomCursorHost(id ui.ID, typ string, classes ...string) *customCursorHost {
	return &customCursorHost{
		id:    id,
		style: ui.StyleMetadata{Type: typ, Classes: classes},
	}
}

func newCursorThemeFS(base, light, dark string) fstest.MapFS {
	return fstest.MapFS{
		"base.css":  {Data: []byte(base)},
		"light.css": {Data: []byte(light)},
		"dark.css":  {Data: []byte(dark)},
	}
}

func loadCursorTheme(files fstest.MapFS, elements ...ui.Element) (*widget.FileTheme, error) {
	return widget.LoadThemeFS(files, "base.css", "light.css", "dark.css", elements...)
}

type customProvider struct{ *customCursorHost }

func (*customProvider) CursorAt(ui.Point) ui.Cursor { return ui.CursorText }

var _ = ginkgo.Describe("File themes on custom cursor hosts", func() {
	ginkgo.It("overrides CursorAt at a stationary hit and restores it on auto", func() {
		target := &customProvider{newCustomCursorHost("tool", "tool")}
		theme, err := loadCursorTheme(newCursorThemeFS("tool:hover { cursor: progress; }", "", "tool:hover { cursor: auto; }"), target)
		Expect(err).NotTo(HaveOccurred())
		row := ui.NewRow("row", target)
		_, err = row.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(row.CursorAt(ui.Point{X: 1, Y: 1})).To(Equal(ui.CursorProgress))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(row.CursorAt(ui.Point{X: 1, Y: 1})).To(Equal(ui.CursorText))
	})
	ginkgo.It("cascades host cursor selectors with a frozen identity and no public methods", func() {
		target := newCustomCursorHost("drag", "card", "interactive")
		other := newCustomCursorHost("other", "card", "interactive")
		Expect(reflect.TypeFor[*widget.CursorStyle]().NumMethod()).To(BeZero())
		_, providesCursor := any(target).(ui.CursorProvider)
		Expect(providesCursor).To(BeFalse())
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorAuto))

		files := newCursorThemeFS(`
			card { cursor: auto; }
			card.interactive { cursor: default; }
			card#drag.interactive { cursor: pointer; }
			card#drag.interactive:hover { cursor: grab; }
			card#drag.interactive:hover:focus { cursor: text; }
			card#drag.interactive:hover:active { cursor: grabbing; }
			card#drag.interactive:hover:focus:active { cursor: ew-resize; }
		`, "", `card#drag.interactive:hover { cursor: ns-resize; }`)
		theme, err := loadCursorTheme(files, target, other)
		Expect(err).NotTo(HaveOccurred())
		target.id, target.style.Type, target.style.Classes[0] = "new", "changed", "other"
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorGrab))
		Expect(cursorstyle.Lookup[ui.Cursor](target, true, false)).To(Equal(ui.CursorText))
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, true)).To(Equal(ui.CursorGrabbing))
		Expect(cursorstyle.Lookup[ui.Cursor](target, true, true)).To(Equal(ui.CursorEWResize))
		Expect(cursorstyle.Lookup[ui.Cursor](other, false, false)).To(Equal(ui.CursorDefault))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorNSResize))
		files["dark.css"].Data = []byte(`card#drag.interactive:hover { cursor: auto; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorAuto))
	})

	ginkgo.It("observes optional interaction metadata and does not style disabled controls", func() {
		target := &statefulCursorHost{customCursorHost: *newCustomCursorHost("drag", "card")}
		files := newCursorThemeFS(`
			card:hover { cursor: grab; }
			card:hover:focus:active { cursor: grabbing; }
			card:disabled { cursor: not-allowed; }
		`, "", "")
		_, err := loadCursorTheme(files, target)
		Expect(err).NotTo(HaveOccurred())
		target.state = ui.StateMetadata{Focus: true}
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, true)).To(Equal(ui.CursorGrabbing))
		target.state = ui.StateMetadata{Focus: true, Active: true}
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorGrabbing))
		target.state.Disabled = true
		Expect(cursorstyle.Lookup[ui.Cursor](target, true, true)).To(Equal(ui.CursorAuto))
	})

	ginkgo.It("does not give custom hosts builtin validation, layout, parts or HostStyle", func() {
		// The selector type does not turn a custom control into a builtin Switch.
		target := newCustomCursorHost("custom", "switch")
		files := newCursorThemeFS(`
			switch { width: 200px; indicator-size: 130px; cursor: grab; }
			switch::part(thumb), switch::part(fill) { cursor: progress; }
		`, "", "")
		theme, err := loadCursorTheme(files, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorGrab))
		Expect(target.Layout(nil, ui.Constraints{})).To(Equal(ui.Size{Width: 20, Height: 10}))
		Expect(theme.HostStyle(target)).Error().To(MatchError(ContainSubstring("unsupported element type")))
	})

	ginkgo.DescribeTable("refuses invalid custom registrations", func(element ui.Element, message string) {
		theme, err := loadCursorTheme(newCursorThemeFS("", "", ""), element)
		Expect(theme).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring(message)))
		Expect(cursorstyle.Lookup[ui.Cursor](element, false, false)).To(Equal(ui.CursorAuto))
	},
		ginkgo.Entry("nil custom element", (*customCursorHost)(nil), "nil element"),
		ginkgo.Entry("without metadata", &cursorHostMissingMetadata{}, "missing style metadata"),
		ginkgo.Entry("without a slot", &cursorHostMissingSlot{}, "unsupported element type"),
		ginkgo.Entry("with a nil embedded slot pointer", &cursorHostNilSlot{}, "unsupported element type"),
		ginkgo.Entry("with an empty type", newCustomCursorHost("drag", ""), "invalid style metadata type"),
		ginkgo.Entry("with an invalid class", newCustomCursorHost("drag", "card", ""), "invalid class name"),
		ginkgo.Entry("with an empty ID", newCustomCursorHost("", "card"), "element ID must not be empty"),
	)

	ginkgo.It("does not keep a custom host alive through the theme", func() {
		target := newCustomCursorHost("drag", "card")
		theme, err := loadCursorTheme(newCursorThemeFS(`card { cursor: grab; }`, "", ""), target)
		Expect(err).NotTo(HaveOccurred())
		ref := weak.Make(target)
		target = nil
		Eventually(func() *customCursorHost {
			runtime.GC()
			return ref.Value()
		}, 3*time.Second).Should(BeNil())
		runtime.KeepAlive(theme)
	})

	ginkgo.It("preserves custom and builtin attachments when registration or compilation fails", func() {
		target := newCustomCursorHost("drag", "card")
		button := widget.NewButton("save", "Save", widget.DefaultStyle(), nil)
		files := newCursorThemeFS("", `card, button { cursor: grab; }`, `card, button { cursor: grabbing; }`)
		theme, err := loadCursorTheme(files, target, button)
		Expect(err).NotTo(HaveOccurred())
		Expect(theme.SetDark(true)).To(Succeed())

		duplicate := newCustomCursorHost(button.ID(), "card")
		failed, err := loadCursorTheme(files, target, button, duplicate)
		Expect(failed).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("duplicate element ID")))
		badPalette := newCursorThemeFS(`card { cursor: pointer; }`, "", `card:hover { cursor: wait; }`)
		failed, err = loadCursorTheme(badPalette, button, target)
		Expect(failed).To(BeNil())
		Expect(err).To(MatchError(And(ContainSubstring("reload dark"), ContainSubstring("cursor"))))
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorGrabbing))
		Expect(theme.HostStyle(button)).Error().NotTo(HaveOccurred())

		files["light.css"].Data = []byte(`card { cursor: text; }`)
		files["dark.css"].Data = []byte(`card { cursor: url(unsupported.png); }`)
		Expect(theme.Reload()).To(MatchError(And(ContainSubstring("reload dark"), ContainSubstring("URL tokens are not supported"))))
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorGrabbing))
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorGrab))

		replacement, err := loadCursorTheme(newCursorThemeFS(`card { cursor: progress; }`, "", ""), target)
		Expect(err).NotTo(HaveOccurred())
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(replacement.SetDark(false)).To(Succeed())
		Expect(cursorstyle.Lookup[ui.Cursor](target, false, false)).To(Equal(ui.CursorProgress))
	})
})
