package drag_test

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestFormats(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Drag formats")
}

const (
	uriList  = "text/uri-list"
	plain    = "text/plain"
	utf8MIME = "text/plain;charset=utf-8"
)

var _ = Describe("External drag formats", func() {
	It("exports only explicit representations and snapshots them without calling providers", func(ctx SpecContext) {
		calls := 0
		data := ui.DragData{
			Value: 42,
			Files: []string{"/tmp/space #?%é", "/does/not/exist"},
			Text:  " hello\r\n",
			MIME: map[string]func(context.Context, io.Writer) error{
				"Application/X-Example; version=1": func(_ context.Context, w io.Writer) error {
					calls++
					_, err := io.WriteString(w, "payload")
					return err
				},
			},
		}
		writers, err := drag.Export(data)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(BeZero())
		Expect(writers).To(HaveLen(4))
		Expect(data.Files).To(Equal([]string{"/tmp/space #?%é", "/does/not/exist"}))
		Expect(data.MIME).To(HaveLen(1))
		data.Files[0] = "/changed"
		delete(data.MIME, "Application/X-Example; version=1")

		var dst strings.Builder
		Expect(writers[uriList](ctx, &dst)).To(Succeed())
		Expect(dst.String()).To(Equal("file:///tmp/space%20%23%3F%25%C3%A9\r\nfile:///does/not/exist\r\n"))
		drop, err := drag.Decode(uriList, []byte(dst.String()))
		Expect(err).NotTo(HaveOccurred())
		Expect(drop).To(Equal(ui.Drop{Files: []string{"/tmp/space #?%é", "/does/not/exist"}}))
		for _, name := range []string{plain, utf8MIME, "Application/X-Example; version=1"} {
			dst.Reset()
			Expect(writers[name](ctx, &dst)).To(Succeed())
			if name == "Application/X-Example; version=1" {
				Expect(dst.String()).To(Equal("payload"))
			} else {
				Expect(dst.String()).To(Equal(data.Text))
			}
		}
		Expect(calls).To(Equal(1))
		Expect(drag.Export(ui.DragData{Value: 42})).To(BeEmpty())
	})

	DescribeTable("rejects invalid custom providers before offering anything",
		func(name string, writer func(context.Context, io.Writer) error, message string) {
			writers, err := drag.Export(ui.DragData{Text: "ok", MIME: map[string]func(context.Context, io.Writer) error{name: writer}})
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(writers).To(BeEmpty())
		},
		Entry("private namespace", "Application/X-Weld-fake; version=1", ioDiscardProvider, "reserved"),
		Entry("built-in text collision", "Text/Plain; Charset=\"UTF-8\"", ioDiscardProvider, "reserved"),
		Entry("built-in files collision", "Text/URI-List", ioDiscardProvider, "reserved"),
		Entry("missing subtype", "application", ioDiscardProvider, "invalid MIME"),
		Entry("wildcard", "application/*", ioDiscardProvider, "invalid MIME"),
		Entry("embedded NUL", "image/png\x00", ioDiscardProvider, "invalid MIME"),
		Entry("oversized name", "application/"+strings.Repeat("a", 256), ioDiscardProvider, "invalid MIME"),
		Entry("nil provider", "image/png", nil, "nil provider"),
	)

	It("does not write a cancelled built-in transfer", func(ctx SpecContext) {
		providers, err := drag.Export(ui.DragData{Text: "hello"})
		Expect(err).NotTo(HaveOccurred())
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		var dst strings.Builder
		Expect(providers[utf8MIME](cancelled, &dst)).To(MatchError(context.Canceled))
		Expect(dst.Len()).To(BeZero())
	})

	It("chooses deterministic native names and advertises only usable metadata", func() {
		const alias = `Text/Plain; Charset="UTF-8"`
		const custom = "Application/X-Example; version=1"
		const legacy = "text/plain;charset=iso-8859-1"
		formats := []string{plain, alias, uriList, custom, legacy, "Application/X-Weld-private", "files", "bad/name\x00"}
		before := slices.Clone(formats)
		offer := drag.Foreign(formats, ui.DragMove|ui.DragAction(8))
		Expect(offer.Actions()).To(Equal(ui.DragMove))
		Expect(offer.HasFiles()).To(BeTrue())
		Expect(offer.HasText()).To(BeTrue())
		Expect(offer.HasMIME(custom)).To(BeTrue())
		Expect(offer.HasMIME(legacy)).To(BeTrue())
		for _, name := range []string{uriList, plain, alias, "Application/X-Weld-private", "files", "bad/name\x00"} {
			Expect(offer.HasMIME(name)).To(BeFalse())
		}
		_, ok := ui.DragValue[any](offer)
		Expect(ok).To(BeFalse())
		Expect(drag.Format(formats, ui.DropChoice{Action: ui.DragMove, Format: ui.DropText})).To(Equal(alias))
		Expect(drag.Format(formats, ui.DropChoice{Action: ui.DragMove, Format: ui.DropFiles})).To(Equal(uriList))
		Expect(drag.Format(formats, ui.DropChoice{Action: ui.DragMove, Format: custom})).To(Equal(custom))
		for _, name := range []string{"", strings.ToLower(custom), uriList, "Application/X-Weld-private"} {
			Expect(drag.Format(formats, ui.DropChoice{Action: ui.DragMove, Format: name})).To(BeEmpty())
		}
		Expect(drag.Format(formats, ui.DropChoice{Format: ui.DropText})).To(BeEmpty())
		Expect(formats).To(Equal(before))
		slices.Reverse(formats)
		Expect(drag.Format(formats, ui.DropChoice{Action: ui.DragMove, Format: ui.DropText})).To(Equal(alias))
		formats[4] = "changed"
		Expect(offer.HasMIME(custom)).To(BeTrue())
		formats = append(formats, utf8MIME, "Text/URI-List")
		Expect(drag.Format(formats, ui.DropChoice{Action: ui.DragCopy, Format: ui.DropText})).To(Equal(utf8MIME))
		Expect(drag.Format(formats, ui.DropChoice{Action: ui.DragCopy, Format: ui.DropFiles})).To(Equal(uriList))
	})

	It("decodes only the requested representation and owns returned bytes", func() {
		text, err := drag.Decode(`Text/Plain; Charset="UTF-8"`, []byte(" hé\r\n"))
		Expect(err).NotTo(HaveOccurred())
		Expect(text).To(Equal(ui.Drop{Text: " hé\r\n"}))
		data := []byte{0, 0xff}
		custom, err := drag.Decode("application/octet-stream", data)
		Expect(err).NotTo(HaveOccurred())
		data[0] = 1
		Expect(custom).To(Equal(ui.Drop{Bytes: []byte{0, 0xff}}))
		_, err = drag.Decode(plain, data)
		Expect(err).To(MatchError(ContainSubstring("UTF-8")))
		_, err = drag.Decode("APPLICATION/X-WELD-private", data)
		Expect(err).To(MatchError(ContainSubstring("reserved")))
	})

	It("accepts local file URI forms, comments and mixed line endings without normalizing paths", func() {
		drop, err := drag.Decode(uriList, []byte("# comment\r\n\nfile:///tmp/a%20b\r\nFILE://LOCALHOST/tmp/a/../b\nfile:/last"))
		Expect(err).NotTo(HaveOccurred())
		Expect(drop).To(Equal(ui.Drop{Files: []string{"/tmp/a b", "/tmp/a/../b", "/last"}}))
	})

	DescribeTable("rejects the entire URI list when it contains a non-local or malformed entry",
		func(line string) {
			drop, err := drag.Decode(uriList, []byte("file:///first\n"+line+"\n"))
			Expect(err).To(MatchError(ContainSubstring("URI list")))
			Expect(drop).To(Equal(ui.Drop{}))
		},
		Entry("remote authority", "file://host/path"),
		Entry("non-ASCII localhost lookalike", "file://localhoſt/path"),
		Entry("port", "file://localhost:80/path"),
		Entry("user info", "file://user@localhost/path"),
		Entry("non-file URL", "https://localhost/path"),
		Entry("query", "file:///path?"),
		Entry("fragment", "file:///path#"),
		Entry("opaque file URL", "file:relative/path"),
		Entry("scheme-relative path", "file:////host/path"),
		Entry("unescaped space", "file:///path name"),
		Entry("bad escape", "file:///path%GG"),
		Entry("encoded NUL", "file:///path%00"),
		Entry("encoded backslash", "file:///path%5Cother"),
		Entry("encoded newline", "file:///path%0Aother"),
		Entry("embedded carriage return", "file:///path\rother"),
		Entry("encoded path separator", "file:///%2Fhost/path"),
	)

	It("refuses an empty file list rather than reporting a successful file drop", func() {
		drop, err := drag.Decode(uriList, []byte("# comment\r\n\n"))
		Expect(err).To(MatchError(ContainSubstring("URI list contains no files")))
		Expect(drop).To(Equal(ui.Drop{}))
	})

	It("uses the configured target limit and rejects NUL in text", func() {
		drop, err := drag.DecodeLimit(ui.DropText, []byte("ok"), 2)
		Expect(err).NotTo(HaveOccurred())
		Expect(drop.Text).To(Equal("ok"))
		_, err = drag.DecodeLimit(ui.DropText, []byte("ok"), 1)
		Expect(err).To(HaveOccurred())
		_, err = drag.Decode(ui.DropText, []byte{'a', 0})
		Expect(err).To(HaveOccurred())
		_, err = drag.DecodeLimit("image/png", make([]byte, drag.DefaultLimit+1), drag.DefaultLimit+1)
		Expect(err).NotTo(HaveOccurred())
	})
	It("bounds incoming data and outgoing encoded file lists", func() {
		_, err := drag.Decode("image/png", bytes.Repeat([]byte{0}, drag.DefaultLimit))
		Expect(err).NotTo(HaveOccurred())
		_, err = drag.Decode("image/png", bytes.Repeat([]byte{0}, drag.DefaultLimit+1))
		Expect(err).To(MatchError(ContainSubstring("limit")))
		writers, err := drag.Export(ui.DragData{Files: []string{"/" + strings.Repeat(" ", drag.DefaultLimit/3)}})
		Expect(err).To(MatchError(ContainSubstring("limit")))
		Expect(writers).To(BeEmpty())
		writers, err = drag.Export(ui.DragData{Files: []string{"relative/file"}})
		Expect(err).To(MatchError(ContainSubstring("absolute local path")))
		Expect(writers).To(BeEmpty())
	})
})

func ioDiscardProvider(context.Context, io.Writer) error { return nil }
