package window

import (
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type valueTarget struct {
	*testElement
	items []string
}

var _ = Describe("Tree shortcut ownership", func() {
	It("retires only scopes whose mounted widget has left", func() {
		kept := &testElement{id: "keep"}
		old := &testElement{id: "replace"}
		gone := &testElement{id: "gone"}
		value := valueTarget{&testElement{id: "value"}, []string{"a"}}
		w, err := newWindow(&fakePlatform{size: testViewport}, ui.NewRow("row", old, kept, gone, value))
		Expect(err).NotTo(HaveOccurred())
		for _, id := range []ui.ID{"keep", "replace", "gone", "value", "future"} {
			Expect(w.testFocusScope(id).Bind("F2", func() {}, false)).To(Succeed())
		}
		Expect(w.replaceRoot(ui.NewColumn("bad", kept, kept))).To(HaveOccurred())
		Expect(w.focusedCommands("replace")).NotTo(BeNil())
		Expect(w.replaceRoot(ui.NewColumn("new", kept, &testElement{id: "replace"}, value))).To(Succeed())
		Expect(w.focusedCommands("replace")).To(BeNil())
		Expect(w.focusedCommands("gone")).To(BeNil())
		Expect(w.focusedCommands("value")).To(BeNil())
		Expect(w.focusedCommands("keep")).NotTo(BeNil())
		Expect(w.focusedCommands("future")).NotTo(BeNil())
		Expect(w.replaceRoot(ui.NewColumn("new", gone, kept))).To(Succeed())
		Expect(w.focusedCommands("gone")).To(BeNil())
	})
})
