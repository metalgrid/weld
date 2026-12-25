// Package icons provides the bundled Prism icon font and its glyph catalog.
//
// The font is Font Awesome Free Solid 6.7.2. Catalog contains the complete
// set of icons exposed by this package; the font may contain additional glyphs.
package icons

import _ "embed"

// FontIdentifier is the stable font name used by paint commands and measurements.
const FontIdentifier = "prism-icons"

// FontTTF contains the embedded TrueType font bytes. It is not read from disk at runtime.
//
//go:embed fa-solid-900.ttf
var FontTTF []byte

// License contains the font attribution and SIL Open Font License.
//
//go:embed LICENSE.txt
var License string
