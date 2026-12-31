package tray

// Config is an immutable wire snapshot without application callbacks.
type Config struct {
	ID, Title     string
	Width, Height int32
	ARGB          []byte
	Revision      uint32
	Items         []Item
}
type Item struct {
	ID        int32
	Label     string
	Separator bool
}

const (
	OpenID int32 = 1
	QuitID int32 = 2
)

type Action struct {
	Revision uint32
	ID       int32
}
