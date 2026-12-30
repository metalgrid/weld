package wltransfer

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/metalgrid/weld/internal/editor"
	"golang.org/x/sys/unix"
)

const (
	selectionUTF8  = "text/plain;charset=utf-8"
	selectionPlain = "text/plain"

	// A paste on the event-loop thread must not wait indefinitely for a peer.
	selectionTimeout = time.Second
	// Do not queue send FDs behind a reader that may never drain its pipe.
	selectionWriterLimit = 4
	// A compositor can silently reject set_selection without cancelling its source.
	selectionSourceLimit = 8
)

// selection owns the selection offer and clipboard sources for one data device.
// Its zero value is ready to use. All methods run on the wire's owner thread;
// pipe writers never access the wire or mutate selection state.
type selection struct {
	offer uintptr
	mime  string
	echo  string

	optimistic uintptr
	sources    map[uintptr]selectionSource
	markerBase string
	generation uint64
	writers    chan struct{}
}

type selectionSource struct {
	text   string
	marker string
	ctx    context.Context
	cancel context.CancelFunc
}

func (s *selection) read(w *wire) (string, error) {
	if s.optimistic != 0 {
		return s.sources[s.optimistic].text, nil
	}
	if s.echo != "" {
		// Waiting for our own source.send would block its dispatch on this thread.
		for _, source := range s.sources {
			if source.marker == s.echo {
				return source.text, nil
			}
		}
		return "", errors.New("wltransfer: clipboard selection source is no longer available")
	}
	if s.offer == 0 {
		return "", errors.New("wltransfer: no clipboard selection")
	}
	if s.mime == "" {
		return "", errors.New("wltransfer: clipboard selection does not offer text")
	}

	r, writer, err := os.Pipe()
	if err != nil {
		return "", fmt.Errorf("wltransfer: open clipboard pipe: %w", err)
	}
	// libwayland duplicates the descriptor while marshalling receive.
	w.request(s.offer, 1, uintptr(unsafe.Pointer(unsafe.StringData(s.mime+"\x00"))), writer.Fd())
	_ = writer.Close()
	if err := w.flush(); err != nil {
		_ = r.Close()
		return "", fmt.Errorf("wltransfer: receive clipboard: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), selectionTimeout)
	defer cancel()
	data, err := readPipe(ctx, r, editor.ClipboardLimit)
	if err != nil {
		return "", fmt.Errorf("wltransfer: receive clipboard: %w", err)
	}
	text := string(data)
	if err := s.validate(text); err != nil {
		return "", err
	}
	return text, nil
}

func (s *selection) write(w *wire, manager, device, serial uintptr, text string) error {
	if serial == 0 || serial > math.MaxUint32 {
		return errors.New("wltransfer: clipboard requires an input serial")
	}
	if _, ok := w.watched[device]; !ok {
		return errors.New("wltransfer: no owned clipboard data device")
	}
	if err := s.validate(text); err != nil {
		return err
	}
	if len(s.sources) >= selectionSourceLimit {
		return errors.New("wltransfer: too many pending clipboard sources")
	}

	proxy, err := w.create(manager, 0, "wl_data_source", 3, 0)
	if err != nil {
		return fmt.Errorf("wltransfer: create clipboard source: %w", err)
	}
	if s.markerBase == "" {
		s.markerBase = "application/x-weld-selection-" + rand.Text() + "-"
	}
	s.generation++
	marker := s.markerBase + strconv.FormatUint(s.generation, 10)
	for _, mime := range []string{selectionUTF8, selectionPlain, marker} {
		w.request(proxy, 0, uintptr(unsafe.Pointer(unsafe.StringData(mime+"\x00")))) // offer
	}
	w.request(device, 1, proxy, serial) // set_selection
	if err := w.flush(); err != nil {
		w.destroy(proxy, 1)
		return fmt.Errorf("wltransfer: set clipboard selection: %w", err)
	}

	if s.sources == nil {
		s.sources = make(map[uintptr]selectionSource)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.sources[proxy] = selectionSource{strings.Clone(text), marker, ctx, cancel}
	// Flush does not acknowledge ownership. Keep older sources serving their
	// own text until cancelled; a stale serial can leave the old owner in place.
	s.optimistic = proxy
	return nil
}

// changed takes ownership of a watched selection offer, not a drag offer.
// The next selection event supersedes any optimistic local paste.
func (s *selection) changed(w *wire, offer uintptr, formats []string) {
	if s.offer != offer {
		w.destroy(s.offer, 2)
	}
	s.offer, s.mime, s.echo, s.optimistic = offer, "", "", 0
	if offer == 0 {
		return
	}
	switch {
	case slices.Contains(formats, selectionUTF8):
		s.mime = selectionUTF8
	case slices.Contains(formats, selectionPlain):
		s.mime = selectionPlain
	}
	// Core Wayland does not identify the source of a selection offer. Our
	// marker distinguishes echoed generations, including ones already cancelled.
	if s.markerBase != "" {
		for _, format := range formats {
			if strings.HasPrefix(format, s.markerBase) {
				s.echo = format
				break
			}
		}
	}
}

func (s *selection) event(w *wire, proxy uintptr, opcode uint32, args arguments) bool {
	source, owned := s.sources[proxy]
	if !owned {
		return false
	}
	switch opcode {
	case 1: // send
		s.send(source, args)
	case 2: // cancelled
		source.cancel()
		delete(s.sources, proxy)
		if s.optimistic == proxy {
			s.optimistic = 0
		}
		w.destroy(proxy, 1)
	}
	return true
}

func (s *selection) send(source selectionSource, args arguments) {
	slot, kind := args.slot(1)
	if kind != 'h' || *(*int32)(slot) < 0 {
		return
	}
	fd := int(*(*int32)(slot))
	mime, ok := args.text(0, len(selectionUTF8)+1)
	if !ok || (mime != selectionUTF8 && mime != selectionPlain) {
		_ = unix.Close(fd)
		return
	}
	if s.writers == nil {
		s.writers = make(chan struct{}, selectionWriterLimit)
	}
	writers := s.writers
	select {
	case writers <- struct{}{}:
		ctx, cancel := context.WithTimeout(source.ctx, selectionTimeout)
		go func() {
			defer func() { <-writers }()
			defer cancel()
			// There is no protocol reply for a failed send; writePipe closes the FD.
			_ = writePipe(ctx, fd, func(_ context.Context, w io.Writer) error {
				_, err := io.WriteString(w, source.text)
				return err
			})
		}()
	default:
		_ = unix.Close(fd)
	}
}

func (s *selection) close(w *wire) {
	s.changed(w, 0, nil)
	for proxy, source := range s.sources {
		source.cancel()
		w.destroy(proxy, 1)
	}
	clear(s.sources)
}

func (*selection) validate(text string) error {
	switch {
	case len(text) > editor.ClipboardLimit:
		return errors.New("wltransfer: clipboard text exceeds the byte limit")
	case strings.ContainsRune(text, '\x00'):
		return errors.New("wltransfer: clipboard text contains NUL")
	case !utf8.ValidString(text):
		return errors.New("wltransfer: clipboard text is not UTF-8")
	default:
		return nil
	}
}
