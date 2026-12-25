package ui

// StyleMetadata describes the type and classes available to style selectors.
type StyleMetadata struct {
	Type    string
	Classes []string
}

// StyleMetadataProvider optionally exposes selector metadata for an element.
type StyleMetadataProvider interface {
	StyleMetadata() StyleMetadata
}
