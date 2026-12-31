package sdl3

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/fontasset"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	// GoRegularFontIdentifier selects the embedded Go Regular face, also used for an empty font path.
	GoRegularFontIdentifier = fontasset.Regular
	// GoMonoFontIdentifier selects the embedded Go Mono face.
	GoMonoFontIdentifier = fontasset.Mono
)

type fontSource string

func newFontSource(path string) fontSource {
	// Embedded font cache keys must not retain the caller's backing string.
	switch path {
	case "", GoRegularFontIdentifier:
		return ""
	case GoMonoFontIdentifier:
		return GoMonoFontIdentifier
	case icons.FontIdentifier:
		return icons.FontIdentifier
	default:
		return fontSource(path)
	}
}

func (s fontSource) embeddedData() []byte {
	switch s {
	case "":
		return goregular.TTF
	case GoMonoFontIdentifier:
		return gomono.TTF
	case icons.FontIdentifier:
		return icons.FontTTF
	default:
		return nil
	}
}

type nativeFont struct {
	font   *ttf.Font
	stream *sdl.IOStream
	pin    runtime.Pinner
}

func (f *nativeFont) open(data []byte, size float32) (err error) {
	if len(data) == 0 {
		return errors.New("sdl3: empty font data")
	}
	defer func() {
		if err != nil {
			f.close()
		}
	}()
	// SDL may read the font bytes until the stream closes.
	f.pin.Pin(&data[0])
	f.stream = sdl.IOFromConstMem(data)
	if f.stream == nil {
		return fmt.Errorf("sdl3: open font stream: %w", errors.New(sdl.GetError()))
	}
	f.font = ttf.OpenFontIO(f.stream, false, size)
	if f.font == nil {
		return fmt.Errorf("sdl3: open font: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (f *nativeFont) close() {
	if f.font != nil {
		ttf.CloseFont(f.font)
		f.font = nil
	}
	if f.stream != nil {
		sdl.CloseIO(f.stream) // A read-only memory stream has no writeback.
		f.stream = nil
	}
	f.pin.Unpin()
}

type fontKey struct {
	source fontSource
	custom ui.Font
	size   float32
}

type textRenderer struct {
	registry fontRegistry
	engine   *ttf.TextEngine
	fonts    map[fontKey]*nativeFont
}

func (t *textRenderer) initialize(renderer *sdl.Renderer) error {
	if t.engine != nil {
		return nil
	}
	t.engine = ttf.CreateRendererTextEngine(renderer)
	if t.engine == nil {
		return fmt.Errorf("sdl3: create renderer text engine: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (t *textRenderer) font(path string, size float32) (*ttf.Font, error) {
	source, custom, ok := t.registry.resolve(path)
	if !ok {
		return nil, fmt.Errorf("sdl3: unknown font %q", path)
	}
	key := fontKey{source: source, custom: custom, size: size}
	if cached := t.fonts[key]; cached != nil {
		return cached.font, nil
	}

	font := new(nativeFont)
	if err := font.open(source.bytes(custom), size); err != nil {
		return nil, fmt.Errorf("sdl3: open font %q: %w", path, err)
	}
	if t.fonts == nil {
		t.fonts = make(map[fontKey]*nativeFont)
	}
	t.fonts[key] = font
	return font.font, nil
}

func (t *textRenderer) render(command ui.PaintCommand) error {
	font, err := t.font(command.FontPath, command.FontSize)
	if err != nil {
		return err
	}
	text := ttf.CreateText(t.engine, font, command.Text, uint64(len(command.Text)))
	if text == nil {
		return fmt.Errorf("sdl3: create text: %w", errors.New(sdl.GetError()))
	}
	defer ttf.DestroyText(text)
	if !ttf.SetTextColor(text, command.Color.R, command.Color.G, command.Color.B, command.Color.A) {
		return fmt.Errorf("sdl3: set text color: %w", errors.New(sdl.GetError()))
	}
	if !ttf.DrawRendererText(text, command.Rect.X, command.Rect.Y) {
		return fmt.Errorf("sdl3: draw text: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (t *textRenderer) close() {
	t.registry = nil
	if t.engine == nil {
		return
	}
	ttf.DestroyRendererTextEngine(t.engine)
	for _, font := range t.fonts {
		font.close()
	}
	t.engine = nil
	t.fonts = nil
}

func (p *Platform) renderText(command ui.PaintCommand) error {
	if command.FontSize <= 0 {
		return errors.New("sdl3: text font size must be positive")
	}
	if err := p.initializeText(); err != nil {
		return err
	}
	return p.text.render(command)
}

func (p *Platform) initializeText() error {
	if p.text == nil {
		p.text = &textRenderer{registry: p.fonts}
	}
	if err := p.session.ensureTTF(); err != nil {
		return err
	}
	return p.text.initialize(p.renderer)
}

// Some application fonts have ink outside the usual line metrics. Ask
// SDL_ttf for the same layout bounds as ShapeText and the text engines.
func measureApplicationText(font *ttf.Font, value string, length uint64, w, h *int32) bool {
	if value == "" {
		return ttf.GetStringSize(font, value, length, w, h)
	}
	text := ttf.CreateText(nil, font, value, length)
	if text == nil {
		return false
	}
	defer ttf.DestroyText(text)
	return ttf.GetTextSize(text, w, h)
}

func (fonts fontRegistry) measureFunc(name string) func(*ttf.Font, string, uint64, *int32, *int32) bool {
	if _, ok := fonts[name]; ok {
		return measureApplicationText
	}
	return ttf.GetStringSize
}

// MeasureText measures text in logical window units with the selected backend.
func (p *Platform) MeasureText(text, fontPath string, fontSize float32) (ui.Size, error) {
	if p.gpu != nil {
		return p.gpu.measureText(text, fontPath, fontSize)
	}
	if err := p.requireRenderer("measure text"); err != nil {
		return ui.Size{}, err
	}
	if fontSize <= 0 {
		return ui.Size{}, errors.New("sdl3: text font size must be positive")
	}
	if err := p.initializeText(); err != nil {
		return ui.Size{}, err
	}
	font, err := p.text.font(fontPath, fontSize)
	if err != nil {
		return ui.Size{}, err
	}
	var width int32
	var height int32
	if !p.text.registry.measureFunc(fontPath)(font, text, uint64(len(text)), &width, &height) {
		return ui.Size{}, fmt.Errorf("sdl3: measure text: %w", errors.New(sdl.GetError()))
	}
	return ui.Size{Width: float32(width), Height: float32(height)}, nil
}
