package css

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Use a plain FS so Stat cannot open and close a second handle.
type sourceFS struct {
	file  *sourceFile
	opens int
}

func (s *sourceFS) Open(string) (fs.File, error) {
	s.opens++
	return s.file, nil
}

type sourceFile struct {
	fs.File
	reader            *strings.Reader
	readErr, closeErr error
	closes            int
}

func (f *sourceFile) Read(b []byte) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	return f.reader.Read(b)
}

func (f *sourceFile) Close() error {
	f.closes++
	return errors.Join(f.File.Close(), f.closeErr)
}

var _ = Describe("Application stylesheet reads", func() {
	var file *sourceFile
	var assets *sourceFS
	BeforeEach(func() {
		// Stat reports zero bytes. The reader can supply more than that.
		files := fstest.MapFS{"base": {}}
		f, err := files.Open("base")
		Expect(err).NotTo(HaveOccurred())
		file = &sourceFile{File: f, reader: strings.NewReader("")}
		assets = &sourceFS{file: file}
	})
	read := func() error {
		files := ThemeFiles{FS: assets, Base: "base", Light: "light", Dark: "dark"}
		sources, err := files.Read()
		Expect(sources).To(BeZero())
		Expect(assets.opens).To(Equal(1))
		Expect(file.closes).To(Equal(1))
		return err
	}
	It("stops a growing source one byte beyond the limit", func() {
		file.reader = strings.NewReader(strings.Repeat(" ", MaxSourceBytes+20))
		Expect(read()).To(MatchError(ContainSubstring("source limit")))
		Expect(file.reader.Len()).To(Equal(19))
	})
	It("rejects a close failure even after a successful read", func() {
		file.closeErr = errors.New("close failure")
		Expect(read()).To(MatchError(file.closeErr))
	})
	It("preserves both read and close errors", func() {
		file.readErr = errors.New("read failure")
		file.closeErr = errors.New("close failure")
		Expect(read()).To(And(MatchError(file.readErr), MatchError(file.closeErr)))
	})
})

