package drag

import "github.com/metalgrid/weld/ui"

// Native keeps platform drag operations on the session's UI thread.
type Native interface {
	StartDrag(data ui.DragData) uint64
	ChooseDrag(id uint64, choice ui.DropChoice)
	FinishDrag(id uint64, committed bool)
	CancelDrag(id uint64)
}

type Phase uint8

const (
	Enter Phase = iota + 1
	Motion
	Leave
	Release
	Cancel
)

// Event refers to a native drag, never to an application widget.
type Event struct {
	ID    uint64
	Phase Phase
	At    ui.Point
}
