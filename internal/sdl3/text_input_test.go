package sdl3

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Native text input", func() {
	text := ui.TextInputIntent{Owner: "field", Mode: ui.TextInputText}
	password := ui.TextInputIntent{Owner: "private", Mode: ui.TextInputPassword}
	off := ui.TextInputIntent{}

	It("only clears on same-mode ownership changes and restarts when switching modes", func() {
		var calls []string
		s := textInputSession{
			start: func(mode ui.TextInputMode) error {
				if mode == ui.TextInputPassword {
					calls = append(calls, "start password")
				} else {
					calls = append(calls, "start text")
				}
				return nil
			},
			clear:   func() error { calls = append(calls, "clear"); return nil },
			stop:    func() error { calls = append(calls, "stop"); return nil },
			discard: func() { calls = append(calls, "discard") },
		}
		Expect(s.sync(off)).To(Succeed())
		Expect(s.sync(text)).To(Succeed())
		Expect(s.sync(text)).To(Succeed())
		Expect(s.sync(ui.TextInputIntent{Owner: "other", Mode: ui.TextInputText})).To(Succeed())
		Expect(s.sync(password)).To(Succeed())
		Expect(s.sync(off)).To(Succeed())
		Expect(s.sync(off)).To(Succeed())
		Expect(calls).To(Equal([]string{"discard", "start text", "clear", "discard", "clear", "stop", "discard", "start password", "clear", "stop", "discard"}))
	})

	It("propagates start, cancellation and stop failures without handing input to a new owner", func() {
		startErr, clearErr, stopErr := errors.New("start failed"), errors.New("clear failed"), errors.New("stop failed")
		var start, clear, stop error
		s := textInputSession{
			start:   func(ui.TextInputMode) error { return start },
			clear:   func() error { return clear },
			stop:    func() error { return stop },
			discard: func() {},
		}
		start = startErr
		Expect(s.sync(password)).To(MatchError(startErr))
		Expect(s.current).To(Equal(off))
		start = nil
		Expect(s.sync(text)).To(Succeed())
		clear = clearErr
		Expect(s.sync(ui.TextInputIntent{Owner: "other", Mode: ui.TextInputText})).To(MatchError(clearErr))
		Expect(s.current).To(Equal(text))
		stop = stopErr
		Expect(s.sync(password)).To(And(MatchError(clearErr), MatchError(stopErr)))
		Expect(s.current).To(Equal(text))
		stop = nil
		Expect(s.sync(password)).To(MatchError(clearErr))
		Expect(s.current).To(Equal(off))
	})
})
