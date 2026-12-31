package sdl3

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"runtime"
	"testing/fstest"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const skinCornerWidth, skinCornerHeight = 80, 60

var _ = Describe("Button skin corners", func() {
	It("keeps the skin inside the CSS border and inherited clip on the SDL renderer", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatformWithOptions(PlatformOptions{Title: "skin corners", Width: skinCornerWidth, Height: skinCornerHeight, Backend: BackendRenderer})
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		Expect((skinCornerProof{platform: p}).check()).To(Succeed())
	})
})

func checkSkinCorners(abi *gpuABI, device *sdl.GPUDevice) error {
	renderer, err := newGPUPaintRenderer(abi, device, skinCornerWidth, skinCornerHeight)
	if err != nil {
		return err
	}
	defer renderer.close()
	return (skinCornerProof{gpu: renderer}).check()
}

type skinCornerProof struct {
	platform *Platform
	gpu      *gpuPaintRenderer
}

func (p skinCornerProof) check() error {
	blue := color.RGBA{B: 255, A: 255}
	pixels := image.NewRGBA(image.Rect(0, 0, 12, 12))
	draw.Draw(pixels, pixels.Bounds(), image.NewUniform(blue), image.Point{}, draw.Src)
	sheet, err := ui.NewImage(pixels)
	if err != nil {
		return err
	}
	for _, factor := range []float32{1, 1.25} {
		for _, tc := range []struct {
			name, border string
			radius       float32
			clip         bool
		}{
			{"rectangular", "#ffd700", 0, false},
			{"rounded", "#ffd700", 9, false},
			{"rounded with parent clip", "#ffd700", 9, true},
			{"transparent border", "transparent", 9, false},
		} {
			got, err := p.paint(sheet, factor, tc.radius, tc.border, tc.clip)
			if err == nil {
				err = p.checkPixels(got, factor, tc.radius != 0, tc.border == "transparent", tc.clip)
			}
			if err != nil {
				return fmt.Errorf("sdl3: skin corners %s at %gx: %w", tc.name, factor, err)
			}
		}
	}
	return nil
}

func (p skinCornerProof) paint(sheet ui.Image, factor, radius float32, border string, clipped bool) (*image.RGBA, error) {
	// SDL's dummy window takes physical coordinates; the GPU scales logical paint.
	units := float32(1)
	if p.platform != nil {
		units = factor
	}
	button := widget.NewButton("skin", "", widget.DefaultStyle(), nil)
	files := fstest.MapFS{
		"base.css": {Data: fmt.Appendf(nil, `button { width: %gpx; height: %gpx; padding: 0px;
			border-width: %gpx; border-radius: %gpx; border-color: %s; }`, 40*units, 32*units, 2*units, radius*units, border)},
		"light.css": {}, "dark.css": {},
	}
	if _, err := widget.LoadThemeFS(files, "base.css", "light.css", "dark.css", button); err != nil {
		return nil, err
	}
	skin, err := ui.NewNineSlice(sheet, ui.SliceInsets{Left: 4, Right: 4, Top: 4, Bottom: 4}, 1/units)
	if err != nil {
		return nil, err
	}
	button.SetSkin(skin)
	layout := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{}, nil }}
	if _, err := button.Layout(layout, ui.Constraints{Max: ui.Size{Width: 80, Height: 60}}); err != nil {
		return nil, err
	}
	paint := ui.NewPaintContext(ui.Point{})
	size := ui.Size{Width: skinCornerWidth / factor, Height: skinCornerHeight / factor}
	paint.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: size.Width * units, Height: size.Height * units}, Color: ui.Color{A: 255}})
	parent := paint.Child(ui.Point{})
	if clipped {
		parent.SetClip(ui.Rect{X: 12*units + 0.75, Width: 48 * units, Height: 48 * units})
	}
	child := parent.Child(ui.Point{X: 8 * units, Y: 8 * units})
	button.Paint(child)
	paint.Append(child.Commands())
	if p.platform != nil {
		frame, err := p.platform.DrawFrame(ui.Color{A: 255}, paint.Commands(), true)
		if err == nil && !frame.Presented {
			return nil, fmt.Errorf("skin frame not presented")
		}
		return frame.Screenshot, err
	}
	scale, err := newGPUPaintScale(size, image.Pt(skinCornerWidth, skinCornerHeight))
	if err != nil {
		return nil, err
	}
	draws, err := prepareGPUPaint(paint.Commands(), skinCornerWidth, skinCornerHeight, &scale)
	if err != nil {
		return nil, err
	}
	return p.gpu.renderDraws(draws)
}

