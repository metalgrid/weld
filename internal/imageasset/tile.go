package imageasset

// Tile keeps the shared edges of a nine-slice cell separate from its full
// sampling rectangle. Adjacent cells must use exactly the same boundary.
type Tile struct {
	Left, Top, Right, Bottom float32
	Mask                     *RoundedMask
}

// RoundedMask describes the whole border interior, before viewport clipping.
// All cells of a skinned button use the same corner centers.
type RoundedMask struct {
	Left, Top, Right, Bottom, Radius float32
}

func (m RoundedMask) Translate(x, y float32) *RoundedMask {
	m.Left += x
	m.Right += x
	m.Top += y
	m.Bottom += y
	return &m
}

// Coverage is embedded in a paint command. Ordinary images have no tile.
type Coverage struct{ tile *Tile }

func (c *Coverage) imageTile() *Coverage { return c }

type command interface{ imageTile() *Coverage }

func SetTile(c command, tile *Tile) { c.imageTile().tile = tile }
func TileOf(c command) *Tile        { return c.imageTile().tile }
