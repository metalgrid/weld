package widget

import (
	"strings"
	"testing"
)

func BenchmarkDocumentLargeEdit(b *testing.B) {
	const line = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"
	text := strings.Repeat(line, (1<<20)/len(line))
	b.Run("middle-splice-undo-redo", func(b *testing.B) {
		var state DocumentState
		state.SetText(text)
		middle := len(text)/2 + 5
		b.ReportAllocs()
		for b.Loop() {
			state.replace(middle, middle, "👩‍💻")
			state.Undo()
			state.Redo()
			state.Undo()
		}
	})

	b.Run("large-normalized-insert", func(b *testing.B) {
		var state DocumentState
		insert := strings.Repeat("a\r\n", 1<<18)
		b.ReportAllocs()
		b.SetBytes(int64(len(insert)))
		for b.Loop() {
			state.replace(0, len(state.Text()), insert)
			state.SetText("")
		}
	})
}

func BenchmarkDocumentHistoryCap(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
	}{
		{name: "edits", size: 1},
		{name: "bytes", size: 1 << 20},
	} {
		b.Run(tc.name, func(b *testing.B) {
			left := strings.Repeat("a", tc.size)
			right := strings.Repeat("b", tc.size)
			var state DocumentState
			state.SetText(right)
			for range documentHistoryEdits {
				state.replace(0, tc.size, left)
				left, right = right, left
			}
			b.ReportAllocs()
			for b.Loop() {
				state.replace(0, tc.size, left)
				left, right = right, left
			}
		})
	}
}
