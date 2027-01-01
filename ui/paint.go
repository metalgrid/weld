package ui

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/metalgrid/weld/internal/animationplay"
	"github.com/metalgrid/weld/internal/caret"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/internal/overlaygeom"
	"github.com/metalgrid/weld/internal/paintclip"
)

// Color is an RGBA color.
type Color struct {
	R uint8
	G uint8
	B uint8
	A uint8
}

// PaintCommandType identifies a headless paint operation.
type PaintCommandType uint8

const (
	// PaintRect marks a rectangle command.
	PaintRect PaintCommandType = iota
	// PaintText marks a text command.
	PaintText
	// PaintNineTile marks a nine-slice background command.
	PaintNineTile
	// PaintRoundedRect marks a rounded rectangle command.
	PaintRoundedRect
	// PaintGradient marks a two-stop linear gradient command.
	PaintGradient
	// PaintShadow marks an outward soft shadow command.
	PaintShadow
	// PaintImage draws an image or a region of an image.
	PaintImage
	// PaintPath draws a stroked or filled path.
	PaintPath
)

// NineTile describes a file-based background for the SDL renderer only.
// Use NineSlice for sprite sheets or GPU rendering.
type NineTile struct {
	Path  string
	Slice Edges
}

// RoundedRect describes a rounded rectangle payload.
type RoundedRect struct {
	Radius float32
}

// Validate rejects radii outside the supported 0 to 64 range.
func (r RoundedRect) Validate() error {
	if math.IsNaN(float64(r.Radius)) || math.IsInf(float64(r.Radius), 0) || r.Radius < 0 || r.Radius > 64 {
		return errors.New("ui: rounded rectangle radius must be between 0 and 64")
	}
	return nil
}

// GradientDirection identifies a two-stop linear gradient direction.
type GradientDirection uint8

const (
	// GradientToBottom interpolates from the top edge to the bottom edge.
	GradientToBottom GradientDirection = iota
	// GradientToRight interpolates from the left edge to the right edge.
	GradientToRight
)

// Gradient describes a two-stop linear gradient payload.
type Gradient struct {
	From      Color
	To        Color
	Direction GradientDirection
}

// Validate rejects unknown gradient directions.
func (g Gradient) Validate() error {
	if g.Direction != GradientToBottom && g.Direction != GradientToRight {
		return fmt.Errorf("ui: unknown gradient direction %d", g.Direction)
	}
	return nil
}

// Shadow describes an outward soft shadow payload. Color comes from PaintCommand.
type Shadow struct {
	Offset Point
	Blur   float32
	Spread float32
	Radius float32
}

// Validate rejects values outside the supported shadow ranges.
func (s Shadow) Validate() error {
	valid := func(value, minimum, maximum float32) bool {
		return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0) && value >= minimum && value <= maximum
	}
	var errs []error
	if !valid(s.Offset.X, -128, 128) {
		errs = append(errs, errors.New("ui: shadow x offset must be between -128 and 128"))
	}
	if !valid(s.Offset.Y, -128, 128) {
		errs = append(errs, errors.New("ui: shadow y offset must be between -128 and 128"))
	}
	if !valid(s.Blur, 0, 64) {
		errs = append(errs, errors.New("ui: shadow blur must be between 0 and 64"))
	}
	if !valid(s.Spread, 0, 64) {
		errs = append(errs, errors.New("ui: shadow spread must be between 0 and 64"))
	}
	if !valid(s.Radius, 0, 64) {
		errs = append(errs, errors.New("ui: shadow radius must be between 0 and 64"))
	}
	return errors.Join(errs...)
}

// Bounds returns the rectangle occupied by the shadow, including its original
// rectangle so layout can reserve both the element and its outward shadow.
func (s Shadow) Bounds(rect Rect) Rect {
	outset := s.Blur + s.Spread
	shadow := Rect{
		X:      rect.X + s.Offset.X - outset,
		Y:      rect.Y + s.Offset.Y - outset,
		Width:  rect.Width + 2*outset,
		Height: rect.Height + 2*outset,
	}
	return rect.union(shadow)
}

type imageCoverage = imageasset.Coverage
type animationMarker = animationplay.Marker[Image]

