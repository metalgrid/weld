package presentation

import (
	"strings"
	"unsafe"

	"github.com/metalgrid/weld/internal/css"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Presentation registry storage", func() {
	It("does not retain the backing storage of key and part substrings", func() {
		const names = "slider/thumb"
		backing := names + strings.Repeat("_", 1<<16)
		key, part, _ := strings.Cut(backing[:len(names)], "/")
		widget, err := NewSubjects([]SubjectSpec{{Key: key, Type: "slider", Parts: []string{part}}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		legacy, err := New([]ClassSpec{{Class: key}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())

		for _, bindings := range []*Bindings{widget, legacy} {
			Expect(bindings.catalog.indices).To(HaveLen(1))
			for registered := range bindings.catalog.indices {
				Expect(registered.name).To(Equal(key))
				Expect(unsafe.StringData(registered.name) == unsafe.StringData(key)).To(BeFalse(), "registry key shares caller backing")
			}
		}
		parts := widget.catalog.hosts[0].parts
		Expect(parts).To(HaveLen(1))
		for registered := range parts {
			Expect(registered).To(Equal(part))
			Expect(unsafe.StringData(registered) == unsafe.StringData(part)).To(BeFalse(), "registry part shares caller backing")
		}
	})
})
