package window

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

type accessibilityTransport interface {
	Publish(semantics.Snapshot)
	Close() error
}

// accessibilityDispatch matches semantics.ActionHandoff.Request.
type accessibilityDispatch func(context.Context, ui.ID, semantics.Action) bool

type accessibilityTransportOpener func(context.Context, string, accessibilityDispatch) (accessibilityTransport, error)

const accessibilityStartupTimeout = 2 * time.Second

// ValidateAccessibilityName checks the opt-in name without connecting to a service.
func ValidateAccessibilityName(name string) error {
	if len(name) > semantics.MaxLabelBytes || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("invalid accessibility application name (must be UTF-8 without NUL and at most %d bytes)", semantics.MaxLabelBytes)
	}
	return nil
}

// open treats an empty name as disabled and uses the context only for startup.
func (opener accessibilityTransportOpener) open(name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
	if name == "" {
		return nil, nil
	}
	if err := ValidateAccessibilityName(name); err != nil {
		return nil, fmt.Errorf("window: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), accessibilityStartupTimeout)
	defer cancel()
	transport, err := opener(ctx, name, dispatch)
	if err != nil {
		return nil, fmt.Errorf("window: open accessibility transport: %w", err)
	}
	if transport == nil {
		return nil, errors.New("window: accessibility opener returned no transport")
	}
	return transport, nil
}
