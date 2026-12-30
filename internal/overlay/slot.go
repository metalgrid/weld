// Package overlay connects a retained host to its window without exposing
// runtime controls on the widget.
package overlay

// Scope belongs to one opening. The base has its own persistent scope.
type Scope struct {
	Initial, Saved string
}

// Slot provides the private hooks for a root overlay host.
type Slot struct {
	invalidate func()
	current    *Scope
	revision   uint64
	dismiss    func()
	retire     func()
	missing    func() bool
	context    func(float32, float32, bool, func(string) int) bool
}

func (s *Slot) overlaySlot() *Slot { return s }

func Of(root any) *Slot {
	if host, ok := root.(interface{ overlaySlot() *Slot }); ok {
		return host.overlaySlot()
	}
	return nil
}

func Bind(s *Slot, dismiss, retire func(), missing func() bool) {
	s.dismiss, s.retire, s.missing = dismiss, retire, missing
}

// BindContext connects context gestures only for hosts with opted-in anchors.
func BindContext(s *Slot, open func(float32, float32, bool, func(string) int) bool) { s.context = open }
func HasContext(s *Slot) bool                                                       { return s != nil && s.context != nil }
func OpenContext(s *Slot, x, y float32, pointer bool, rank func(string) int) bool {
	return s.context(x, y, pointer, rank)
}

func Mounted(s *Slot) bool { return s != nil && s.invalidate != nil }

func Mount(s *Slot, invalidate func()) {
	if s != nil {
		s.invalidate = invalidate
	}
}

func Change(s *Slot, top *Scope) {
	s.current = top
	s.revision++
	if s.invalidate != nil {
		s.invalidate()
	}
}

func Current(s *Slot) *Scope {
	if s == nil {
		return nil
	}
	return s.current
}

func Revision(s *Slot) uint64 {
	if s == nil {
		return 0
	}
	return s.revision
}

func Dismiss(s *Slot) { s.dismiss() }
func Retire(s *Slot) {
	if s != nil {
		s.invalidate = nil
		s.retire()
		s.current = nil
	}
}
func RetireMissing(s *Slot) bool { return Current(s) != nil && s.missing() }
