package ui

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"io/fs"
	"math"
	"os"
	"testing/fstest"

	"github.com/metalgrid/weld/internal/fontasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

var _ = Describe("Font assets", func() {
	const name = "fonts/asset.dat"

	It("has no data for a zero font", func() {
		Expect(fontasset.Resolve(Font{})).To(BeNil())
	})

	It("loads the original TTF bytes independent of the file extension or filesystem lifetime", func() {
		contents := bytes.Clone(goregular.TTF)
		assets := fstest.MapFS{name: {Data: contents}}
		font, err := LoadFontFS(assets, name, FontLimits{MaxBytes: int64(len(contents))})
		Expect(err).NotTo(HaveOccurred())
		clear(contents)
		delete(assets, name)

		data := fontasset.Resolve(font)
		Expect(data).NotTo(BeNil())
		Expect(data.Bytes).To(Equal(goregular.TTF))
		Expect(data.ID).To(Equal(sha256.Sum256(goregular.TTF)))
		copyOfFont := font
		Expect(copyOfFont == font).To(BeTrue())
		Expect(fontasset.Resolve(copyOfFont)).To(BeIdenticalTo(data))

		assets = fstest.MapFS{"same.otf": {Data: goregular.TTF}, "different.ttf": {Data: gobold.TTF}}
		same, err := LoadFontFS(assets, "same.otf")
		Expect(err).NotTo(HaveOccurred())
		Expect(fontasset.Resolve(same).ID).To(Equal(data.ID))
		different, err := LoadFontFS(assets, "different.ttf")
		Expect(err).NotTo(HaveOccurred())
		Expect(fontasset.Resolve(different).ID).NotTo(Equal(data.ID))
	})

	It("accepts a single OpenType CFF font", func() {
		assets := os.DirFS("testdata/font")
		want, err := fs.ReadFile(assets, "CFFTest.otf")
		Expect(err).NotTo(HaveOccurred())
		font, err := LoadFontFS(assets, "CFFTest.otf", FontLimits{})
		Expect(err).NotTo(HaveOccurred())
		Expect(fontasset.Resolve(font).Bytes).To(Equal(want))
		Expect(fontasset.Resolve(font).ID).To(Equal(sha256.Sum256(want)))
	})

	It("loads CFF2 and rejects corrupt table ranges and headers", func() {
		data, err := os.ReadFile("testdata/font/TestHVAROne.otf")
		Expect(err).NotTo(HaveOccurred())
		input := fstest.MapFS{name: {Data: data}}
		_, err = LoadFontFS(input, name)
		Expect(err).NotTo(HaveOccurred())
		for i := range int(binary.BigEndian.Uint16(data[4:])) {
			record := 12 + 16*i
			if string(data[record:record+4]) == "head" {
				bad := bytes.Clone(data)
				binary.BigEndian.PutUint32(bad[record+12:], 1)
				input[name].Data = bad
				_, err = LoadFontFS(input, name)
				Expect(err).To(HaveOccurred(), "truncated head table")
			}
		}
		Expect(string(data[12:16])).To(Equal("CFF2"))
		offset := int(binary.BigEndian.Uint32(data[20:]))
		for _, pos := range []int{4, 20, 24, offset, offset + 2, offset + 3, offset + 13} {
			bad := bytes.Clone(data)
			bad[pos] = 0xff
			input[name].Data = bad
			_, err = LoadFontFS(input, name)
			Expect(err).To(HaveOccurred(), "byte %d", pos)
		}
	})

	DescribeTable("rejects malformed or unsupported font data",
		func(data []byte, message string) {
			font, err := LoadFontFS(fstest.MapFS{name: {Data: data}}, name)
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(font).To(BeZero())
		},
		Entry("empty input", []byte{}, "parse font"),
		Entry("a non-font", []byte("not a font"), "parse font"),
		Entry("a WOFF signature", []byte("wOFF\x00\x01\x00\x00\x00\x00\x00\x00"), "parse font"),
		Entry("a truncated TTF", goregular.TTF[:len(goregular.TTF)/2], "parse font"),
		Entry("an OTF without its tables", []byte("OTTO\x00\x00\x00\x00\x00\x00\x00\x00"), "parse font"),
	)

	It("rejects a collection even when it contains only one valid font", func() {
		const headerSize = 16
		data := append([]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x01\x00\x00\x00\x10"), goregular.TTF...)
		// A collection's table offsets are relative to the whole file.
		for i := range int(binary.BigEndian.Uint16(data[headerSize+4:])) {
			offset := data[headerSize+12+16*i+8:]
			binary.BigEndian.PutUint32(offset, binary.BigEndian.Uint32(offset)+headerSize)
		}
		collection, err := sfnt.ParseCollection(data)
		Expect(err).NotTo(HaveOccurred())
		Expect(collection.NumFonts()).To(Equal(1))
		_, err = collection.Font(0)
		Expect(err).NotTo(HaveOccurred())

		font, err := LoadFontFS(fstest.MapFS{name: {Data: data}}, name)
		Expect(err).To(MatchError(ContainSubstring("collection")))
		Expect(font).To(BeZero())
	})

	It("rejects invalid names and limits before opening the filesystem", func() {
		assets := &imageTestFS{}
		for _, invalid := range []string{"", ".", "../a", "a/../b", "a/./b", "/a", "a//b", "a/", "a\\b", "a:b", "a\x00b", "\xff"} {
			font, err := LoadFontFS(assets, invalid)
			Expect(err).To(MatchError(fs.ErrInvalid), "name %q", invalid)
			Expect(font).To(BeZero())
		}
		_, err := LoadFontFS(assets, name, FontLimits{MaxBytes: -1})
		Expect(err).To(MatchError(ContainSubstring("negative")))
		_, err = LoadFontFS(assets, name, FontLimits{}, FontLimits{})
		Expect(err).To(MatchError(ContainSubstring("at most one")))
		Expect(assets.opens).To(BeZero())

		for _, missing := range []fs.FS{nil, (*imageTestFS)(nil)} {
			_, err := LoadFontFS(missing, name)
			Expect(err).To(MatchError(fs.ErrInvalid))
		}
		_, err = LoadFontFS(assets, name)
		Expect(err).To(MatchError(fs.ErrNotExist))
	})

	It("stops after the configured byte limit plus one and closes the file", func() {
		assets := &imageTestFS{MapFS: fstest.MapFS{name: {Data: goregular.TTF}}}
		font, err := LoadFontFS(assets, name, FontLimits{MaxBytes: 32})
		Expect(err).To(MatchError(ContainSubstring("32-byte limit")))
		Expect(font).To(BeZero())
		Expect(assets.opens).To(Equal(1))
		Expect(assets.closes).To(Equal(1))
		Expect(assets.bytesRead).To(Equal(33))
	})

	It("defaults to a 16 MiB byte limit", func() {
		const defaultLimit = 16 << 20
		assets := &imageTestFS{MapFS: fstest.MapFS{name: {Data: make([]byte, defaultLimit+2)}}}
		font, err := LoadFontFS(assets, name)
		Expect(err).To(MatchError(ContainSubstring("16777216-byte limit")))
		Expect(font).To(BeZero())
		Expect(assets.bytesRead).To(Equal(defaultLimit + 1))
	})

	It("does not consume directories or special files", func() {
		assets := &imageTestFS{MapFS: fstest.MapFS{"pipe": {Mode: fs.ModeNamedPipe}, name: {}}}
		for _, invalid := range []string{"fonts", "pipe"} {
			_, err := LoadFontFS(assets, invalid)
			Expect(err).To(MatchError(ContainSubstring("regular file")))
		}
		Expect(assets.opens).To(Equal(2))
		Expect(assets.closes).To(Equal(2))
		Expect(assets.bytesRead).To(BeZero())
	})

	It("preserves close errors and does not overflow a large limit", func() {
		assets := &imageTestFS{MapFS: fstest.MapFS{name: {Data: goregular.TTF}}, closeErr: fs.ErrPermission}
		font, err := LoadFontFS(assets, name, FontLimits{MaxBytes: math.MaxInt64})
		Expect(err).To(MatchError(fs.ErrPermission))
		Expect(font).To(BeZero())
		Expect(assets.opens).To(Equal(1))
		Expect(assets.closes).To(Equal(1))
		Expect(assets.bytesRead).To(Equal(len(goregular.TTF)))
	})
})
