package window

import (
	"context"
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

// open treats an empty name as disabled and uses the context only for startup.
func (opener accessibilityTransportOpener) open(name string, dispatch accessibilityDispatch) (accessibilityTransport, error) {
	if name == "" {
		return nil, nil
	}
	if len(name) > semantics.MaxLabelBytes || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
		return nil, fmt.Errorf("window: invalid accessibility application name (must be UTF-8 without NUL and at most %d bytes)", semantics.MaxLabelBytes)
	}

	ctx, cancel := context.WithTimeout(context.Background(), accessibilityStartupTimeout)
	defer cancel()
	transport, err := opener(ctx, name, dispatch)
	if err != nil {
		return nil, fmt.Errorf("window: open accessibility transport: %w", err)
	}
	return transport, nil
}
