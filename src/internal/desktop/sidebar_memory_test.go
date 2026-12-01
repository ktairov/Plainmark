package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"plainmark/internal/workspace"
)

func sidebarManyNotes(a *App, count int) {
	a.snapshot.Notes = make([]workspace.Entry, count)
	for i := range a.snapshot.Notes {
		a.snapshot.Notes[i] = workspace.Entry{Path: fmt.Sprintf("note-%05d.md", i), Title: fmt.Sprintf("Note %05d", i)}
	}
	a.snapshot.Folders = nil
}

func BenchmarkSidebar2000Notes(b *testing.B) {
	a, err := New()
	if err != nil {
		b.Fatal(err)
	}
	a.store, err = workspace.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	sidebarManyNotes(a, 2000)
	tt := ui.NewTester(a.sidebar, 340, 760)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
	b.ReportMetric(float64(len(tt.Texts())), "text-nodes")
}

func TestSidebarBuildsOnlyVisibleNotes(t *testing.T) {
	a, root := workspaceApp(t)
	sidebarManyNotes(a, 2000)
	if err := os.WriteFile(filepath.Join(root, "note-01999.md"), []byte("# Last note"), 0600); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.sidebar, 340, 760)
	tt.Frame()
	if count := len(tt.Texts()); count > 150 {
		t.Fatalf("sidebar built offscreen notes: %d texts", count)
	}
	if _, ok := tt.Find("Note 01999"); ok {
		t.Fatal("distant note built before scrolling")
	}
	tt.Scroll(180, 400, 0, 100000)
	tt.Frame()
	if _, ok := tt.Find("Note 01999"); !ok {
		t.Fatal("distant note not built after scrolling")
	}
	if count := len(tt.Texts()); count > 150 {
		t.Fatalf("scrolling retained too many rendered notes: %d texts", count)
	}
	if err := tt.Click("Note 01999"); err != nil {
		t.Fatal(err)
	}
	if a.session.Active != "note-01999.md" {
		t.Fatal("distant virtual note did not open")
	}
}

func TestSidebarKeyboardMovesAcrossViewport(t *testing.T) {
	a, _ := workspaceApp(t)
	sidebarManyNotes(a, 200)
	tt := ui.NewTester(a.sidebar, 340, 300)
	tt.Frame()
	if err := tt.Click("Note 00000"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 35; i++ {
		tt.Key(0, ui.KeyDown)
	}
	r, ok := tt.Find("Note 00035")
	if !ok || r.H == 0 {
		t.Fatalf("keyboard focus did not reveal distant row: %+v", r)
	}
}

func TestSidebarFilteringPreservesCollapsedFolders(t *testing.T) {
	a, _ := workspaceApp(t)
	a.query = "Child"
	tt := ui.NewTester(a.sidebar, 340, 500)
	tt.Frame()
	if !tt.HasText("Child") {
		t.Fatal("filter did not reveal matching descendant")
	}
	if err := tt.Click("folder"); err != nil {
		t.Fatal(err)
	}
	if *a.expanded["folder"] {
		t.Fatal("forced filter expansion changed saved folder state")
	}
	a.query = ""
	tt.Frame()
	if tt.HasText("Child") {
		t.Fatal("clearing filter lost collapsed folder state")
	}
}

func TestSidebarFolderKeyboardNavigation(t *testing.T) {
	a, _ := workspaceApp(t)
	tt := ui.NewTester(a.sidebar, 340, 500)
	tt.Frame()
	if err := tt.Click("folder"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight) // Enter the first child of the open folder.
	tt.Key(0, ui.KeyLeft)  // Return to its parent.
	tt.Key(0, ui.KeyLeft)  // Close the parent.
	if *a.expanded["folder"] || tt.HasText("Child") {
		t.Fatal("folder/child keyboard focus or collapse failed")
	}
	tt.Key(0, ui.KeyRight)
	if !tt.HasText("Child") {
		t.Fatal("keyboard did not reopen folder")
	}
}
