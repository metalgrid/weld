package widget

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
)

type compiledHostSpec struct {
	subject  presentation.SubjectSpec
	defaults Style
}

type compiledHosts []compiledHostSpec

// newCompiledHostBindings registers widget identities and their constructor
// defaults together so reload can validate the effective style of every host.
func newCompiledHostBindings(specs []compiledHostSpec, initial css.Theme) (*presentation.Bindings, error) {
	subjects := make([]presentation.SubjectSpec, len(specs))
	for i, spec := range specs {
		subjects[i] = spec.subject
	}
	hosts := make(compiledHosts, len(specs))
	bindings, err := presentation.NewSubjectsWithValidator(subjects, initial, hosts.validate)
	if err != nil {
		return nil, err
	}
	for i, spec := range specs {
		hosts[i] = compiledHostSpec{
			subject: presentation.SubjectSpec{
				Key:    strings.Clone(spec.subject.Key),
				Type:   strings.Clone(spec.subject.Type),
				States: slices.Clone(spec.subject.States),
			},
			defaults: spec.defaults.clone(),
		}
	}
	return bindings, nil
}

func (hosts compiledHosts) validate(frame presentation.Frame) error {
	var errs []error
	for _, host := range hosts {
		for i := range 1 + len(host.subject.States) {
			var state presentation.State
			if i > 0 {
				state = host.subject.States[i-1]
			}
			if err := host.validateState(frame, state); err != nil {
				errs = append(errs, fmt.Errorf("widget: compiled host %.32q state %#x: %w", host.subject.Key, state, err))
			}
		}
	}
	return errors.Join(errs...)
}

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
	style, err := host.defaults.withHostSlots(binding.Slots(presentation.Host))
	if err != nil {
		return err
	}
	if host.subject.Type == "switch" {
		// IndicatorSize is the minimum track height. Text can make it taller,
		// so layout still checks the final radius after measuring the label.
		return style.validateSwitchTrackHeight(style.IndicatorSize)
	}
	return nil
}