// PaintCommand describes one paint operation.
//
// Use keyed literals. Treat pointer payloads as immutable after submitting the command.
type PaintCommand struct {
	Type        PaintCommandType
	Gradient    Gradient
	Color       Color
	Rect        Rect
	Text        string
	FontPath    string // Embedded or registered face name, not a file path.
	FontSize    float32
	RoundedRect RoundedRect
	NineTile    *NineTile
	Clip        *Rect
	Shadow      Shadow
	Image       *ImageDraw
	Path        *PathDraw

	imageCoverage   `json:"-"`
	animationMarker `json:"-"`
	hardClip        *Rect // Outermost allowed paint area for an expanding shadow clip.
}

// Bounds returns the layout bounds occupied by the command.
func (c PaintCommand) Bounds() Rect {
	if c.Type == PaintImage {
		if cell := imageasset.TileOf(&c); cell != nil {
			return Rect{X: cell.Left, Y: cell.Top, Width: cell.Right - cell.Left, Height: cell.Bottom - cell.Top}
		}
	}
	if c.Type != PaintShadow {
		return c.Rect
	}
	return c.Shadow.Bounds(c.Rect)
}

// RenderClip returns the clip used for drawing. A shadow clip expands to
// include the outward shadow, but cannot expand beyond a sealed viewport.
func (c PaintCommand) RenderClip() *Rect {
	if c.Type != PaintShadow {
		return c.Clip
	}
	if c.Clip == nil {
		if c.hardClip == nil {
			return nil
		}
		return new(*c.hardClip)
	}
	expanded := c.Clip.union(c.Bounds())
	if c.hardClip != nil {
		expanded = expanded.intersection(*c.hardClip)
	}
	return &expanded
}

