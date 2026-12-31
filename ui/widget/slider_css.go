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
	enabled, fitted, hasFill bool
	track, thumb             surface.Style
	fill                     surface.Fill
	fillInset                ui.Edges
}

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
	paint := sliderCSSPaint{
		enabled: sized || sliderDecorations(track, thumb, rangeSlots, trackSurface, thumbSurface), fillInset: fillInset,
	}
	paint.fitted = paint.enabled
	if normal := binding.Unsampled(); normal != binding && !sized {
		// Transient rounding and layers are drawn into the same boxes as the base style.
		normalTrack, _ := normal.PartSlots("track")
		normalThumb, _ := normal.PartSlots("thumb")
		normalRange, _ := normal.PartSlots("range")
		paint.fitted = sliderDecorations(normalTrack, normalThumb, normalRange, normal.PartSurface("track"), normal.PartSurface("thumb"))
		paint.enabled = paint.enabled || paint.fitted
	}
	if paint.enabled {
		paint.track = sliderPartSurface(track, trackSurface, style, style.BackgroundColor)
		paint.thumb = sliderPartSurface(thumb, thumbSurface, style, style.SelectionColor)
		paint.fill = binding.PartFill("range")
		paint.hasFill = paint.fill.HasStops()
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

func sliderDecorations(track, thumb, fill presentation.Slots, trackSurface, thumbSurface surface.Style) bool {
	_, hasTop := fill.Color("color")
	_, hasBottom := fill.Color("background-color")
	// Background-only named parts keep the plain path.
	return trackSurface.HasLayers() || thumbSurface.HasLayers() ||
		track.Pixels("border-radius", -1) >= 0 || thumb.Pixels("border-radius", -1) >= 0 ||
		hasTop && hasBottom || (hasTop || hasBottom) && fill.Pixels("border-radius", -1) >= 0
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

func (s *Slider) paintCSS(context *ui.PaintContext, thumb ui.Rect, fraction float32) {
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
	if s.track.Width > 0 && s.track.Height > 0 {
		shadow(s.track)
		painter.Surface(s.track, paint.track)
		fill := paint.fillBox(s.track)
		filled := fill
		filled.Width *= fraction
		if filled.Width > 0 && filled.Height > 0 {
			shadow(filled)
			if paint.hasFill {
				painter.Fill(fill, paint.fill, fraction)
			} else {
				style := s.style
				style.Shadow = nil // Already handled against the inherited clip.
				style.paintRect(context, filled, style.SelectionColor)
			}
		}
	}
	if thumb.Width > 0 && thumb.Height > 0 {
		shadow(thumb)
		painter.Surface(thumb, paint.thumb)
	}
}
