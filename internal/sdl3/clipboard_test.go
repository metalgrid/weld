package sdl3

import (
	"strings"
	"testing"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/editor"
	. "github.com/onsi/gomega"
)

func TestClipboardRead(t *testing.T) {
	for _, tc := range []struct {
		name, text, nativeError, want, err string
		nilResult                          bool
	}{
		{name: "UTF-8 text", text: "café\n水", want: "café\n水"},
		{name: "empty clipboard"},
		{name: "exact byte limit", text: strings.Repeat("é", editor.ClipboardLimit/2), want: strings.Repeat("é", editor.ClipboardLimit/2)},
		{name: "one byte over limit", text: strings.Repeat("x", editor.ClipboardLimit+1), err: "exceeds"},
		{name: "native failure with empty allocation", nativeError: "private native text", err: "read clipboard"},
		{name: "null pointer", nilResult: true, err: "read clipboard"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			p := &Platform{window: new(sdl.Window)}
			buf := append([]byte(tc.text), 0)
			lastError := "stale native error"
			reads, frees := 0, 0
			api := &clipboardAPI{
				isMainThread: func() bool { return true },
				clearError:   func() bool { lastError = ""; return true },
				getError:     func() *byte { return unsafe.StringData(lastError + "\x00") },
				getText: func() *byte {
					reads++
					g.Expect(lastError).To(BeEmpty())
					lastError = tc.nativeError
					if tc.nilResult {
						return nil
					}
					return &buf[0]
				},
				free: func(ptr unsafe.Pointer) {
					frees++
					g.Expect(ptr == unsafe.Pointer(&buf[0])).To(BeTrue())
					clear(buf)
				},
			}
			got, err := p.readClipboard(api)
			g.Expect(got == tc.want).To(BeTrue(), "read must return the expected independent copy")
			g.Expect(reads).To(Equal(1))
			if tc.nilResult {
				g.Expect(frees).To(BeZero())
			} else {
				g.Expect(frees).To(Equal(1))
			}
			if tc.err == "" {
				g.Expect(err).NotTo(HaveOccurred())
			} else {
				g.Expect(err).To(MatchError(ContainSubstring(tc.err)))
				g.Expect(err.Error()).NotTo(ContainSubstring("private native text"))
			}
		})
	}
}

func TestClipboardWrite(t *testing.T) {
	for _, tc := range []struct {
		name, text, err string
		nativeFailure   bool
		wantCalls       int
	}{
		{name: "UTF-8 text", text: "café\n水", wantCalls: 1},
		{name: "clear with empty text", wantCalls: 1},
		{name: "exact byte limit", text: strings.Repeat("é", editor.ClipboardLimit/2), wantCalls: 1},
		{name: "one byte over limit", text: strings.Repeat("x", editor.ClipboardLimit+1), err: "exceeds"},
		{name: "embedded NUL", text: "left\x00right", err: "NUL"},
		{name: "native failure", text: "private input text", err: "write clipboard", nativeFailure: true, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			p := &Platform{window: new(sdl.Window)}
			calls := 0
			api := &clipboardAPI{
				isMainThread: func() bool { return true },
				setText: func(text string) bool {
					calls++
					g.Expect(text == tc.text).To(BeTrue(), "write must pass the expected text")
					return !tc.nativeFailure
				},
			}
			err := p.writeClipboard(api, tc.text)
			g.Expect(calls).To(Equal(tc.wantCalls))
			if tc.err == "" {
				g.Expect(err).NotTo(HaveOccurred())
			} else {
				g.Expect(err).To(MatchError(ContainSubstring(tc.err)))
				g.Expect(err.Error()).NotTo(ContainSubstring("private input text"))
			}
		})
	}
}

func TestClipboardRejectsClosedPlatformAndWrongThread(t *testing.T) {
	g := NewWithT(t)
	mainThread := &clipboardAPI{isMainThread: func() bool { return true }}
	closed := &Platform{}
	_, err := closed.readClipboard(mainThread)
	g.Expect(err).To(MatchError(ContainSubstring("closed")))
	g.Expect(closed.writeClipboard(mainThread, "")).To(MatchError(ContainSubstring("closed")))

	wrongThread := &clipboardAPI{isMainThread: func() bool { return false }}
	open := &Platform{window: new(sdl.Window)}
	_, err = open.readClipboard(wrongThread)
	g.Expect(err).To(MatchError(ContainSubstring("main thread")))
	g.Expect(open.writeClipboard(wrongThread, "")).To(MatchError(ContainSubstring("main thread")))
}
