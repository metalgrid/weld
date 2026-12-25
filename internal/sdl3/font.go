package sdl3

import (
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	"golang.org/x/image/font/gofont/goregular"
)

type fontKey struct {
	path string
	size float32
}

type textRenderer struct {
	engine *ttf.TextEngine
	fonts  map[fontKey]*ttf.Font
}

func (t *textRenderer) initialize(renderer *sdl.Renderer) error {
	if t.engine != nil {
		return nil
	}
	if !ttf.Init() {
		return fmt.Errorf("sdl3: initialize SDL_ttf: %w", errors.New(sdl.GetError()))
	}
	t.engine = ttf.CreateRendererTextEngine(renderer)
	if t.engine == nil {
		ttf.Quit()
		return fmt.Errorf("sdl3: create renderer text engine: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (t *textRenderer) font(path string, size float32) (*ttf.Font, error) {
	key := fontKey{path: path, size: size}
	if font := t.fonts[key]; font != nil {
		return font, nil
	}

	var font *ttf.Font
	switch path {
	case "":
		font = ttf.OpenFontIO(sdl.IOFromConstMem(goregular.TTF), true, size)
	case icons.FontIdentifier:
		font = ttf.OpenFontIO(sdl.IOFromConstMem(icons.FontTTF), true, size)
	default:
		font = ttf.OpenFont(path, size)
	}
	if font == nil {
		return nil, fmt.Errorf("sdl3: open font: %w", errors.New(sdl.GetError()))
	}
	if t.fonts == nil {
		t.fonts = make(map[fontKey]*ttf.Font)
	}
	t.fonts[key] = font
	return font, nil
}

func (t *textRenderer) render(renderer *sdl.Renderer, command ui.PaintCommand) error {
	if command.FontSize <= 0 {
		return errors.New("sdl3: text font size must be positive")
	}
	if err := t.initialize(renderer); err != nil {
		return err
	}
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
	if t.engine == nil {
		return
	}
	for _, font := range t.fonts {
		ttf.CloseFont(font)
	}
	ttf.DestroyRendererTextEngine(t.engine)
	ttf.Quit()
	t.engine = nil
	t.fonts = nil
}

func (p *Platform) renderText(command ui.PaintCommand) error {
	if p.text == nil {
		p.text = &textRenderer{}
	}
	return p.text.render(p.renderer, command)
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
	if p.text == nil {
		p.text = &textRenderer{}
	}
	if err := p.text.initialize(p.renderer); err != nil {
		return ui.Size{}, err
	}
	font, err := p.text.font(fontPath, fontSize)
	if err != nil {
		return ui.Size{}, err
	}
	var width int32
	var height int32
	if !ttf.GetStringSize(font, text, uint64(len(text)), &width, &height) {
		return ui.Size{}, fmt.Errorf("sdl3: measure text: %w", errors.New(sdl.GetError()))
	}
	return ui.Size{Width: float32(width), Height: float32(height)}, nil
}
