package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReplacesTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "note.md")
	if err := os.WriteFile(target, []byte("original"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := Write(target, []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "updated" {
		t.Fatalf("%q %v", data, err)
	}
	info, err := os.Stat(target)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("perm %v %v", info, err)
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, ".*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("leftovers %v %v", leftovers, err)
	}
}

func TestStageCommitReplacesTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "state.json")
	staged, err := Stage(target, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := staged.Write([]byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := staged.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := staged.Commit(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != `{"v":1}` {
		t.Fatalf("%q %v", data, err)
	}
}

func TestStageAbortDiscardsTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "note.md")
	staged, err := Stage(target, 0644)
	if err != nil {
		t.Fatal(err)
	}
	if err := staged.Write([]byte("draft")); err != nil {
		t.Fatal(err)
	}
	staged.Abort()
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("Abort created the target")
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, ".*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("leftovers %v %v", leftovers, err)
	}
}
