package widget

import (
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
)

type sliderCSS struct {
	preferred, thumb ui.Size
	trackHeight      float32
	paint            sliderCSSPaint
}

type sliderCSSPaint struct {
	fitted       bool
	decorations  sliderDecorations
	track, thumb surface.Style
	fill         surface.Fill
	fillInset    ui.Edges
}

type sliderDecorations struct {
	track, thumb, fill bool
}

func (d sliderDecorations) any() bool { return d.track || d.thumb || d.fill }

func (p sliderCSSPaint) enabled() bool { return p.fitted || p.decorations.any() }

func newSliderCSS(binding presentation.Binding, style Style) sliderCSS {
	host := binding.Slots(presentation.Host)
	track, _ := binding.PartSlots("track")
	thumb, _ := binding.PartSlots("thumb")
	rangeSlots, _ := binding.PartSlots("range")
	trackHeight := track.Pixels("height", -1)
	thumbWidth, thumbHeight := thumb.Pixels("width", -1), thumb.Pixels("height", -1)
	width, height := host.Pixels("width", -1), host.Pixels("height", -1)
	fillInset, hasInset := paddingFromSlots(track, ui.Edges{})
	trackSurface, thumbSurface := binding.PartSurface("track"), binding.PartSurface("thumb")
	sized := width >= 0 || height >= 0 || trackHeight >= 0 || thumbWidth >= 0 || thumbHeight >= 0 || hasInset
	decorations := newSliderDecorations(track, thumb, rangeSlots, trackSurface, thumbSurface)
	paint := sliderCSSPaint{fitted: sized || decorations.any(), decorations: decorations, fillInset: fillInset}
	if normal := binding.Unsampled(); normal != binding && !sized {
		// Transient rounding and layers are drawn into the same boxes as the base style.
		normalTrack, _ := normal.PartSlots("track")
		normalThumb, _ := normal.PartSlots("thumb")
		normalRange, _ := normal.PartSlots("range")
		paint.fitted = newSliderDecorations(normalTrack, normalThumb, normalRange, normal.PartSurface("track"), normal.PartSurface("thumb")).any()
	}
	if paint.fitted || decorations.track {
		paint.track = sliderPartSurface(track, trackSurface, style, style.BackgroundColor)
	}
	if paint.fitted || decorations.thumb {
		paint.thumb = sliderPartSurface(thumb, thumbSurface, style, style.SelectionColor)
	}
	if paint.fitted || decorations.fill {
		paint.fill = binding.PartFill("range")
	}
	if trackHeight < 0 {
		trackHeight = min(style.IndicatorSize, 4)
	}
	if thumbWidth < 0 {
		thumbWidth = style.IndicatorSize
	}
	if thumbHeight < 0 {
		thumbHeight = style.IndicatorSize
	}
	if width < 0 {
		width = max(160, 4*thumbWidth+2*style.Padding)
	}
	if height < 0 {
		height = max(4, trackHeight, thumbHeight) + 2*style.Padding
	}
	return sliderCSS{preferred: ui.Size{Width: width, Height: height},
		thumb: ui.Size{Width: thumbWidth, Height: thumbHeight}, trackHeight: trackHeight, paint: paint}
}

func newSliderDecorations(track, thumb, fill presentation.Slots, trackSurface, thumbSurface surface.Style) sliderDecorations {
	_, hasTop := fill.Color("color")
	_, hasBottom := fill.Color("background-color")
	// Background-only named parts keep the plain path.
	return sliderDecorations{
		track: trackSurface.HasLayers() || track.Pixels("border-radius", -1) >= 0,
		thumb: thumbSurface.HasLayers() || thumb.Pixels("border-radius", -1) >= 0,
		fill:  hasTop && hasBottom || (hasTop || hasBottom) && fill.Pixels("border-radius", -1) >= 0,
	}
}

func sliderPartSurface(slots presentation.Slots, part surface.Style, style Style, fallback ui.Color) surface.Style {
	// As on the plain path, an explicit part background replaces the typed
	// image or gradient, even if the CSS color is transparent.
	if _, ok := slots.Color("background-color"); ok {
		return part.WithBackground(fallback, style.BorderRadius, nil, nil)
	}
	return part.WithBackground(fallback, style.BorderRadius, style.Gradient, style.Background)
}

func (p sliderCSSPaint) fillBox(track ui.Rect) ui.Rect {
	return ui.Rect{
		X: track.X + p.fillInset.Left, Y: track.Y + p.fillInset.Top,
		Width: max(0, track.Width-p.fillInset.Horizontal()), Height: max(0, track.Height-p.fillInset.Vertical()),
	}
}

func (s *Slider) paintCSS(context *ui.PaintContext, thumb, filled ui.Rect) {
	paint := s.cssPaint
	painter := surface.Painter{Context: context}
	if clip, ok := context.LocalClip(); ok {
		painter.EffectsClip = &clip
	}
	shadow := func(r ui.Rect) {
		if s.style.Shadow != nil {
			painter.Shadow(r, s.style.ShadowColor, s.style.shadowForPaint(s.style.BorderRadius))
		}
	}
	// On plain geometry, only parts with decorations use CSS painting.
	// Keep the typed radius, fill, and shadow rules on the other parts.
	part := func(r ui.Rect, decorated bool, layer surface.Style, colors partColors, fallback ui.Color) {
		if !paint.fitted && !decorated {
			colors.paintFill(context, r, s.style, fallback)
		} else if r.Width > 0 && r.Height > 0 {
			shadow(r)
			painter.Surface(r, layer)
		}
	}
	part(s.track, paint.decorations.track, paint.track, s.trackColors, s.style.BackgroundColor)
	if filled.Width > 0 {
		if !paint.fitted && !paint.decorations.fill {
			s.rangeColors.paintFill(context, filled, s.style, s.style.SelectionColor)
		} else if filled.Height > 0 {
			shadow(filled)
			if paint.fill.HasStops() {
				painter.Fill(filled, paint.fill, 1)
			} else {
				style := s.style
				style.Shadow = nil // Already handled against the inherited clip.
				style.paintRect(context, filled, style.SelectionColor)
			}
		}
	}
	part(thumb, paint.decorations.thumb, paint.thumb, s.thumbColors, s.style.SelectionColor)
}
