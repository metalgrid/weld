package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type stateMetadataTestElement struct {
	id       ID
	metadata StateMetadata
}

func (e *stateMetadataTestElement) ID() ID { return e.id }
func (e *stateMetadataTestElement) Layout(*LayoutContext, Constraints) (Size, error) {
	return Size{}, nil
}
func (e *stateMetadataTestElement) Paint(*PaintContext)                     {}
func (e *stateMetadataTestElement) HandleEvent(*EventContext, Event) bool   { return true }
func (e *stateMetadataTestElement) StateMetadata() StateMetadata            { return e.metadata }
func (e *stateMetadataTestElement) SetStateMetadata(metadata StateMetadata) { e.metadata = metadata }

var _ = Describe("State metadata", func() {
	It("exposes and updates optional interaction state", func() {
		element := &stateMetadataTestElement{id: ID("button")}
		var provider StateMetadataProvider = element
		var setter StateMetadataSetter = element
		Expect(provider.StateMetadata()).To(Equal(StateMetadata{}))

		setter.SetStateMetadata(StateMetadata{Hover: true, Disabled: true})
		Expect(provider.StateMetadata()).To(Equal(StateMetadata{Hover: true, Disabled: true}))
	})
})
