package imageasset

// Tile keeps the shared edges of a nine-slice cell separate from its full
// sampling rectangle. Adjacent cells must use exactly the same boundary.
type Tile struct{ Left, Top, Right, Bottom float32 }

// Coverage is embedded in a paint command. Ordinary images have no tile.
type Coverage struct{ tile *Tile }

func (c *Coverage) imageTile() *Coverage { return c }

type command interface{ imageTile() *Coverage }

func SetTile(c command, tile *Tile) { c.imageTile().tile = tile }
func TileOf(c command) *Tile        { return c.imageTile().tile }
