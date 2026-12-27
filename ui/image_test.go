package ui

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"testing/fstest"

	"github.com/metalgrid/weld/internal/imageasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Image assets", func() {
	It("snapshots padded RGBA rows with a nonzero origin", func() {
		parent := image.NewRGBA(image.Rect(-5, 6, 0, 9))
		src := parent.SubImage(image.Rect(-4, 7, -2, 9)).(*image.RGBA)
		colors := []color.RGBA{{100, 50, 25, 128}, {4, 5, 6, 255}, {0, 0, 0, 0}, {7, 8, 9, 255}}
		for i, c := range colors {
			src.SetRGBA(-4+i%2, 7+i/2, c)
		}
		img, err := NewImage(src, ImageLimits{MaxDecodedBytes: 16})
		Expect(err).NotTo(HaveOccurred())
		clear(parent.Pix)

		Expect(img.Size()).To(Equal(image.Pt(2, 2)))
		root, region := imageasset.Resolve(img)
		Expect(root).NotTo(BeNil())
		Expect(region).To(Equal(image.Rect(0, 0, 2, 2)))
		Expect(root.Width).To(Equal(2))
		Expect(root.Height).To(Equal(2))
		Expect(root.RGBA).To(Equal([]byte{100, 50, 25, 128, 4, 5, 6, 255, 0, 0, 0, 0, 7, 8, 9, 255}))
		Expect(map[Image]string{img: "snapshot"}[img]).To(Equal("snapshot"))
	})

	It("identifies roots by dimensions and visible pixels, not padding or origin", func() {
		makeRoot := func(src *image.RGBA) *imageasset.Pixels {
			img, err := NewImage(src)
			Expect(err).NotTo(HaveOccurred())
			root, _ := imageasset.Resolve(img)
			return root
		}
		original := makeRoot(image.NewRGBA(image.Rect(0, 0, 2, 2)))
		padded := image.NewRGBA(image.Rect(-2, -2, 1, 0))
		padded.SetRGBA(0, -2, color.RGBA{R: 10, A: 20})
		Expect(makeRoot(padded.SubImage(image.Rect(-2, -2, 0, 0)).(*image.RGBA)).ID).To(Equal(original.ID))
		Expect(makeRoot(image.NewRGBA(image.Rect(0, 0, 4, 1))).ID).NotTo(Equal(original.ID))
		padded.SetRGBA(-2, -2, color.RGBA{G: 10, A: 20})
		Expect(makeRoot(padded.SubImage(image.Rect(-2, -2, 0, 0)).(*image.RGBA)).ID).NotTo(Equal(original.ID))
	})

	It("uses half-open relative regions and shares the original pixels across nested regions", func() {
		img, err := NewImage(image.NewRGBA(image.Rect(0, 0, 5, 4)))
		Expect(err).NotTo(HaveOccurred())
		root, _ := imageasset.Resolve(img)
		part, err := img.Region(image.Rect(1, 1, 5, 3))
		Expect(err).NotTo(HaveOccurred())
		Expect(part.Size()).To(Equal(image.Pt(4, 2)))
		one, err := part.Region(image.Rect(3, 1, 4, 2))
		Expect(err).NotTo(HaveOccurred())
		Expect(one.Size()).To(Equal(image.Pt(1, 1)))
		pixels, region := imageasset.Resolve(one)
		Expect(pixels).To(BeIdenticalTo(root))
		Expect(region).To(Equal(image.Rect(4, 2, 5, 3)))
		same, err := one.Region(image.Rect(0, 0, 1, 1))
		Expect(err).NotTo(HaveOccurred())
		Expect(same == one).To(BeTrue())

		for _, rect := range []image.Rectangle{
			image.Rect(0, 0, 0, 1), image.Rect(-1, 0, 1, 1), image.Rect(0, 0, 5, 2),
			{Min: image.Pt(0, 1), Max: image.Pt(1, 0)},
			{Min: image.Pt(math.MinInt, 0), Max: image.Pt(math.MaxInt, 1)},
		} {
			invalid, err := part.Region(rect)
			Expect(err).To(MatchError(ContainSubstring("region")))
			Expect(invalid == (Image{})).To(BeTrue())
		}
	})

	It("reports an invalid zero value without a pixel root", func() {
		var invalid Image
		Expect(invalid.Size()).To(BeZero())
		root, region := imageasset.Resolve(invalid)
		Expect(root).To(BeNil())
		Expect(region).To(BeZero())
		_, err := invalid.Region(image.Rect(0, 0, 1, 1))
		Expect(err).To(MatchError(ContainSubstring("invalid image")))
	})

	DescribeTable("rejects malformed or oversized RGBA before copying",
		func(src *image.RGBA, limit int64, message string) {
			img, err := NewImage(src, ImageLimits{MaxDecodedBytes: limit})
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(img == (Image{})).To(BeTrue())
		},
		Entry("nil", nil, int64(0), "nil RGBA"),
		Entry("empty", &image.RGBA{}, int64(0), "dimensions"),
		Entry("inverted", &image.RGBA{Rect: image.Rectangle{Min: image.Pt(2, 0), Max: image.Pt(1, 1)}}, int64(0), "dimensions"),
		Entry("coordinate subtraction overflow", &image.RGBA{Rect: image.Rect(math.MinInt, 0, math.MaxInt, 1)}, int64(0), "dimensions"),
		Entry("decoded footprint overflow", &image.RGBA{Rect: image.Rect(0, 0, math.MaxInt/4, 3)}, int64(math.MaxInt64), "decoded byte"),
		Entry("decoded byte limit", image.NewRGBA(image.Rect(0, 0, 2, 2)), int64(15), "decoded byte"),
		Entry("default decoded byte limit", &image.RGBA{Rect: image.Rect(0, 0, 1, 64<<20/4+1)}, int64(0), "decoded byte"),
		Entry("short stride", &image.RGBA{Rect: image.Rect(0, 0, 2, 2), Stride: 7}, int64(0), "stride"),
		Entry("negative stride", &image.RGBA{Rect: image.Rect(0, 0, 1, 2), Stride: -1}, int64(0), "stride"),
		Entry("row offset overflow", &image.RGBA{Rect: image.Rect(0, 0, 1, 3), Stride: math.MaxInt, Pix: []byte{0, 0, 0, 0}}, int64(0), "pixel buffer"),
		Entry("truncated last row", &image.RGBA{Rect: image.Rect(0, 0, 1, 2), Stride: 6, Pix: make([]byte, 9)}, int64(0), "pixel buffer"),
		Entry("non-premultiplied channel", &image.RGBA{Rect: image.Rect(0, 0, 1, 1), Stride: 4, Pix: []byte{9, 1, 1, 8}}, int64(0), "premultiplied"),
	)

	It("allows a thin image above typical texture dimensions and stride padding with no final padding", func() {
		const width = 32_769
		img, err := NewImage(image.NewRGBA(image.Rect(0, 0, width, 1)))
		Expect(err).NotTo(HaveOccurred())
		Expect(img.Size()).To(Equal(image.Pt(width, 1)))
		img, err = NewImage(&image.RGBA{Rect: image.Rect(0, 0, 1, 2), Stride: 5, Pix: make([]byte, 9)})
		Expect(err).NotTo(HaveOccurred())
		Expect(img.Size()).To(Equal(image.Pt(1, 2)))
	})

	It("rejects extra or negative limits for either constructor", func() {
		for _, limits := range [][]ImageLimits{{{}, {}}, {{MaxEncodedBytes: -1}}, {{MaxDecodedBytes: -1}}} {
			img, err := NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)), limits...)
			Expect(err).To(MatchError(ContainSubstring("limit")))
			Expect(img == (Image{})).To(BeTrue())
			img, err = LoadImageFS(fstest.MapFS{}, "asset", limits...)
			Expect(err).To(MatchError(ContainSubstring("limit")))
			Expect(img == (Image{})).To(BeTrue())
		}
	})

	It("decodes PNG and lossless WebP to the same premultiplied pixels and identity", func() {
		src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
		src.SetNRGBA(0, 0, color.NRGBA{200, 100, 50, 128})
		src.SetNRGBA(1, 0, color.NRGBA{40, 90, 120, 255})
		// A two-pixel lossless WebP encoded from the same NRGBA samples.
		webpData, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4TBcAAAAvAQAAEA9wMvuDIV/G6H+AoYUKRPQ/AAA=")
		Expect(err).NotTo(HaveOccurred())
		assets := fstest.MapFS{
			"assets/one.dat": {Data: encodeImageTestPNG(src)},
			"assets/two.dat": {Data: webpData},
		}
		load := func(name string) *imageasset.Pixels {
			img, err := LoadImageFS(assets, name, ImageLimits{MaxEncodedBytes: int64(len(assets[name].Data)), MaxDecodedBytes: 8})
			Expect(err).NotTo(HaveOccurred())
			root, _ := imageasset.Resolve(img)
			Expect(root.RGBA).To(Equal([]byte{100, 50, 25, 128, 40, 90, 120, 255}))
			return root
		}
		Expect(load("assets/one.dat").ID).To(Equal(load("assets/two.dat").ID))
	})

	It("decodes extended lossy WebP with alpha", func() {
		// The same samples encoded as VP8X + ALPH + VP8, preserving alpha.
		data, err := base64.StdEncoding.DecodeString("UklGRk4AAABXRUJQVlA4WAoAAAAQAAAAAQAAAAAAQUxQSAMAAAAAgP8AVlA4ICQAAADQAQCdASoCAAEAAUAmJZwCdAEO94EngAD+8bXWb0/kyssKAAA=")
		Expect(err).NotTo(HaveOccurred())
		img, err := LoadImageFS(fstest.MapFS{"asset": {Data: data}}, "asset")
		Expect(err).NotTo(HaveOccurred())
		root, _ := imageasset.Resolve(img)
		Expect(root.RGBA[3]).To(Equal(uint8(128)))
		Expect(root.RGBA[7]).To(Equal(uint8(255)))
		_, err = LoadImageFS(fstest.MapFS{"asset": {Data: data}}, "asset", ImageLimits{MaxDecodedBytes: 7})
		Expect(err).To(MatchError(ContainSubstring("decoded byte")))
	})

	It("rejects invalid names before opening anything and preserves filesystem errors", func() {
		assets := &imageTestFS{}
		for _, name := range []string{"", ".", "../a", "a/../b", "a/./b", "/a", "a//b", "a/", "a\\b", "a:b", "a\x00b", "\xff"} {
			_, err := LoadImageFS(assets, name)
			Expect(errors.Is(err, fs.ErrInvalid)).To(BeTrue(), "name %q: %v", name, err)
		}
		Expect(assets.opens).To(BeZero())
		_, err := LoadImageFS(assets, "missing")
		Expect(errors.Is(err, fs.ErrNotExist)).To(BeTrue())
		for _, invalid := range []fs.FS{nil, (*imageTestFS)(nil)} {
			_, err := LoadImageFS(invalid, "asset")
			Expect(errors.Is(err, fs.ErrInvalid)).To(BeTrue())
		}
	})

	It("opens and closes once and consumes at most the encoded limit plus one byte", func() {
		file := encodeImageTestPNG(image.NewRGBA(image.Rect(0, 0, 1, 1)))
		assets := &imageTestFS{MapFS: fstest.MapFS{"asset": {Data: file}}}
		_, err := LoadImageFS(assets, "asset", ImageLimits{MaxEncodedBytes: 12})
		Expect(err).To(MatchError(ContainSubstring("encoded byte")))
		Expect(assets.opens).To(Equal(1))
		Expect(assets.closes).To(Equal(1))
		Expect(assets.bytesRead).To(Equal(13))

		assets = &imageTestFS{MapFS: assets.MapFS, closeErr: fs.ErrPermission}
		img, err := LoadImageFS(assets, "asset", ImageLimits{MaxEncodedBytes: math.MaxInt64})
		Expect(errors.Is(err, fs.ErrPermission)).To(BeTrue())
		Expect(img == (Image{})).To(BeTrue())
		Expect(assets.opens).To(Equal(1))
		Expect(assets.closes).To(Equal(1))
		Expect(assets.bytesRead).To(Equal(len(file)))
	})

	It("does not consume directories or special files", func() {
		assets := &imageTestFS{MapFS: fstest.MapFS{"pipe": {Mode: fs.ModeNamedPipe}, "dir/asset": {}}}
		for _, name := range []string{"dir", "pipe"} {
			_, err := LoadImageFS(assets, name)
			Expect(err).To(MatchError(ContainSubstring("regular file")))
		}
		Expect(assets.opens).To(Equal(2))
		Expect(assets.closes).To(Equal(2))
		Expect(assets.bytesRead).To(BeZero())
	})

	It("rejects unsupported codecs and corrupt images, and checks decoded size before the pixel payload", func() {
		file := encodeImageTestPNG(image.NewRGBA(image.Rect(0, 0, 1, 1)))
		large := bytes.Clone(file[:33]) // Signature and complete IHDR, but no pixel data.
		binary.BigEndian.PutUint32(large[16:20], 8_192)
		binary.BigEndian.PutUint32(large[20:24], 4_096)
		binary.BigEndian.PutUint32(large[29:33], crc32.ChecksumIEEE(large[12:29]))
		for _, entry := range []struct {
			data []byte
			want string
		}{
			{[]byte("GIF89a"), "unsupported"},
			{file[:20], "PNG"},
			{file[:len(file)-8], "PNG"},
			{[]byte("RIFF\x08\x00\x00\x00WEBPVP8L"), "WebP"},
			{[]byte("RIFF\x0c\x00\x00\x00WEBPVP8 \xff\xff\xff\x7f"), "WebP container"},
			{large, "decoded byte"},
		} {
			img, err := LoadImageFS(fstest.MapFS{"asset.png": {Data: entry.data}}, "asset.png")
			Expect(err).To(MatchError(ContainSubstring(entry.want)))
			Expect(img == (Image{})).To(BeTrue())
		}
	})
})

func encodeImageTestPNG(src image.Image) []byte {
	var encoded bytes.Buffer
	Expect(png.Encode(&encoded, src)).To(Succeed())
	return encoded.Bytes()
}

type imageTestFS struct {
	fstest.MapFS
	opens, closes, bytesRead int
	closeErr                 error
}

func (f *imageTestFS) Open(name string) (fs.File, error) {
	f.opens++
	file, err := f.MapFS.Open(name)
	if err != nil {
		return nil, err
	}
	return &imageTestFile{File: file, owner: f}, nil
}

type imageTestFile struct {
	fs.File
	owner *imageTestFS
}

func (f *imageTestFile) Read(dst []byte) (int, error) {
	n, err := f.File.Read(dst)
	f.owner.bytesRead += n
	return n, err
}

func (f *imageTestFile) Close() error {
	f.owner.closes++
	return errors.Join(f.File.Close(), f.owner.closeErr)
}
