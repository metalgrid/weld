package widget

import (
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/metalgrid/weld/ui"
)

var _ = ginkgo.Describe("Overlay retained state", func() {
	var (
		base, first, second ui.Element
		layers              []Overlay
	)

	ginkgo.BeforeEach(func() {
		base = NewLabel("base", "Base", Style{})
		first = NewLabel("first-content", "First", Style{})
		second = NewLabel("second-content", "Second", Style{})
		layers = []Overlay{{ID: "first", Content: first}, {ID: "second", Content: second}}
	})

	ginkgo.It("keeps declared children in order and exposes only the active input subtree", func() {
		host := NewOverlayHost("host", base, layers...)
		Expect(host.ID()).To(Equal(ui.ID("host")))
		layers[0].Content = second

		expectChildren := func(visibility ...bool) {
			ginkgo.GinkgoHelper()
			var children []ui.Element
			var visible []bool
			host.InputChildren(func(child ui.Element, active bool) bool {
				children = append(children, child)
				visible = append(visible, active)
				return true
			})
			Expect(children).To(Equal([]ui.Element{base, first, second}))
			Expect(visible).To(Equal(visibility))
		}

		expectChildren(true, false, false)
		upper, err := host.Show("second")
		Expect(err).NotTo(HaveOccurred())
		expectChildren(false, false, true)
		lower, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		expectChildren(false, true, false)
		Expect(upper.Open()).To(BeTrue())
		Expect(upper.Close()).To(BeFalse())
		Expect(lower.Close()).To(BeTrue())
		expectChildren(false, false, true)
		Expect(upper.Close()).To(BeTrue())
		expectChildren(true, false, false)

		count := 0
		host.InputChildren(func(ui.Element, bool) bool {
			count++
			return false
		})
		Expect(count).To(Equal(1))
	})

	ginkgo.It("rejects unknown, ambiguous, missing-content and already open layers", func() {
		layers = append(layers, Overlay{ID: "second", Content: base}, Overlay{ID: "empty"})
		host := NewOverlayHost("host", base, layers...)
		for id, message := range map[ui.ID]string{
			"missing": "unknown overlay", "second": "duplicate overlay", "empty": "has no content",
		} {
			handle, err := host.Show(id)
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(handle).To(BeNil())
		}
		handle, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		duplicate, err := host.ShowAt("first", ui.Point{})
		Expect(err).To(MatchError(ContainSubstring("already open")))
		Expect(duplicate).To(BeNil())
		Expect(handle.Open()).To(BeTrue())
	})

	ginkgo.It("retains point placement even at the origin and uses a fresh identity on reopen", func() {
		anchor := NewAnchor("anchor", base)
		Expect(anchor.ID()).To(Equal(ui.ID("anchor")))
		layers[0].Anchor = anchor
		host := NewOverlayHost("host", base, layers...)
		handle, err := host.ShowAt("first", ui.Point{})
		Expect(err).NotTo(HaveOccurred())
		Expect(host.top().point).To(HaveValue(Equal(ui.Point{})))
		copyOfHandle := *handle
		Expect(copyOfHandle.Close()).To(BeTrue())
		Expect(handle.Open()).To(BeFalse())

		replacement, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		Expect(host.top().point).To(BeNil())
		Expect(handle.Close()).To(BeFalse())
		Expect(replacement.Open()).To(BeTrue())

		var nilHandle *OverlayHandle
		Expect(nilHandle.Close()).To(BeFalse())
		Expect(nilHandle.Open()).To(BeFalse())
		Expect((&OverlayHandle{}).Close()).To(BeFalse())
		Expect((&OverlayHandle{}).Open()).To(BeFalse())
	})

	ginkgo.It("honors a veto for user dismissal but not for explicit closure", func() {
		guardCalls, dismissals := 0, 0
		layers[0].CanDismiss = func() bool { guardCalls++; return false }
		layers[0].OnDismiss = func() { dismissals++ }
		host := NewOverlayHost("host", base, layers...)
		handle, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		Expect(host.dismiss(host.top())).To(BeFalse())
		Expect(handle.Open()).To(BeTrue())
		Expect(dismissals).To(BeZero())
		Expect(handle.Close()).To(BeTrue())
		Expect(handle.Close()).To(BeFalse())
		Expect(guardCalls).To(Equal(1))
		Expect(dismissals).To(Equal(1))
	})

	ginkgo.It("does not run a recursive guard or apply an old guard result to a replacement", func() {
		var host *OverlayHost
		var replacement *OverlayHandle
		dismissals := 0
		layers[0].CanDismiss = func() bool {
			entry := host.top()
			Expect(host.dismiss(entry)).To(BeFalse())
			Expect(host.closeEntry(entry)).To(BeTrue())
			var err error
			replacement, err = host.Show("first")
			Expect(err).NotTo(HaveOccurred())
			return true
		}
		layers[0].OnDismiss = func() { dismissals++ }
		host = NewOverlayHost("host", base, layers...)
		original, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		Expect(host.dismiss(host.top())).To(BeFalse())
		Expect(original.Open()).To(BeFalse())
		Expect(replacement.Open()).To(BeTrue())
		Expect(dismissals).To(Equal(1))
	})

	ginkgo.It("does not close a layer covered while its guard runs", func() {
		var host *OverlayHost
		layers[0].CanDismiss = func() bool {
			_, err := host.Show("second")
			Expect(err).NotTo(HaveOccurred())
			return true
		}
		host = NewOverlayHost("host", base, layers...)
		original, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		Expect(host.dismiss(host.top())).To(BeFalse())
		Expect(original.Open()).To(BeTrue())
		Expect(original.Close()).To(BeFalse())
	})

	ginkgo.It("commits closure and publishes its transition before invoking OnDismiss", func() {
		var host *OverlayHost
		var original, reopened *OverlayHandle
		var changes []overlayStackChange
		layers[0].CanDismiss = func() bool { return true }
		layers[0].OnDismiss = func() {
			Expect(original.Open()).To(BeFalse())
			Expect(host.top()).To(BeNil())
			Expect(changes).To(HaveLen(2))
			Expect(changes[1].previousTop).To(BeIdenticalTo(original.entry))
			Expect(changes[1].currentTop).To(BeNil())
			var err error
			reopened, err = host.Show("first")
			Expect(err).NotTo(HaveOccurred())
		}
		host = NewOverlayHost("host", base, layers...)
		host.stackChanged = func(change overlayStackChange) { changes = append(changes, change) }
		var err error
		original, err = host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		Expect(host.dismiss(host.top())).To(BeTrue())
		Expect(reopened.Open()).To(BeTrue())
		Expect(changes).To(HaveLen(3))
	})

	ginkgo.It("cleans up an unavailable covered layer without running its guard", func() {
		dismissals := 0
		layers[0].CanDismiss = func() bool { ginkgo.Fail("cleanup must bypass CanDismiss"); return false }
		layers[0].OnDismiss = func() { dismissals++ }
		host := NewOverlayHost("host", base, layers...)
		covered, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		active, err := host.Show("second")
		Expect(err).NotTo(HaveOccurred())
		var change overlayStackChange
		host.stackChanged = func(c overlayStackChange) { change = c }
		Expect(host.closeEntry(covered.entry)).To(BeTrue())
		Expect(host.closeEntry(covered.entry)).To(BeFalse())
		Expect(covered.Open()).To(BeFalse())
		Expect(active.Open()).To(BeTrue())
		Expect(change.previousTop).To(BeIdenticalTo(active.entry))
		Expect(change.currentTop).To(BeIdenticalTo(active.entry))
		Expect(change.closed).To(BeIdenticalTo(covered.entry))
		Expect(dismissals).To(Equal(1))
	})

	ginkgo.It("silently retires every handle without preventing reuse of the host", func() {
		for i := range layers {
			layers[i].OnDismiss = func() { ginkgo.Fail("retirement must not call OnDismiss") }
		}
		host := NewOverlayHost("host", base, layers...)
		one, err := host.Show("first")
		Expect(err).NotTo(HaveOccurred())
		two, err := host.Show("second")
		Expect(err).NotTo(HaveOccurred())
		host.retireOverlays()
		host.retireOverlays()
		Expect(host.top()).To(BeNil())
		Expect(one.Open()).To(BeFalse())
		Expect(two.Close()).To(BeFalse())
		reopened, err := host.Show("second")
		Expect(err).NotTo(HaveOccurred())
		Expect(reopened.Open()).To(BeTrue())
		Expect(two.Close()).To(BeFalse())
	})
})