var _ = Describe("CSS file reload", func() {
	var reloader *Reloader
	var base, light, dark string
	write := func(path, text string) {
		GinkgoHelper()
		Expect(os.WriteFile(path, []byte(text), 0600)).To(Succeed())
	}

	BeforeEach(func() {
		var err error
		reloader, err = NewReloader(mustRegistry(Subject{Root: true}, Subject{Type: "knob"}), ThemeDark)
		Expect(err).NotTo(HaveOccurred())
		dir := GinkgoT().TempDir()
		base = filepath.Join(dir, "base.css")
		light = filepath.Join(dir, "light.css")
		dark = filepath.Join(dir, "dark.css")
		write(base, `knob { width: 10px; color: #000; }`)
		write(light, `knob { color: #111; }`)
		write(dark, `knob { color: #222; }`)
	})

	It("captures named sources in base, light, dark order even if the files change later", func() {
		sources, err := ReadThemeFiles(base, light, dark)
		Expect(err).NotTo(HaveOccurred())

		for _, path := range []string{base, light, dark} {
			write(path, `knob { color: #fff; }`)
		}
		Expect(sources).To(Equal([3]Source{
			{Name: base, Text: `knob { width: 10px; color: #000; }`},
			{Name: light, Text: `knob { color: #111; }`},
			{Name: dark, Text: `knob { color: #222; }`},
		}))
	})

	It("returns no partial sources when reading the final file fails", func() {
		dir := filepath.Dir(dark)
		sources, err := ReadThemeFiles(base, light, dir)
		Expect(err).To(MatchError(fmt.Sprintf("css: reload dark file: %q is not a regular file", dir)))
		Expect(sources).To(Equal([3]Source{}))
	})

	It("rereads all three files on demand and compiles base before each variant", func() {
		Expect(reloader.ReloadFiles(base, light, dark)).To(Succeed())
		first, ok := reloader.Snapshot()
		Expect(ok).To(BeTrue())
		Expect(first.Generation()).To(Equal(uint64(1)))
		Expect(first.ActiveTheme()).To(Equal(ThemeDark))

		text := `knob { width: 12px; color: #fff; }`
		write(base, text+strings.Repeat(" ", MaxSourceBytes-len(text)))
		write(light, `knob { color: #333; }`)
		write(dark, `knob { color: #444; }`)
		unchanged, _ := reloader.Snapshot()
		Expect(unchanged == first).To(BeTrue())

		Expect(reloader.ReloadFiles(base, light, dark)).To(Succeed())
		next, ok := reloader.Snapshot()
		Expect(ok).To(BeTrue())
		Expect(next.Generation()).To(Equal(first.Generation() + 1))
		Expect(next.ActiveTheme()).To(Equal(ThemeDark))
		Expect(next.Dirty(0)).To(BeZero())
		Expect(next.Dirty(1)).To(Equal(DirtyAll))

		for _, tc := range []struct {
			snapshot Snapshot
			theme    Theme
			width    float32
			gray     uint8
		}{
			{first, ThemeLight, 10, 0x11},
			{first, ThemeDark, 10, 0x22},
			{next, ThemeLight, 12, 0x33},
			{next, ThemeDark, 12, 0x44},
		} {
			style, ok := tc.snapshot.Style(tc.theme, 1)
			Expect(ok).To(BeTrue())
			Expect(style.values["width"]).To(Equal(lengthValue{px: tc.width}))
			Expect(style.values["color"]).To(Equal(rgbaValue{tc.gray, tc.gray, tc.gray, 255}))
		}
	})

	DescribeTable("keeps the generation, selection, dirty flags and both variants on failure",
		func(breakFile func(string), message string, wantDiagnostic bool) {
			Expect(reloader.ReloadFiles(base, light, dark)).To(Succeed())
			Expect(reloader.SwitchTheme(ThemeLight)).To(Succeed())
			before, ok := reloader.Snapshot()
			Expect(ok).To(BeTrue())
			Expect(before.Dirty(1)).To(Equal(DirtyPaint))
			write(light, `knob { width: 99px; }`)
			breakFile(dark)

			err := reloader.ReloadFiles(base, light, dark)
			Expect(err).To(MatchError(And(ContainSubstring(dark), ContainSubstring(message))))
			diagnostic, ok := errors.AsType[*ParseDiagnostic](err)
			Expect(ok).To(Equal(wantDiagnostic))
			if wantDiagnostic {
				Expect(diagnostic.Name).To(Equal(dark))
				Expect(diagnostic.Line).To(Equal(2))
				Expect(diagnostic.Column).To(Equal(7))
			}
			current, ok := reloader.Snapshot()
			Expect(ok && current == before).To(BeTrue())
		},
		Entry("malformed inactive CSS", func(path string) { write(path, "knob {\ncolor #abc;\n}") }, ":2:7:", true),
		Entry("missing file", func(path string) { Expect(os.Remove(path)).To(Succeed()) }, "reload dark file", false),
		Entry("oversized file", func(path string) { write(path, strings.Repeat(" ", MaxSourceBytes+1)) }, fmt.Sprintf("%d-byte source limit", MaxSourceBytes), false),
		Entry("directory", func(path string) {
			Expect(os.Remove(path)).To(Succeed())
			Expect(os.Mkdir(path, 0700)).To(Succeed())
		}, "not a regular file", false),
	)

	It("preserves the filesystem error and does not publish on an initial failure", func() {
		missing := filepath.Join(filepath.Dir(base), "missing.css")
		err := reloader.ReloadFiles(missing, light, dark)
		Expect(err).To(MatchError(ContainSubstring(missing)))
		Expect(errors.Is(err, os.ErrNotExist)).To(BeTrue())
		_, ok := reloader.Snapshot()
		Expect(ok).To(BeFalse())
	})
})
