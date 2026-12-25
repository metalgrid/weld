package ui

// StateMetadata describes the interaction states used by style selectors.
type StateMetadata struct {
	Hover    bool
	Focus    bool
	Active   bool
	Disabled bool
}

// StateMetadataProvider optionally exposes interaction state for style resolution.
type StateMetadataProvider interface {
	StateMetadata() StateMetadata
}

// StateMetadataSetter optionally accepts interaction state updates from a Router.
type StateMetadataSetter interface {
	SetStateMetadata(StateMetadata)
}
