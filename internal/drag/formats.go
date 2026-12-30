package drag

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/dragmeta"
	"github.com/metalgrid/weld/ui"
)

// DefaultLimit bounds the external representation, not the contents of any file.
const DefaultLimit = 16 << 20

const (
	uriListName = "text/uri-list"
	plainName   = "text/plain"
	utf8Name    = "text/plain;charset=utf-8"

	// The native transport reads MIME names with a 256-byte limit including NUL.
	maxMIMEName = 255
)

type mimeKind uint8

const (
	invalidMIME mimeKind = iota
	privateMIME
	fileMIME
	plainMIME
	utf8MIME
	customMIME
)

// Export validates and snapshots only the external representations. Custom
// providers stay lazy, and the private Go value never becomes a provider.
func Export(data ui.DragData) (map[string]func(context.Context, io.Writer) error, error) {
	providers := make(map[string]func(context.Context, io.Writer) error)
	var errs []error
	if len(data.Files) != 0 {
		payload, err := encodeURIList(data.Files)
		if err != nil {
			errs = append(errs, err)
		} else {
			providers[uriListName] = writePayload(payload)
		}
	}
	if data.Text != "" {
		if !utf8.ValidString(data.Text) || strings.IndexByte(data.Text, 0) >= 0 {
			errs = append(errs, errors.New("drag: text is not UTF-8"))
		} else {
			providers[plainName] = writePayload(data.Text)
			providers[utf8Name] = providers[plainName]
		}
	}
	for _, name := range slices.Sorted(maps.Keys(data.MIME)) {
		provide := data.MIME[name]
		switch kindOf(name) {
		case invalidMIME:
			errs = append(errs, fmt.Errorf("drag: invalid MIME name %q", name))
		case customMIME:
			if provide == nil {
				errs = append(errs, fmt.Errorf("drag: nil provider for MIME name %q", name))
			} else {
				providers[name] = provide
			}
		default:
			errs = append(errs, fmt.Errorf("drag: reserved MIME name %q", name))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return providers, nil
}

// Foreign snapshots usable external metadata. It cannot advertise a private value.
func Foreign(formats []string, actions ui.DragAction) ui.DragOffer {
	meta := dragmeta.Metadata{Actions: uint8(actions & (ui.DragCopy | ui.DragMove))}
	for _, name := range formats {
		switch kindOf(name) {
		case fileMIME:
			meta.Files = true
		case plainMIME, utf8MIME:
			meta.Text = true
		case customMIME:
			if meta.MIME == nil {
				meta.MIME = make(map[string]bool)
			}
			meta.MIME[name] = true
		}
	}
	var offer ui.DragOffer
	dragmeta.Set(&offer, meta)
	return offer
}

// Format resolves an external choice to the exact offered name. Built-ins
// prefer explicit UTF-8, then conventional spellings, then lexical order.
func Format(formats []string, choice ui.DropChoice) string {
	if choice.Format == "" || (choice.Action != ui.DragCopy && choice.Action != ui.DragMove) {
		return ""
	}
	if choice.Format != ui.DropFiles && choice.Format != ui.DropText {
		if kindOf(choice.Format) == customMIME && slices.Contains(formats, choice.Format) {
			return choice.Format
		}
		return ""
	}

	var best string
	var rank int
	for _, name := range formats {
		kind := kindOf(name)
		if choice.Format == ui.DropFiles && kind != fileMIME ||
			choice.Format == ui.DropText && kind != plainMIME && kind != utf8MIME {
			continue
		}
		score := 1
		if kind == utf8MIME {
			score += 2
		}
		if name == uriListName || name == plainName || name == utf8Name {
			score++
		}
		if score > rank || (score == rank && name < best) {
			best, rank = name, score
		}
	}
	return best
}

// Decode applies the default byte limit to a selected format.
func Decode(format string, data []byte) (ui.Drop, error) {
	return DecodeLimit(format, data, 0)
}

// DecodeLimit accepts a built-in drop choice or an exact MIME name.
func DecodeLimit(format string, data []byte, limit int64) (ui.Drop, error) {
	if limit == 0 {
		limit = DefaultLimit
	}
	if int64(len(data)) > limit {
		return ui.Drop{}, errors.New("drag: payload exceeds byte limit")
	}
	switch format {
	case ui.DropFiles:
		format = uriListName
	case ui.DropText:
		format = utf8Name
	}
	switch kindOf(format) {
	case fileMIME:
		paths, err := decodeURIList(string(data))
		if err != nil {
			return ui.Drop{}, err
		}
		return ui.Drop{Files: paths}, nil
	case plainMIME, utf8MIME:
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return ui.Drop{}, errors.New("drag: text is not UTF-8")
		}
		return ui.Drop{Text: string(data)}, nil
	case customMIME:
		return ui.Drop{Bytes: bytes.Clone(data)}, nil
	case privateMIME:
		return ui.Drop{}, fmt.Errorf("drag: reserved MIME name %q", format)
	default:
		return ui.Drop{}, fmt.Errorf("drag: invalid MIME name %q", format)
	}
}

func kindOf(name string) mimeKind {
	if len(name) > maxMIMEName || strings.TrimSpace(name) != name || strings.HasSuffix(name, ";") {
		return invalidMIME
	}
	for i := range len(name) {
		if (name[i] < ' ' && name[i] != '\t') || name[i] > '~' {
			return invalidMIME
		}
	}
	mediaType, params, err := mime.ParseMediaType(name)
	if err != nil || !strings.Contains(mediaType, "/") || strings.Contains(mediaType, "*") {
		return invalidMIME
	}
	if mediaType == "application/x-weld" || strings.HasPrefix(mediaType, "application/x-weld-") {
		return privateMIME
	}
	switch mediaType {
	case uriListName:
		return fileMIME
	case plainName:
		charset, present := params["charset"]
		if !present {
			return plainMIME
		}
		if strings.EqualFold(charset, "utf-8") || strings.EqualFold(charset, "utf8") {
			return utf8MIME
		}
	}
	return customMIME
}

func writePayload(payload string) func(context.Context, io.Writer) error {
	return func(ctx context.Context, w io.Writer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.WriteString(w, payload)
		if err == nil && n != len(payload) {
			return io.ErrShortWrite
		}
		return err
	}
}

func encodeURIList(paths []string) (string, error) {
	var list strings.Builder
	const prefix, ending, hex = "file://", "\r\n", "0123456789ABCDEF"
	for i, path := range paths {
		remaining := DefaultLimit - list.Len() - len(prefix) - len(ending)
		if len(path) > remaining {
			return "", uriListTooLarge()
		}
		if !localPath(path) {
			return "", fmt.Errorf("drag: file %d is not an absolute local path", i+1)
		}
		list.WriteString(prefix)
		for j := range len(path) {
			b := path[j]
			if uriUnreserved(b) || b == '/' {
				if remaining < 1 {
					return "", uriListTooLarge()
				}
				list.WriteByte(b)
				remaining--
			} else {
				if remaining < 3 {
					return "", uriListTooLarge()
				}
				list.WriteByte('%')
				list.WriteByte(hex[b>>4])
				list.WriteByte(hex[b&15])
				remaining -= 3
			}
		}
		list.WriteString(ending)
	}
	return list.String(), nil
}

func uriListTooLarge() error {
	return fmt.Errorf("drag: URI list exceeds %d-byte limit", DefaultLimit)
}

func decodeURIList(list string) ([]string, error) {
	var paths []string
	for lineNumber := 1; list != ""; lineNumber++ {
		line, rest, newline := strings.Cut(list, "\n")
		list = rest
		if newline {
			line = strings.TrimSuffix(line, "\r")
		}
		if strings.ContainsAny(line, "\x00\r") {
			return nil, fmt.Errorf("drag: URI list line %d contains a control character", lineNumber)
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		path, err := fileURIPath(line)
		if err != nil {
			return nil, fmt.Errorf("drag: URI list line %d: %w", lineNumber, err)
		}
		paths = append(paths, path)
	}
	if len(paths) == 0 {
		return nil, errors.New("drag: URI list contains no files")
	}
	return paths, nil
}

func fileURIPath(line string) (string, error) {
	scheme, path, ok := strings.Cut(line, ":")
	if !ok || !strings.EqualFold(scheme, "file") {
		return "", errors.New("expected a file URI")
	}
	if authority, present := strings.CutPrefix(path, "//"); present {
		host, _, slash := strings.Cut(authority, "/")
		localhost := len(host) == len("localhost") && strings.EqualFold(host, "localhost")
		if !slash || (host != "" && !localhost) {
			return "", errors.New("expected a local file authority and an absolute path")
		}
		path = authority[len(host):]
	}
	for i := range len(path) {
		b := path[i]
		if !uriUnreserved(b) && !strings.ContainsRune("/!$&'()*+,;=:@%", rune(b)) {
			return "", errors.New("unexpected character in file URI path")
		}
	}
	decoded, err := url.PathUnescape(path)
	if err != nil {
		return "", errors.New("invalid file URI escape")
	}
	if !localPath(decoded) || strings.Count(path, "/") != strings.Count(decoded, "/") {
		return "", errors.New("expected an absolute local path without escaped separators")
	}
	if len(decoded) == len(path) {
		// An unescaped path otherwise retains the whole list, including comments.
		decoded = strings.Clone(decoded)
	}
	return decoded, nil
}

func localPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return false
	}
	for i := range len(path) {
		if path[i] < ' ' || path[i] == 0x7f || path[i] == '\\' {
			return false
		}
	}
	return true
}

func uriUnreserved(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || '0' <= b && b <= '9' ||
		b == '-' || b == '.' || b == '_' || b == '~'
}
