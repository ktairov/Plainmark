package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkScan1000Notes(b *testing.B) {
	root := b.TempDir()
	body := []byte("# Note\n\n" + strings.Repeat("A short Markdown paragraph.\n\n", 64))
	for i := range 1000 {
		path := filepath.Join(root, fmt.Sprintf("note-%04d.md", i))
		if err := os.WriteFile(path, body, 0600); err != nil {
			b.Fatal(err)
		}
	}
	w, err := Open(root)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := w.Scan(); err != nil {
			b.Fatal(err)
		}
	}
}
