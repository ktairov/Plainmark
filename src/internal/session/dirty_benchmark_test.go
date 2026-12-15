package session

import (
	"strings"
	"testing"

	"plainmark/internal/workspace"
)

func BenchmarkDirtyCRLF(b *testing.B) {
	source := strings.Repeat("A line in a Markdown document.\r\n", 32768)
	tab := Tab{Note: workspace.Note{Markdown: source}, Draft: Normalize(source)}
	b.SetBytes(int64(len(source)))
	b.ReportAllocs()
	for b.Loop() {
		if tab.Dirty() {
			b.Fatal("normalized draft differs from original")
		}
	}
}
