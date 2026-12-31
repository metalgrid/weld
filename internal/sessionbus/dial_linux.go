//go:build linux && !android

// Package sessionbus connects desktop adapters to a local session bus.
package sessionbus

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Dial only dials local Unix addresses. It never autolaunches a bus.
func Dial(ctx context.Context) (net.Conn, error) {
	dialer := net.Dialer{}
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if address == "" {
		if runtime := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(runtime) {
			return dialer.DialContext(ctx, "unix", filepath.Join(runtime, "bus"))
		}
		return nil, errors.New("no session bus address")
	}

	var dialErr error
	for candidate := range strings.SplitSeq(address, ";") {
		if socket := unixSocket(candidate); socket != "" {
			conn, err := dialer.DialContext(ctx, "unix", socket)
			if err == nil {
				return conn, nil
			}
			dialErr = err
		}
	}
	if dialErr != nil {
		return nil, dialErr
	}
	return nil, errors.New("no supported Unix session bus address")
}

func unixSocket(address string) string {
	fields, ok := strings.CutPrefix(address, "unix:")
	if !ok {
		return ""
	}
	var socket string
	for pair := range strings.SplitSeq(fields, ",") {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || (key != "path" && key != "abstract") {
			continue
		}
		name, err := url.PathUnescape(value)
		if err != nil || name == "" || strings.ContainsRune(name, 0) || socket != "" {
			return ""
		}
		if key == "abstract" {
			socket = "@" + name
		} else if filepath.IsAbs(name) {
			socket = name
		} else {
			return ""
		}
	}
	return socket
}
