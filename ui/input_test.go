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

type textIntentElement struct {
	interactionElement
	mode  TextInputMode
	owner ID
}

func (e *textIntentElement) TextInputIntent(*EventContext) TextInputIntent {
	owner := e.owner
	if owner == "" {
		owner = e.ID()
	}
	return TextInputIntent{Owner: owner, Mode: e.mode}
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

	It("reports text intent only for the current enabled focus owner", func() {
		var router Router
		text := &textIntentElement{mode: TextInputText}
		text.id = "text"
		password := &textIntentElement{mode: TextInputPassword}
		password.id = "password"
		button := &recordingElement{id: "button"}
		for _, element := range []Element{text, password, button} {
			Expect(router.Register(element)).To(Succeed())
		}
		Expect(router.TextInput()).To(BeZero())
		Expect(router.Focus(text.id)).To(Succeed())
		Expect(router.TextInput()).To(Equal(TextInputIntent{Owner: text.id, Mode: TextInputText}))
		Expect(router.Focus(password.id)).To(Succeed())
		Expect(router.TextInput()).To(Equal(TextInputIntent{Owner: password.id, Mode: TextInputPassword}))
		password.metadata.Disabled = true
		Expect(router.TextInput()).To(BeZero())
		Expect(router.Focus(button.id)).To(Succeed())
		Expect(router.TextInput()).To(BeZero())
		Expect(router.Focus(text.id)).To(Succeed())
		router.Blur()
		Expect(text.metadata.Focus).To(BeFalse())
		Expect(router.TextInput()).To(BeZero())
		Expect(router.Focus(text.id)).To(Succeed())
		Expect(router.SetDisabled(text.id, true)).To(Succeed())
		Expect(router.SetDisabled(text.id, false)).To(Succeed())
		Expect(router.TextInput()).To(BeZero())
	})

	It("routes preedit to actual focus, not to the logical native owner", func() {
		var router Router
		parent := &recordingElement{id: "owner"}
		child := &textIntentElement{mode: TextInputText, owner: parent.id}
		child.id = "child"
		Expect(router.Register(parent)).To(Succeed())
		Expect(router.Register(child)).To(Succeed())
		Expect(router.Focus(child.id)).To(Succeed())
		Expect(router.TextInput().Owner).To(Equal(parent.id))
		Expect(router.Route(Event{Type: EventTextEditing, Target: parent.id, Text: "変"})).To(BeFalse())
		Expect(router.Route(Event{Type: EventTextEditing, Text: "変"})).To(BeTrue())
		Expect(router.Route(Event{Type: EventTextInput, Text: "変換"})).To(BeTrue())
		Expect(parent.events).To(BeEmpty())
		Expect(child.events).To(Equal([]Event{
			{Type: EventTextEditing, Target: child.id, Text: "変"},
			{Type: EventTextInput, Target: child.id, Text: "変換"},
		}))
	})

	Context("IME preedit", func() {
		var router Router
		var focused, other *recordingElement
		var preedit Event

		BeforeEach(func() {
			router = Router{}
			focused = &recordingElement{id: "input"}
			other = &recordingElement{id: "other"}
			Expect(router.Register(focused)).To(Succeed())
			Expect(router.Register(other)).To(Succeed())
			preedit = Event{Type: EventTextEditing, Text: "変換", EditStart: 1, EditLength: -1}
		})

		It("delivers preedit and cancellation intact to the focused element", func() {
			Expect(router.Focus(focused.id)).To(Succeed())
			Expect(router.Route(preedit)).To(BeTrue())
			Expect(router.Route(Event{Type: EventTextEditing, EditStart: -1, EditLength: -1})).To(BeTrue())

			preedit.Target = focused.id
			Expect(focused.events).To(Equal([]Event{
				preedit,
				{Type: EventTextEditing, Target: focused.id, EditStart: -1, EditLength: -1},
			}))
			Expect(other.events).To(BeEmpty())
		})

		It("does not deliver preedit without focus or to an unfocused target", func() {
			Expect(router.Route(preedit)).To(BeFalse())
			preedit.Target = other.id
			Expect(router.Route(preedit)).To(BeFalse())
			Expect(router.Focus(focused.id)).To(Succeed())
			Expect(router.Route(preedit)).To(BeFalse())
			Expect(focused.events).To(BeEmpty())
			Expect(other.events).To(BeEmpty())
		})

		It("suppresses preedit for a disabled element", func() {
			Expect(router.Focus(focused.id)).To(Succeed())
			Expect(router.SetDisabled(focused.id, true)).To(Succeed())
			Expect(router.Route(preedit)).To(BeFalse())
			preedit.Target = focused.id
			Expect(router.Route(preedit)).To(BeFalse())
			Expect(focused.events).To(BeEmpty())
		})

		It("also suppresses preedit if the focused element becomes disabled via metadata", func() {
			element := &interactionElement{id: "metadata"}
			Expect(router.Register(element)).To(Succeed())
			Expect(router.Focus(element.id)).To(Succeed())
			element.metadata.Disabled = true

			Expect(router.Route(preedit)).To(BeFalse())
			Expect(element.events).To(BeEmpty())
		})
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
