package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Typography controls", func() {
	ginkgo.It("changes font and size selections", func() {
		state := NewSelectionState()
		var font string
		picker := NewFontPicker(ui.ID("font"), []string{"a.ttf", "b.ttf"}, state, DefaultStyle(), func(value string) { font = value })
		router := ui.Router{}
		Expect(router.Register(picker)).To(Succeed())
		_, err := picker.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).NotTo(HaveOccurred())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(font).To(Equal("a.ttf"))

		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(font).To(Equal("b.ttf"))

		sizeState := NewSelectionState()
		var size float32
		sizePicker := NewFontSizePicker(ui.ID("size"), []float32{12, 16}, sizeState, DefaultStyle(), func(value float32) { size = value })
		Expect(router.Register(sizePicker)).To(Succeed())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: sizePicker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(size).To(Equal(float32(12)))
	})
})
