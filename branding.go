package weld

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/metalgrid/weld/internal/window"
	"github.com/metalgrid/weld/ui"
)

// AppOptions configures the whole application before the first window opens.
type AppOptions struct {
	// ID identifies the desktop application, for example "org.example.Editor".
	// Leave it empty for the platform default.
	ID string
}

// CursorImage supplies native artwork for one resolved pointer role.
type CursorImage struct {
	// Image is the base artwork, at most 256 pixels on each axis.
	Image ui.Image
	// Image2x optionally supplies artwork at exactly twice the base dimensions.
	// Otherwise Weld generates the larger image.
	Image2x ui.Image
	// Hotspot is the active pixel measured from the top left of Image.
	Hotspot image.Point
}

func (o AppOptions) validate() error {
	if o.ID == "" {
		return nil
	}
	if len(o.ID) > 255 {
		return errors.New("weld: application ID exceeds 255 bytes")
	}
	for part := range strings.SplitSeq(o.ID, ".") {
		if part == "" {
			return errors.New("weld: empty application ID component")
		}
		for i, c := range part {
			if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && (c == '-' || c >= '0' && c <= '9') {
				continue
			}
			return errors.New("weld: invalid application ID component")
		}
	}
	return nil
}

func (o Options) validateBranding() error {
	if err := (AppOptions{ID: o.AppID}).validate(); err != nil {
		return err
	}
	for role, c := range o.Cursors {
		if role == ui.CursorAuto || role > ui.CursorProgress {
			return fmt.Errorf("weld: invalid cursor role %d", role)
		}
		size := c.Image.Size()
		if size.X <= 0 || size.Y <= 0 || size.X > 256 || size.Y > 256 {
			return fmt.Errorf("weld: cursor %d needs a base image between 1 and 256 pixels per axis", role)
		}
		if !c.Hotspot.In(image.Rectangle{Max: size}) {
			return fmt.Errorf("weld: cursor %d hotspot outside base image", role)
		}
		if c.Image2x != (ui.Image{}) && c.Image2x.Size() != size.Mul(2) {
			return fmt.Errorf("weld: cursor %d needs double dimensions for Image2x", role)
		}
	}
	return nil
}

func (o Options) cursorImages() map[ui.Cursor]window.CursorImage {
	if len(o.Cursors) == 0 {
		return nil
	}
	images := make(map[ui.Cursor]window.CursorImage, len(o.Cursors))
	for role, c := range o.Cursors {
		images[role] = window.CursorImage(c)
	}
	return images
}