func (r Rect) union(other Rect) Rect {
	left := min(r.X, other.X)
	top := min(r.Y, other.Y)
	right := max(r.X+r.Width, other.X+other.Width)
	bottom := max(r.Y+r.Height, other.Y+other.Height)
	return Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// TextInputArea describes an editor's visible field and horizontal caret
// position without any text. Cursor is an X coordinate in the same space as
// Bounds.X, not an offset from it.
type TextInputArea struct {
	Owner  ID
	Bounds Rect
	Cursor float32
}

type textInputAreaCollector struct {
	areas map[ID]TextInputArea
}

type caretSlot = caret.Slot
type paintClipSlot = paintclip.Slot[Rect]
type overlayPaintSlot = overlaygeom.Slot[*PaintContext, Point, Rect]

// PaintContext collects paint operations for one frame.
type PaintContext struct {
	caretSlot
	paintClipSlot
	overlayPaintSlot
	origin              Point
	commands            []PaintCommand
	clip                *Rect
	boundsClipInvalid   bool
	textInput           *textInputAreaCollector
	accessibilityBounds map[ID]Rect
}

// NewPaintContext creates a paint context at an origin.
func NewPaintContext(origin Point) *PaintContext {
	c := &PaintContext{origin: origin}
	overlaygeom.Bind(c, (*PaintContext).overlayGeometry)
	return c
}

func (c *PaintContext) overlayGeometry() (Point, *Rect, bool) {
	return c.origin, c.clip, !c.boundsClipInvalid
}

// Child creates a context relative to a parent origin.
func (c *PaintContext) Child(origin Point) *PaintContext {
	child := &PaintContext{
		origin: Point{
			X: c.origin.X + origin.X,
			Y: c.origin.Y + origin.Y,
		},
		caretSlot:           c.caretSlot,
		paintClipSlot:       c.paintClipSlot,
		overlayPaintSlot:    c.overlayPaintSlot,
		clip:                c.clip,
		boundsClipInvalid:   c.boundsClipInvalid,
		textInput:           c.textInputCollector(),
		accessibilityBounds: c.accessibilityBounds,
	}
	overlaygeom.Bind(child, (*PaintContext).overlayGeometry)
	return child
}

func (c *PaintContext) textInputCollector() *textInputAreaCollector {
	if c.textInput == nil {
		c.textInput = new(textInputAreaCollector)
	}
	return c.textInput
}

// ReportTextInputArea records field bounds and caret X relative to this
// context's origin. Report from the same padded child context used to paint
// the editor. The origin is applied once, the bounds are intersected with the
// effective clip, and the caret is clamped to the visible horizontal span.
// A fully clipped or invalid report removes any prior report for that owner
// this frame. Reports with no owner are ignored.
func (c *PaintContext) ReportTextInputArea(area TextInputArea) {
	if area.Owner == "" {
		return
	}
	collector := c.textInputCollector()
	bounds := area.Bounds
	bounds.X += c.origin.X
	bounds.Y += c.origin.Y
	cursor := area.Cursor + c.origin.X
	for _, v := range [...]float32{bounds.X, bounds.Y, bounds.X + bounds.Width, bounds.Y + bounds.Height, cursor} {
		if !(v >= -math.MaxFloat32 && v <= math.MaxFloat32) {
			delete(collector.areas, area.Owner)
			return
		}
	}
	if c.clip != nil {
		bounds = c.intersect(bounds, *c.clip)
	}
	if !(bounds.Width > 0 && bounds.Height > 0) {
		delete(collector.areas, area.Owner)
		return
	}
	if collector.areas == nil {
		collector.areas = make(map[ID]TextInputArea)
	}
	collector.areas[area.Owner] = TextInputArea{
		Owner: area.Owner, Bounds: bounds, Cursor: min(max(cursor, bounds.X), bounds.X+bounds.Width),
	}
}

// TextInputArea returns the owner's report in logical window coordinates.
// All contexts derived via Child share the same collection. Create a fresh
// root via NewPaintContext for each frame; nothing carries over to the next.
func (c *PaintContext) TextInputArea(owner ID) (TextInputArea, bool) {
	if c.textInput == nil {
		return TextInputArea{}, false
	}
	area, ok := c.textInput.areas[owner]
	return area, ok
}

// EnableAccessibilityBounds opts the frame into collecting widget bounds.
// Call on a fresh frame's root before creating child contexts or painting.
func (c *PaintContext) EnableAccessibilityBounds() {
	if c.accessibilityBounds == nil {
		c.accessibilityBounds = make(map[ID]Rect)
	}
}

// ReportAccessibilityBounds records an element's local border box. It applies
// the context origin and effective clip. An invalid, empty, or fully clipped
// box removes any previous report for the ID. Empty IDs are ignored, and
// reporting is a no-op unless collection was enabled for this context.
func (c *PaintContext) ReportAccessibilityBounds(id ID, bounds Rect) {
	if c.accessibilityBounds == nil || id == "" {
		return
	}
	bounds.X += c.origin.X
	bounds.Y += c.origin.Y
	if c.boundsClipInvalid || !bounds.hasFiniteArea() {
		delete(c.accessibilityBounds, id)
		return
	}
	if c.clip != nil {
		bounds = c.intersect(bounds, *c.clip)
		if !bounds.hasFiniteArea() {
			delete(c.accessibilityBounds, id)
			return
		}
	}
	c.accessibilityBounds[id] = bounds
}

// AccessibilityBounds returns an element's clipped border box in logical
// window coordinates. Descendants created via Child share their frame's
// collection; a fresh NewPaintContext starts with no reports.
func (c *PaintContext) AccessibilityBounds(id ID) (Rect, bool) {
	bounds, ok := c.accessibilityBounds[id]
	return bounds, ok
}

func (r Rect) hasFiniteArea() bool {
	right, bottom := r.X+r.Width, r.Y+r.Height
	return right > r.X && right <= math.MaxFloat32 && bottom > r.Y && bottom <= math.MaxFloat32
}

// SetClip sets a local clip rectangle for subsequent commands and reports.
func (c *PaintContext) SetClip(rect Rect) {
	rect.X += c.origin.X
	rect.Y += c.origin.Y
	// Intersecting with a finite clip can hide an invalid edge (such as +Inf).
	// Keep that information for bounds reports without changing command clips.
	c.boundsClipInvalid = c.boundsClipInvalid || !rect.hasFiniteArea()
	if c.clip != nil {
		rect = c.intersect(*c.clip, rect)
	}
	c.clip = &rect
	paintclip.Track(c, c.clip)
}

// LocalClip returns a copy of the effective clip relative to this context's
// origin. The boolean is false if no clip was set or inherited.
func (c *PaintContext) LocalClip() (Rect, bool) {
	if c.clip == nil {
		return Rect{}, false
	}
	clip := *c.clip
	clip.X -= c.origin.X
	clip.Y -= c.origin.Y
	return clip, true
}

func (c *PaintContext) intersect(a, b Rect) Rect {
	return a.intersection(b)
}

func (a Rect) intersection(b Rect) Rect {
	left := max(a.X, b.X)
	top := max(a.Y, b.Y)
	right := min(a.X+a.Width, b.X+b.Width)
	bottom := min(a.Y+a.Height, b.Y+b.Height)
	if right < left {
		right = left
	}
	if bottom < top {
		bottom = top
	}
	return Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

func (c *PaintContext) constrainClip(clip *Rect) *Rect {
	if c.clip == nil {
		return clip
	}
	if clip == nil {
		return c.clip
	}
	intersection := c.intersect(*c.clip, *clip)
	return &intersection
}

// Add translates and appends one paint command.
func (c *PaintContext) Add(command PaintCommand) {
	command.moveImageCell(c.origin.X, c.origin.Y)
	command.Rect.X += c.origin.X
	command.Rect.Y += c.origin.Y
	c.addAbsolute(command)
}

// AddPixelAligned is like Add but rounds the translated rectangle origin to
// whole logical window pixels. The rectangle size and clip are not rounded.
func (c *PaintContext) AddPixelAligned(command PaintCommand) {
	x := float32(math.Round(float64(command.Rect.X + c.origin.X)))
	y := float32(math.Round(float64(command.Rect.Y + c.origin.Y)))
	command.moveImageCell(x-command.Rect.X, y-command.Rect.Y)
	command.Rect.X, command.Rect.Y = x, y
	c.addAbsolute(command)
}

func (c *PaintContext) addAbsolute(command PaintCommand) {
	c.clipCommand(&command)
	c.commands = append(c.commands, command)
}

func (c *PaintContext) clipCommand(command *PaintCommand) {
	command.Clip = c.constrainClip(command.Clip)
	// Other commands never widen Clip, so only shadows need to retain the
	// boundary separately when they leave this context.
	if command.Type != PaintShadow {
		return
	}
	if limit := paintclip.Limit(c); limit != nil {
		if command.hardClip == nil {
			command.hardClip = limit
		} else if command.hardClip != limit {
			intersection := command.hardClip.intersection(*limit)
			if intersection != *command.hardClip {
				command.hardClip = &intersection
			}
		}
	}
	command.Clip = command.RenderClip()
}

// A retained clip pins at most this many rectangles, even for a large append.
const appendClipBlockSize = 16

// Append adds commands that already have absolute coordinates.
func (c *PaintContext) Append(commands []PaintCommand) {
	start := len(c.commands)
	c.commands = append(c.commands, commands...)
	// Clip the destination copy without touching the caller's commands.
	appended := c.commands[start:]
	if c.clip == nil || len(appended) <= appendClipBlockSize {
		c.clipAppended(appended)
	} else {
		for block := range slices.Chunk(appended, appendClipBlockSize) {
			c.clipAppended(block)
		}
	}
	if c.clip != nil && overlaygeom.Recording(c) {
		for i := range commands {
			overlaygeom.AppendClip(c, commands[i].Clip, appended[i].Clip, *c.clip, Rect.intersection)
		}
	}
}

func (c *PaintContext) clipAppended(commands []PaintCommand) {
	var clips []Rect
	if c.clip != nil && len(commands) > 1 {
		// Shadows still use the normal path so their intersection is expanded.
		count := 0
		for i := range commands {
			if commands[i].Clip != nil && commands[i].Type != PaintShadow {
				count++
			}
		}
		if count > 1 {
			clips = make([]Rect, count)
		}
	}
	for i := range commands {
		command := &commands[i]
		if len(clips) != 0 && command.Clip != nil && command.Type != PaintShadow {
			clips[0] = c.intersect(*c.clip, *command.Clip)
			command.Clip = &clips[0]
			clips = clips[1:]
			continue
		}
		c.clipCommand(command)
	}
}

// Commands returns the recorded paint commands.
func (c *PaintContext) Commands() []PaintCommand {
	return slices.Clone(c.commands)
}
