package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type routingStateElement struct {
	recordingElement
	metadata StateMetadata
}

func (e *routingStateElement) StateMetadata() StateMetadata            { return e.metadata }
func (e *routingStateElement) SetStateMetadata(metadata StateMetadata) { e.metadata = metadata }

var _ = Describe("Router interaction state", func() {
	It("tracks hover, focus, and active transitions", func() {
		router := Router{}
		first := &routingStateElement{id: ID("first")}
		second := &routingStateElement{id: ID("second")}
		Expect(router.Register(first)).To(Succeed())
		Expect(router.Register(second)).To(Succeed())

		_, err := router.Route(Event{Type: EventPointerMove, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Hover).To(BeTrue())
		_, err = router.Route(Event{Type: EventPointerDown, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Active).To(BeTrue())
		_, err = router.Route(Event{Type: EventPointerUp, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Active).To(BeFalse())

		Expect(router.Focus(first.id)).To(Succeed())
		Expect(first.metadata.Focus).To(BeTrue())
		Expect(router.Focus(second.id)).To(Succeed())
		Expect(first.metadata.Focus).To(BeFalse())
		Expect(second.metadata.Focus).To(BeTrue())

		_, err = router.Route(Event{Type: EventPointerMove, Target: second.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Hover).To(BeFalse())
		Expect(second.metadata.Hover).To(BeTrue())
	})

	It("suppresses events while an element is disabled", func() {
		router := Router{}
		element := &routingStateElement{id: ID("button")}
		Expect(router.Register(element)).To(Succeed())
		Expect(router.SetDisabled(element.id, true)).To(Succeed())
		Expect(element.metadata.Disabled).To(BeTrue())

		handled, err := router.Route(Event{Type: EventPointerDown, Target: element.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeFalse())
		Expect(element.events).To(BeEmpty())

		Expect(router.SetDisabled(element.id, false)).To(Succeed())
		handled, err = router.Route(Event{Type: EventPointerDown, Target: element.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(element.events).To(HaveLen(1))
	})

	It("clears focus metadata and rejects disabled focus targets", func() {
		router := Router{}
		element := &routingStateElement{id: ID("button")}
		Expect(router.Register(element)).To(Succeed())
		Expect(router.Focus(element.id)).To(Succeed())
		Expect(router.SetDisabled(element.id, true)).To(Succeed())
		Expect(router.Focused()).To(BeEmpty())
		Expect(element.metadata.Focus).To(BeFalse())
		Expect(router.Focus(element.id)).To(MatchError(ContainSubstring("cannot focus disabled element")))
	})

	It("clears pointer state when events are suppressed or unrouted", func() {
		router := Router{}
		first := &routingStateElement{id: ID("first")}
		second := &routingStateElement{id: ID("second")}
		Expect(router.Register(first)).To(Succeed())
		Expect(router.Register(second)).To(Succeed())
		_, err := router.Route(Event{Type: EventPointerDown, Target: first.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(router.SetDisabled(second.id, true)).To(Succeed())
		_, err = router.Route(Event{Type: EventPointerMove, Target: second.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Hover).To(BeFalse())
		_, err = router.Route(Event{Type: EventPointerUp})
		Expect(err).NotTo(HaveOccurred())
		Expect(first.metadata.Active).To(BeFalse())
		Expect(second.events).To(BeEmpty())
	})

	It("clears direct pointer state before suppressing a disabled element", func() {
		element := &routingStateElement{id: ID("button"), metadata: StateMetadata{Active: true, Disabled: true}}
		context := &EventContext{}
		handled := context.handleEvent(element, Event{Type: EventPointerUp, Target: element.id})
		Expect(handled).To(BeFalse())
		Expect(element.metadata.Active).To(BeFalse())
		Expect(element.events).To(BeEmpty())
	})
})
