package workspace

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func TestHeadingMetadataDoesNotRetainNoteBody(t *testing.T) {
	source := "# Short title\n\n" + strings.Repeat("x", 1<<20)
	headings := ParseHeadings(source)
	if len(headings) != 1 || headings[0].Text != "Short title" {
		t.Fatal("heading changed")
	}
	start := uintptr(unsafe.Pointer(unsafe.StringData(source)))
	for _, heading := range headings {
		address := uintptr(unsafe.Pointer(unsafe.StringData(heading.Text)))
		if address >= start && address < start+uintptr(len(source)) {
			t.Fatal("small heading still retains the complete Markdown backing string")
		}
	}
	runtime.KeepAlive(source)
}

func BenchmarkHeadingMetadataRetention8MB(b *testing.B) {
	var retained uint64
	b.ReportAllocs()
	for b.Loop() {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		headings := largeNoteHeadings()
		runtime.GC()
		runtime.ReadMemStats(&after)
		if after.HeapAlloc > before.HeapAlloc {
			retained = after.HeapAlloc - before.HeapAlloc
		} else {
			retained = 0
		}
		runtime.KeepAlive(headings)
	}
	b.ReportMetric(float64(retained), "retained-B")
}

func largeNoteHeadings() []Heading {
	return ParseHeadings("# Short title\n\n" + strings.Repeat("x", 8<<20))
}
