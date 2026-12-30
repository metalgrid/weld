package ui

// Cursor selects a native pointer role. Weld owns the native cursor.
type Cursor uint8

const (
	// CursorAuto uses the control's automatic choice.
	CursorAuto Cursor = iota
	// CursorDefault uses the default shape, normally an arrow.
	CursorDefault
	// CursorPointer indicates an actionable target.
	CursorPointer
	// CursorText indicates editable text.
	CursorText
	// CursorEWResize indicates horizontal resizing.
	CursorEWResize
	// CursorNSResize indicates vertical resizing.
	CursorNSResize
	// CursorGrab indicates an item that can be dragged.
	CursorGrab
	// CursorGrabbing indicates an active drag.
	CursorGrabbing
	// CursorNotAllowed indicates an unavailable operation.
	CursorNotAllowed
	// CursorProgress indicates background work.
	CursorProgress
)

// CursorProvider lets a control choose a native pointer shape by position.
// Weld supplies logical coordinates relative to the control. CursorAt must
// not change application state. CursorAuto leaves the default role in place.
type CursorProvider interface {
	CursorAt(local Point) Cursor
}
