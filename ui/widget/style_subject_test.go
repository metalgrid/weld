package widget

import (
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Style frame registration", func() {
	ginkgo.It("checks name limits before scanning invalid oversized input", func() {
		huge := strings.Repeat(" ", 4097)
		for _, s := range []StyleSubject{{Key: huge, Type: "a"}, {Key: "b", Type: huge}, {Key: "c", Type: "a", ID: huge + "\x00"}} {
			_, err := s.spec()
			Expect(err).To(MatchError(ContainSubstring("4096 bytes")))
		}
	})

	ginkgo.It("shares the host budget between widgets and custom subjects without expanding unused parts", func() {
		subjects := make([]StyleSubject, 4095)
		for i := range subjects {
			key := strconv.Itoa(i)
			subjects[i] = StyleSubject{Key: key, ID: "face-" + key, Type: "avatar", States: styleFlags, Parts: []string{"ring", "badge"}}
		}
		opts := ThemeOptions{Subjects: subjects}
		files := fstest.MapFS{"base": {Data: []byte("avatar:selected::part(ring){border-width:2px;}")}, "light": {}, "dark": {}}
		label := NewLabel("caption", "Test", DefaultStyle())
		theme, err := opts.LoadThemeFS(files, "base", "light", "dark", label)
		Expect(err).NotTo(HaveOccurred())
		ring, ok := theme.Styles().Part("4094", "ring", styleFlags)
		Expect(ok).To(BeTrue())
		width, ok := ring.BorderWidth()
		Expect(ok).To(BeTrue())
		Expect(width).To(Equal(float32(2)))
		_, err = opts.LoadThemeFS(files, "base", "light", "dark", label, NewLabel("extra", "Test", DefaultStyle()))
		Expect(err).To(MatchError(ContainSubstring("4096")))
		_, err = theme.HostStyle(label)
		Expect(err).NotTo(HaveOccurred())
	})

	ginkgo.It("isolates custom keys from private attachment keys without steady lookup allocations", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		options := ThemeOptions{Subjects: []StyleSubject{{Key: "0", Type: "clock", States: StyleSelected | StyleChecked | StyleDisabled, Parts: []string{"hand", "unused"}}}}
		files := fstest.MapFS{"base": {Data: []byte("button {color:#000;} clock:selected:checked:disabled::part(hand) {color:#123;}")}, "light": {}, "dark": {}}
		theme, err := options.LoadThemeFS(files, "base", "light", "dark", button)
		Expect(err).NotTo(HaveOccurred())
		var ink ui.Color
		var ok bool
		allocs := testing.AllocsPerRun(100, func() {
			frame := theme.Styles()
			hand, _ := frame.Part("0", "hand", StyleSelected|StyleChecked|StyleDisabled)
			ink, ok = hand.Foreground()
		})
		Expect(ok).To(BeTrue())
		Expect(ink).To(Equal(ui.Color{R: 17, G: 34, B: 51, A: 255}))
		Expect(allocs).To(BeZero())
		_, ok = theme.Styles().Lookup("\x000", 0)
		Expect(ok).To(BeFalse())
		_, ok = theme.Styles().Part("0", "unused", 0)
		Expect(ok).To(BeTrue())
	})
})