func (p skinCornerProof) checkPixels(got *image.RGBA, factor float32, rounded, transparent, clipped bool) error {
	if got == nil || got.Bounds() != image.Rect(0, 0, skinCornerWidth, skinCornerHeight) {
		return fmt.Errorf("missing complete readback")
	}
	black, gold, blue := color.RGBA{A: 255}, color.RGBA{R: 255, G: 215, A: 255}, color.RGBA{B: 255, A: 255}
	box := image.Rect(int(8*factor), int(8*factor), int(48*factor), int(40*factor))
	// Probe the straight edge, the arc well inside the skin, and a point
	// inside the rectangular inset but outside the rounded inset.
	gap, inside := image.Pt(2, 4), image.Pt(4, 5)
	if factor == 1.25 {
		gap, inside = image.Pt(3, 4), image.Pt(5, 8)
	}
	at := func(dx, dy int, right, bottom bool) image.Point {
		x, y := box.Min.X+dx, box.Min.Y+dy
		if right {
			x = box.Max.X - 1 - dx
		}
		if bottom {
			y = box.Max.Y - 1 - dy
		}
		return image.Pt(x, y)
	}
	check := func(pt image.Point, want color.RGBA) error {
		if pixel := got.RGBAAt(pt.X, pt.Y); pixel != want {
			return fmt.Errorf("pixel %v = %v; want %v", pt, pixel, want)
		}
		return nil
	}
	for _, right := range []bool{false, true} {
		for _, bottom := range []bool{false, true} {
			point := at(gap.X, gap.Y, right, bottom)
			corner, wantGap := gold, blue
			if rounded {
				corner, wantGap = black, gold
			}
			if transparent {
				corner, wantGap = blue, blue // An invisible border leaves the artwork unmasked.
			}
			if clipped && !right {
				wantGap = black
			}
			if err := check(at(0, 0, right, bottom), corner); err != nil {
				return err
			}
			if err := check(at(inside.X, inside.Y, right, bottom), blue); err != nil {
				return err
			}
			if p.platform != nil && wantGap == gold {
				// SDL tessellates the outer border. Only check for skin leakage
				// here, not the exact coverage of the gold polygon.
				if got.RGBAAt(point.X, point.Y).B != 0 {
					return fmt.Errorf("skin leaks into rounded border at %v: %v", point, got.RGBAAt(point.X, point.Y))
				}
			} else if err := check(point, wantGap); err != nil {
				return err
			}
		}
	}
	straight := gold
	if transparent {
		straight = blue
	}
	if err := check(at(box.Dx()/2, 0, false, false), straight); err != nil {
		return err
	}
	if err := check(at(box.Dx()/2, gap.X, false, false), blue); err != nil {
		return err
	}
	if factor == 1 && rounded && !transparent {
		// This pixel crosses the radius-7 arc inside the opaque outer border.
		point := at(3, 4, true, false)
		if pixel := got.RGBAAt(point.X, point.Y); pixel.B < 16 || pixel.B > 239 || pixel.R < 16 {
			return fmt.Errorf("pixel %v = %v; want a gold/blue blend", point, pixel)
		}
	}
	if clipped {
		// The clip slices through solid skin on the left without moving the
		// surviving arc (the blue samples above sit right on the new edge).
		return check(at(inside.X-1, box.Dy()/2, false, false), black)
	}
	return nil
}
