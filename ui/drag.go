package ui

import (
	"context"
	"io"

	"github.com/metalgrid/weld/internal/dragmeta"
)

// DragAction identifies the permitted operations. An offer can combine them.
type DragAction uint8

const (
	DragNone DragAction = 0
	DragCopy DragAction = 1
	DragMove DragAction = 2
)

// Built-in drop formats select the file or text decoder instead of raw MIME bytes.
const (
	DropFiles = "files"
	DropText  = "text"
)

// DragData describes one gesture. Value stays in the application.
// Files, Text and MIME explicitly offer data to other applications.
// Zero Actions defaults to copy. A destination can request a MIME writer
// more than once, even before release. Writers run outside the UI thread.
type DragData struct {
	Value   any
	Files   []string
	Text    string
	MIME    map[string]func(context.Context, io.Writer) error
	Actions DragAction
}

type offerSlot = dragmeta.Slot

// DragOffer describes the available representations without reading them.
type DragOffer struct{ offerSlot }

// DragValue returns the private Go value if its type matches T.
// A native offer from another application never supplies a Go value.
func DragValue[T any](offer DragOffer) (T, bool) {
	if m := dragmeta.Read(&offer); m != nil {
		v, ok := m.Value.(T)
		return v, ok
	}
	var zero T
	return zero, false
}

// Actions returns the operations that the source permits.
func (o DragOffer) Actions() DragAction {
	if m := dragmeta.Read(&o); m != nil {
		return DragAction(m.Actions)
	}
	return DragNone
}

// HasFiles reports whether the source offers file paths.
func (o DragOffer) HasFiles() bool { m := dragmeta.Read(&o); return m != nil && m.Files }

// HasText reports whether the source offers text.
func (o DragOffer) HasText() bool { m := dragmeta.Read(&o); return m != nil && m.Text }

// HasMIME reports whether the source offers the named MIME representation.
func (o DragOffer) HasMIME(name string) bool { m := dragmeta.Read(&o); return m != nil && m.MIME[name] }

// DropChoice selects one action and format. The zero choice rejects the drop.
// An empty format selects the private value. Other formats are DropFiles,
// DropText or an offered MIME name.
type DropChoice struct {
	Action DragAction
	Format string
}

// Drop supplies the selected representation and the target-local point.
type Drop struct {
	At     Point
	Offer  DragOffer
	Choice DropChoice
	Files  []string
	Text   string
	Bytes  []byte
}

// DragStatus describes the final outcome of a started drag.
type DragStatus uint8

const (
	DragCancelled DragStatus = iota
	DragCompleted
	DragFailed
	// DragUnconfirmed means that data left the application without confirmed completion.
	DragUnconfirmed
)

// DragResult reports completion. The application owns all model and file changes.
type DragResult struct {
	Action DragAction
	Status DragStatus
	Err    error
}
