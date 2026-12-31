//go:build linux && !android

package picker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/godbus/dbus/v5"
	"github.com/metalgrid/weld/internal/sessionbus"
)

var errFailed = errors.New("picker: selection failed")

const (
	desktopName          = "org.freedesktop.portal.Desktop"
	desktopPath          = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	fileChooserInterface = "org.freedesktop.portal.FileChooser"
	requestInterface     = "org.freedesktop.portal.Request"
	responseSignal       = requestInterface + ".Response"
	busName              = "org.freedesktop.DBus"
	busPath              = dbus.ObjectPath("/org/freedesktop/DBus")
	ownerChangedSignal   = busName + ".NameOwnerChanged"
	startupTimeout       = 5 * time.Second
	closeTimeout         = 500 * time.Millisecond
)

// Pick blocks until the portal responds or ctx is cancelled. Call it on a
// dedicated off-UI goroutine and keep the verified parent valid while it runs.
func Pick(ctx context.Context, parent string, directory bool) (string, error) {
	p := portal{dial: sessionbus.Dial, startupTimeout: startupTimeout, closeTimeout: closeTimeout}
	return p.pick(ctx, parent, directory)
}

type portal struct {
	dial           func(context.Context) (net.Conn, error)
	startupTimeout time.Duration
	closeTimeout   time.Duration
}

func (p portal) pick(ctx context.Context, parent string, directory bool) (string, error) {
	kind, id, ok := strings.Cut(parent, ":")
	if !ok || id == "" || strings.ContainsRune(id, 0) || (kind != "wayland" && kind != "x11") {
		return "", fmt.Errorf("%w: no valid parent window handle", ErrUnavailable)
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("%w: %w", ErrCancelled, err)
	}

	start, cancel := context.WithTimeout(ctx, p.startupTimeout)
	defer cancel()
	path, err := p.run(ctx, start, cancel, parent, directory)
	if cause := ctx.Err(); cause != nil {
		return "", fmt.Errorf("%w: %w", ErrCancelled, cause)
	}
	if err != nil && !errors.Is(err, ErrCancelled) && !errors.Is(err, errFailed) {
		// Do not expose bus addresses, service messages or selection data.
		return "", ErrUnavailable
	}
	return path, err
}

func (p portal) run(ctx, start context.Context, finishStartup context.CancelFunc, parent string, directory bool) (string, error) {
	wire, err := p.dial(start)
	if err != nil {
		return "", fmt.Errorf("connect to session bus: %w", err)
	}
	defer wire.Close()

	b := portalBus{wire: wire}
	if err := b.connect(start); err != nil {
		return "", err
	}
	// The private connection owns the match rules; disconnecting removes them.
	defer b.conn.Close()

	owner, err := b.desktopOwner(start, true)
	if err != nil {
		return "", err
	}
	sender, ok := strings.CutPrefix(b.conn.Names()[0], ":")
	if !ok || sender == "" {
		return "", errors.New("session bus returned an invalid client name")
	}
	token := "weld_" + strings.ReplaceAll(uuid.New().String(), "-", "_")
	request := &portalRequest{
		owner: owner,
		path:  dbus.ObjectPath(string(desktopPath) + "/request/" + strings.ReplaceAll(sender, ".", "_") + "/" + token),
		event: make(chan *dbus.Signal, 1),
	}
	if !request.path.IsValid() {
		return "", errors.New("session bus returned an invalid request path component")
	}
	if err := b.subscribe(start, request); err != nil {
		return "", err
	}

	title := "Open File"
	if directory {
		// Earlier portals can ignore directory and show a file chooser instead.
		var v dbus.Variant
		call := b.conn.Object(owner, desktopPath).CallWithContext(start, "org.freedesktop.DBus.Properties.Get", 0, fileChooserInterface, "version")
		if call.Store(&v) != nil {
			return "", ErrUnavailable
		}
		if version, ok := v.Value().(uint32); !ok || version < 3 {
			return "", ErrUnavailable
		}
		title = "Open Folder"
	}
	options := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(token),
		"modal":        dbus.MakeVariant(true),
		"multiple":     dbus.MakeVariant(false),
		"directory":    dbus.MakeVariant(directory),
	}

	// Once OpenFile is sent, even an interrupted handshake can leave a dialog
	// behind. Close only the predicted request path on the pinned portal owner.
	released := false
	defer func() {
		if !released && b.conn.Connected() {
			b.closeRequest(request, p.closeTimeout)
		}
	}()
	if err := b.open(start, request, parent, title, options); err != nil {
		return "", err
	}
	finishStartup()

	signal, err := b.wait(ctx, request)
	if err != nil {
		return "", err
	}
	if signal.Name == ownerChangedSignal {
		return "", errors.New("portal owner disappeared or changed")
	}
	released = true
	path, err := request.result(signal.Body)
	if err != nil && !errors.Is(err, ErrCancelled) {
		return "", errFailed
	}
	return path, err
}

type portalRequest struct {
	owner      string
	path       dbus.ObjectPath
	event      chan *dbus.Signal
	openSerial atomic.Uint32
}

func (r *portalRequest) result(body []any) (string, error) {
	if len(body) != 2 {
		return "", errors.New("invalid portal response")
	}
	code, codeOK := body[0].(uint32)
	results, resultsOK := body[1].(map[string]dbus.Variant)
	if !codeOK || !resultsOK {
		return "", errors.New("invalid portal response types")
	}
	switch code {
	case 0:
	case 1:
		return "", ErrCancelled
	default:
		return "", fmt.Errorf("portal returned response code %d", code)
	}

	uris, ok := results["uris"].Value().([]string)
	if !ok || len(uris) != 1 {
		return "", errors.New("portal did not return exactly one URI")
	}
	uri, err := url.Parse(uris[0])
	if err != nil {
		return "", errors.New("portal returned a malformed URI")
	}
	if uri.Scheme != "file" || uri.Opaque != "" || uri.User != nil ||
		(uri.Host != "" && !strings.EqualFold(uri.Host, "localhost")) ||
		uri.RawQuery != "" || uri.ForceQuery || strings.Contains(uris[0], "#") ||
		!strings.HasPrefix(uri.Path, "/") || strings.HasPrefix(uri.Path, "//") ||
		strings.ContainsRune(uri.Path, 0) {
		return "", errors.New("portal did not return an absolute local file URI")
	}
	return uri.Path, nil
}
