package widget

import (
	"errors"
	"fmt"
	"strings"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// hostCSSBinding identifies a registered host across theme changes and reloads.
// A nil binding leaves ordinary layout on the widget's constructor defaults.
type hostCSSBinding struct {
	bindings  *presentation.Bindings
	resources *themeResources
	key       string
	defaults  *Style // File themes use the same frozen defaults for layout and validation.
}

func newHostCSSBinding(bindings *presentation.Bindings, key, typeName string) (*hostCSSBinding, error) {
	if bindings == nil {
		return nil, errors.New("widget: compiled host requires presentation bindings")
	}
	frame, ok := bindings.Snapshot()
	if !ok {
		return nil, errors.New("widget: compiled host requires a published CSS snapshot")
	}
	host, ok := frame.Lookup(key, 0)
	if !ok {
		return nil, fmt.Errorf("widget: compiled host key %.32q is not registered (%d bytes)", key, len(key))
	}
	binding := hostCSSBinding{bindings: bindings, key: key}
	if typeName == "switch" {
		if _, err := binding.lookup(frame, presentation.Checked); err != nil {
			return nil, err
		}
		// Named parts are shared by all states of a registered subject.
		for _, part := range [...]string{"track", "thumb"} {
			if _, ok := host.PartSlots(part); !ok {
				return nil, fmt.Errorf("widget: compiled switch key %.32q is missing part %q", key, part)
			}
		}
	}
	binding.key = strings.Clone(key)
	return &binding, nil
}

func (b *hostCSSBinding) defaultStyle(fallback Style) Style {
	if b.defaults != nil {
		return *b.defaults
	}
	return fallback
}

func (b *hostCSSBinding) frame() presentation.Frame {
	// The attachment requires a publication, and publications cannot disappear.
	frame, _ := b.bindings.Snapshot()
	return frame
}

func (b *hostCSSBinding) lookup(frame presentation.Frame, state presentation.State) (presentation.Binding, error) {
	if binding, ok := frame.Lookup(b.key, state); ok {
		return binding, nil
	}
	return presentation.Binding{}, fmt.Errorf("widget: compiled host key %.32q has no registered state %#x", b.key, state)
}

func (m *styleMetadata) interactionState() presentation.State {
	metadata := m.state
	var state presentation.State
	if metadata.Hover {
		state |= presentation.Hovered
	}
	if metadata.Focus {
		state |= presentation.Focused
	}
	if metadata.Active {
		state |= presentation.Pressed
	}
	if metadata.Disabled {
		state |= presentation.Disabled
	}
	return state
}

func checkedState(checked bool) presentation.State {
	if checked {
		return presentation.Checked
	}
	return 0
}

func (m *styleMetadata) resolveStyle(element ui.Element, target *Style) error {
	return m.resolveStyleWithChecked(element, target, false)
}

// resolveHostStyle projects the current compiled host fields for an attachment.
func (m *styleMetadata) resolveHostStyle(element ui.Element, checked bool) (Style, error) {
	style, _, err := m.resolveHostAndParts(element, checked)
	return style, err
}

// resolveHostAndParts returns the same state and publication used to resolve
// the host so callers can project named parts without taking another snapshot.
func (m *styleMetadata) resolveHostAndParts(element ui.Element, checked bool) (Style, presentation.Binding, error) {
	b := m.hostBinding
	binding, err := b.lookup(b.frame(), m.interactionState()|checkedState(checked))
	if err != nil {
		return Style{}, presentation.Binding{}, fmt.Errorf("widget: resolve style %.32q: %w", element.ID(), err)
	}
	style, err := b.defaultStyle(m.defaultStyle).withHostSlotsFor(binding.Slots(presentation.Host), m.typeName)
	if err != nil {
		return Style{}, presentation.Binding{}, fmt.Errorf("widget: resolve style %.32q: %w", element.ID(), err)
	}
	return style, binding, nil
}

type bindingSlot = presentation.LayoutSlot

// resolveScopedHostStyle applies the composing frame's defaults and checks
// whether the host can fit a fixed cell before applying the frame's font cap.
func (m *styleMetadata) resolveScopedHostStyle(id ui.ID, scoped presentation.LayoutStyle) (Style, error) {
	defaults := m.defaultStyle
	defaults.TextColor = scoped.TextColorFallback
	style, err := defaults.withHostSlotsForBox(scoped.Binding.Slots(presentation.Host), m.typeName, scoped.FixedBorderBox)
	if err != nil {
		return Style{}, fmt.Errorf("widget: resolve style %.32q: %w", id, err)
	}
	if scoped.FixedBorderBox && style.layoutInsets() != (ui.Edges{}) {
		return Style{}, fmt.Errorf("widget: %s %.32q: fixed border box does not support nonzero margin or outward host shadow", m.typeName, id)
	}
	if scoped.FontSize > 0 {
		style.FontSize = scoped.FontSize
	}
	return style, nil
}

func (m *styleMetadata) resolveStyleWithChecked(element ui.Element, target *Style, checked bool) error {
	if m.hostBinding != nil {
		style, err := m.resolveHostStyle(element, checked)
		if err != nil {
			return err
		}
		*target = style
		return nil
	}

	*target = m.defaultStyle.clone()
	return nil
}

func (s Style) clone() Style {
	if s.Background != nil {
		s.Background = new(*s.Background)
	}
	if s.Gradient != nil {
		s.Gradient = new(*s.Gradient)
	}
	if s.Shadow != nil {
		s.Shadow = new(*s.Shadow)
	}
	return s
}

// equal compares style values, including the contents of optional paint payloads.
func (s Style) equal(other Style) bool {
	if !equalStylePayload(s.Background, other.Background) ||
		!equalStylePayload(s.Gradient, other.Gradient) ||
		!equalStylePayload(s.Shadow, other.Shadow) {
		return false
	}
	// The payloads match; clear their addresses before comparing the remaining fields.
	s.Background, s.Gradient, s.Shadow = nil, nil, nil
	other.Background, other.Gradient, other.Shadow = nil, nil, nil
	return s == other
}

func equalStylePayload[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
