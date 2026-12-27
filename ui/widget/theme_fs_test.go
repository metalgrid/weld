package widget

import (
	"embed"
	"io/fs"
	"strings"
	"testing/fstest"

	"github.com/metalgrid/weld/internal/css"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type themeOpenFunc func(string) (fs.File, error)

func (f themeOpenFunc) Open(name string) (fs.File, error) { return f(name) }

var _ = ginkgo.Describe("LoadThemeFS", func() {
	newFS := func() fstest.MapFS {
		return fstest.MapFS{
			"theme/base.css": {Data: []byte("button { background-color: var(--color); }")},
			"light.css":      {Data: []byte(":root { --color: #123; }")},
			"dark.css":       {Data: []byte(":root { --color: #abc; }")},
		}
	}
	load := func(assets fs.FS, b *Button) (*FileTheme, error) {
		return LoadThemeFS(assets, "theme/base.css", "light.css", "dark.css", b)
	}
	ginkgo.It("isolates equal names and publishes both replacements only after successful validation", func() {
		a, b := NewButton("save", "Save", DefaultStyle(), nil), NewButton("save", "Save", DefaultStyle(), nil)
		assets := newFS()
		first, err := load(assets, a)
		Expect(err).NotTo(HaveOccurred())
		// A FileTheme value remains comparable even when the source is a map.
		copyOfFirst := *first
		Expect(copyOfFirst == *first).To(BeTrue())
		other := newFS()
		other["light.css"].Data = []byte(":root { --color: #456; }")
		second, err := load(other, b)
		Expect(err).NotTo(HaveOccurred())
		red := func(r uint8) OmegaMatcher { return HaveField("BackgroundColor.R", r) }
		Expect(first.HostStyle(a)).To(red(0x11))
		Expect(second.HostStyle(b)).To(red(0x44))
		Expect(first.SetDark(true)).To(Succeed())
		assets["light.css"].Data = []byte(":root { --color: #789; }")
		assets["dark.css"].Data = []byte("button { background-color: url(file:///tmp/local); }")
		Expect(first.Reload()).To(HaveOccurred())
		Expect(first.HostStyle(a)).To(red(0xaa))
		Expect(first.SetDark(false)).To(Succeed())
		Expect(first.HostStyle(a)).To(red(0x11))
		Expect(first.SetDark(true)).To(Succeed())
		assets["dark.css"].Data = []byte(":root { --color: #def; }")
		Expect(first.Reload()).To(Succeed())
		Expect(first.HostStyle(a)).To(red(0xdd))
		Expect(first.SetDark(false)).To(Succeed())
		Expect(first.HostStyle(a)).To(red(0x77))
		Expect(second.HostStyle(b)).To(red(0x44))
		delete(assets, "dark.css")
		Expect(load(assets, a)).Error().To(MatchError(fs.ErrNotExist))
		Expect(first.HostStyle(a)).To(red(0x77))
	})
	ginkgo.It("rejects all invalid names before opening a file", func() {
		b := NewButton("save", "Save", DefaultStyle(), nil)
		Expect(load(nil, b)).Error().To(HaveOccurred())
		Expect(load((*embed.FS)(nil), b)).Error().To(MatchError(fs.ErrInvalid))
		never := themeOpenFunc(func(string) (fs.File, error) { ginkgo.Fail("unexpected open"); return nil, fs.ErrInvalid })
		for _, name := range []string{"", ".", "../a", "a/../b", "a//b", "/etc/local", "a\x00b", "a\\b", "C:/a", "https:asset", "\xff"} {
			Expect(LoadThemeFS(never, "base", "light", name, b)).Error().To(MatchError(fs.ErrInvalid), name)
		}
	})
	ginkgo.It("lets a file system select a palette during a reload", func() {
		assets := newFS()
		b := NewButton("save", "Save", DefaultStyle(), nil)
		var theme *FileTheme
		source := themeOpenFunc(func(name string) (fs.File, error) {
			if theme != nil && name == "dark.css" {
				Expect(theme.SetDark(true)).To(Succeed())
			}
			return assets.Open(name)
		})
		var err error
		theme, err = load(source, b)
		Expect(err).NotTo(HaveOccurred())
		Expect(theme.Reload()).To(Succeed())
		Expect(theme.HostStyle(b)).To(HaveField("BackgroundColor.R", uint8(0xaa)))
	})
	ginkgo.It("enforces the source budget and rejects directories", func() {
		assets := newFS()
		b := NewButton("save", "Save", DefaultStyle(), nil)
		assets["theme/base.css"].Data = []byte(strings.Repeat(" ", css.MaxSourceBytes))
		_, err := load(assets, b)
		Expect(err).NotTo(HaveOccurred())
		assets["theme/base.css"].Data = append(assets["theme/base.css"].Data, ' ')
		Expect(load(assets, b)).Error().To(MatchError(ContainSubstring("source limit")))
		Expect(LoadThemeFS(assets, "theme", "light.css", "dark.css", b)).Error().To(MatchError(ContainSubstring("regular file")))
	})
})
