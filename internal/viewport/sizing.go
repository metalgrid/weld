package viewport

// Sizing marks a provisional document layout. Copy it to child contexts.
type Sizing struct{ probe bool }

func (s *Sizing) sizing() *Sizing { return s }

type layout interface{ sizing() *Sizing }

func Probe(c layout)        { c.sizing().probe = true }
func Probing(c layout) bool { return c.sizing().probe }
