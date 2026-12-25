package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type recordingElement struct {
	id     ID
	events []Event
}

func (e *recordingElement) ID() ID {
	return e.id
}

func (e *recordingElement) Layout(*LayoutContext, Constraints) (Size, error) {
	return Size{}, nil
}

func (e *recordingElement) Paint(*PaintContext) {}

func (e *recordingElement) HandleEvent(_ *EventContext, event Event) bool {
	e.events = append(e.events, event)
	return true
}

type interactionElement struct {
	recordingElement
	metadata StateMetadata
}

func (e *interactionElement) StateMetadata() StateMetadata {
	return e.metadata
}

func (e *interactionElement) SetStateMetadata(metadata StateMetadata) {
	e.metadata = metadata
}

var _ = Describe("Router", func() {
	It("rejects duplicate element IDs", func() {
		router := Router{}
		first := &recordingElement{id: ID("button")}
		second := &recordingElement{id: ID("button")}
		Expect(router.Register(first)).To(Succeed())
		Expect(router.Register(second)).To(MatchError(ContainSubstring("duplicate element ID")))
	})

	It("routes an event to its target", func() {
		router := Router{}
		element := &recordingElement{id: ID("button")}
		Expect(router.Register(element)).To(Succeed())

		handled, err := router.Route(Event{Type: EventPointerDown, Target: element.id})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(element.events).To(HaveLen(1))
	})

	It("routes to the focused element when the target is empty", func() {
		router := Router{}
		element := &recordingElement{id: ID("input")}
		Expect(router.Register(element)).To(Succeed())
		Expect(router.Focus(element.id)).To(Succeed())

		handled, err := router.Route(Event{Type: EventKeyDown, Key: Key("a")})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(element.events).To(HaveLen(1))
		Expect(element.events[0].Target).To(Equal(element.id))
	})

	It("rejects an unknown event target", func() {
		router := Router{}
		handled, err := router.Route(Event{Type: EventPointerDown, Target: ID("missing")})
		Expect(err).To(MatchError(ContainSubstring("unknown event target")))
		Expect(handled).To(BeFalse())
	})
})

var _ = Describe("EventContext", func() {
	It("updates pointer interaction metadata without a router", func() {
		element := &interactionElement{}
		context := &EventContext{}
		context.updateElementInteraction(element, Event{Type: EventPointerDown})
		Expect(element.metadata.Hover).To(BeTrue())
		Expect(element.metadata.Active).To(BeTrue())

		context.updateElementInteraction(element, Event{Type: EventPointerUp})
		Expect(element.metadata.Hover).To(BeTrue())
		Expect(element.metadata.Active).To(BeFalse())
	})
})
