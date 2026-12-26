package widget

import (
	"errors"
	"fmt"
	"math/bits"

	"github.com/metalgrid/weld/internal/presentation"
)

type compiledHostSpec struct {
	subject  presentation.SubjectSpec
	defaults Style
}

type compiledHosts []compiledHostSpec

// validateRepresentatives reports the first failure in a palette to bound diagnostics.
// Even when hosts share a representative, their constructor defaults can differ.
func (hosts compiledHosts) validateRepresentatives(frame presentation.Frame) error {
	for _, host := range hosts {
		key := host.subject.Key
		states, ok := frame.HostStates(key)
		if !ok || states == 0 {
			return fmt.Errorf("widget: compiled host %.32q has no registered states", key)
		}
		for states != 0 {
			state := presentation.State(bits.TrailingZeros64(states))
			if err := host.validateState(frame, state); err != nil {
				return fmt.Errorf("widget: compiled host %.32q state %#x: %w", key, state, err)
			}
			states &= states - 1
		}
	}
	return nil
}

func (host compiledHostSpec) validateState(frame presentation.Frame, state presentation.State) error {
	binding, ok := frame.Lookup(host.subject.Key, state)
	if !ok {
		return errors.New("widget: missing compiled host state")
	}
	style, err := host.defaults.withHostSlotsFor(binding.Slots(presentation.Host), host.subject.Type)
	if err != nil {
		return err
	}
	if host.subject.Type == "switch" {
		// A file-themed Switch registers both states. A standalone binding can
		// still validate a single state without attaching it to a widget.
		other, _ := frame.Lookup(host.subject.Key, state^presentation.Checked)
		return style.validateSwitchBinding(binding, other)
	}
	return nil
}
