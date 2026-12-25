package presentation

import (
	"github.com/metalgrid/weld/internal/css"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Dense presentation with selected built-ins", func() {
	It("keeps typed built-ins and named parts at the correct offsets in each state", func() {
		spec := SubjectSpec{Key: "key", Type: "switch", States: []State{Checked}, Parts: []string{"label"},
			OmitDecorations: true, activeDecorations: 1<<Highlight | 1<<Mark}
		bindings, err := NewSubjects([]SubjectSpec{spec}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload(sparseSource(`
			switch::part(top) { width: 1px; }
			switch::part(highlight) { width: 2px; }
			switch::part(mark) { width: 3px; }
			switch::part(label) { width: 4px; }
			switch:checked::part(mark) { width: 5px; }
		`), nil, nil)).To(Succeed())
		frame, _ := bindings.Snapshot()
		for state, markWidth := range map[State]float32{0: 3, Checked: 5} {
			binding, ok := frame.Lookup("key", state)
			Expect(ok).To(BeTrue())
			Expect(binding.Slots(Highlight).Pixels("width", 0)).To(Equal(float32(2)))
			Expect(binding.Slots(Mark).Pixels("width", 0)).To(Equal(markWidth))
			mark, ok := binding.PartSlots("mark")
			Expect(ok).To(BeTrue())
			Expect(mark).To(Equal(binding.Slots(Mark)))
			label, ok := binding.PartSlots("label")
			Expect(ok).To(BeTrue())
			Expect(label.Pixels("width", 0)).To(Equal(float32(4)))
			_, ok = binding.PartSlots("top")
			Expect(ok).To(BeFalse())
			Expect(binding.Slots(Top)).To(BeZero())
		}
	})
})
