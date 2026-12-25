package window

import (
	"testing"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Accessibility visibility in the input tree", func() {
	It("visits disabled branches only for accessibility and leaves input eligibility alone", func() {
		leaf := &testElement{id: "leaf"}
		branch := &inputParent{testElement: &testElement{id: "branch"}, children: []ui.Element{leaf}}
		root := ui.NewColumn("root", branch, &testElement{id: "sibling"})
		w, err := newWindow(&fakePlatform{size: testViewport}, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.targetEligible(leaf.ID())).To(BeTrue())

		branch.state.Disabled = true
		visits := branch.visits
		Expect(testing.AllocsPerRun(100, func() { w.input.refreshNodes(&w.router, true) })).To(BeZero())
		Expect(branch.visits - visits).To(Equal(101)) // Includes one warmup run.
		Expect(w.targetEligible(leaf.ID())).To(BeTrue(), "observing accessibility does not update the input filter")
		child := w.input.nodes[w.input.ids[leaf.ID()]]
		Expect(child.visible).To(BeTrue())
		Expect(child.disabled).To(BeTrue())
		sibling := w.input.nodes[w.input.ids["sibling"]]
		Expect(sibling.visible).To(BeTrue())
		Expect(sibling.disabled).To(BeFalse())

		visits = branch.visits
		Expect(w.reconcileInput()).To(Succeed())
		Expect(branch.visits).To(Equal(visits))
		Expect(w.targetEligible(leaf.ID())).To(BeFalse())
	})
})
