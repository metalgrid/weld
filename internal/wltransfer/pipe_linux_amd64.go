// Package wltransfer moves Wayland transfer data through owned pipes without
// depending on a display connection or protocol dispatch.
package wltransfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// errPipeLimit indicates that the peer sent more than the permitted byte count.
var errPipeLimit = errors.New("wltransfer: pipe input exceeds the byte limit")

// readPipe owns file, the read end of an os.Pipe. It returns data only after
// EOF and discards it on cancellation or if the peer exceeds limit.
func readPipe(ctx context.Context, file *os.File, limit int64) ([]byte, error) {
	defer file.Close()
	if limit < 0 {
		return nil, fmt.Errorf("wltransfer: negative pipe limit: %w", os.ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("wltransfer: read pipe: %w", err)
	}

	// Calling File.Fd earlier can have put an os.Pipe back into blocking mode.
	// Use SyscallConn to restore nonblocking I/O without disabling it again.
	conn, err := file.SyscallConn()
	if err != nil {
		return nil, fmt.Errorf("wltransfer: access pipe reader: %w", err)
	}
	var flagErr error
	if err := conn.Control(func(fd uintptr) { flagErr = unix.SetNonblock(int(fd), true) }); err != nil {
		return nil, fmt.Errorf("wltransfer: access pipe reader: %w", err)
	}
	if flagErr != nil {
		return nil, fmt.Errorf("wltransfer: make pipe reader nonblocking: %w", flagErr)
	}
	if err := file.SetReadDeadline(time.Time{}); err != nil {
		return nil, fmt.Errorf("wltransfer: enable pipe read cancellation: %w", err)
	}
	defer context.AfterFunc(ctx, func() { _ = file.SetReadDeadline(time.Now()) })()

	data, err := io.ReadAll(io.LimitReader(file, limit))
	if err == nil && int64(len(data)) == limit && ctx.Err() == nil {
		// Check for EOF without adding one to limit, which may be MaxInt64.
		var probe [1]byte
		_, err = io.ReadFull(file, probe[:])
		switch {
		case err == nil:
			err = errPipeLimit
		case errors.Is(err, io.EOF):
			err = nil
		}
	}
	if canceled := ctx.Err(); canceled != nil {
		return nil, fmt.Errorf("wltransfer: read pipe: %w", canceled)
	}
	if errors.Is(err, errPipeLimit) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("wltransfer: read pipe: %w", err)
	}
	return data, nil
}

// writePipe owns fd. The callback runs synchronously and must return writer
// errors and honor ctx for work other than pipe I/O. It must not retain the writer.
func writePipe(ctx context.Context, fd int, write func(context.Context, io.Writer) error) error {
	if fd == 1 || fd == 2 {
		// Go treats EPIPE on stdout and stderr as fatal. A received descriptor
		// can occupy either slot if the corresponding standard stream is closed.
		dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 3)
		_ = unix.Close(fd)
		if err != nil {
			return fmt.Errorf("wltransfer: move pipe writer off standard streams: %w", err)
		}
		fd = dup
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return fmt.Errorf("wltransfer: make pipe writer nonblocking: %w", err)
	}
	// NewFile only registers a Unix descriptor with the poller if it is
	// already nonblocking. File.Write handles partial writes and readiness.
	file := os.NewFile(uintptr(fd), "wayland pipe")
	defer file.Close()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("wltransfer: write pipe: %w", err)
	}
	if err := file.SetWriteDeadline(time.Time{}); err != nil {
		return fmt.Errorf("wltransfer: enable pipe write cancellation: %w", err)
	}
	defer context.AfterFunc(ctx, func() { _ = file.SetWriteDeadline(time.Now()) })()

	// Expose only Write so the producer cannot accidentally switch off polling
	// by calling File.Fd or change the deadline.
	err := write(ctx, struct{ io.Writer }{file})
	if canceled := ctx.Err(); canceled != nil {
		return fmt.Errorf("wltransfer: write pipe: %w", canceled)
	}
	if err != nil {
		return pipeWriteError{err}
	}
	return nil
}

// pipeWriteError keeps producer error text out of logs because that text may
// contain transfer data. Callers can still classify the cause with errors.Is.
type pipeWriteError struct{ cause error }

func (e pipeWriteError) Error() string { return "wltransfer: pipe write failed" }
func (e pipeWriteError) Unwrap() error { return e.cause }
