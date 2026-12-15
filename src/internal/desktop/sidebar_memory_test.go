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

func TestSidebarModelCacheTracksDependencies(t *testing.T) {
	a, _ := workspaceApp(t)
	previous := a.sidebarRows()
	if allocations := testing.AllocsPerRun(100, func() { a.sidebarRows() }); allocations != 0 {
		t.Fatalf("unchanged model allocates: %.0f", allocations)
	}
	a.session.Active = "b.md"
	if next := a.sidebarRows(); &next[0] != &previous[0] {
		t.Fatal("selecting a note rebuilt the tree model")
	}
	checkRebuilt := func(change func()) []sidebarRow {
		t.Helper()
		change()
		next := a.sidebarRows()
		if &next[0] == &previous[0] {
			t.Fatal("changed dependency did not rebuild model")
		}
		previous = next
		return next
	}
	checkRebuilt(func() { a.nav.query = "Child" })
	checkRebuilt(func() { a.nav.query = "" })
	rows := checkRebuilt(func() { a.pinned()["a.md"] = true })
	if rows[1].key != "pinned:a.md" {
		t.Fatal("pin was not moved into pinned section")
	}
	checkRebuilt(func() { *a.nav.expanded["folder"] = true })
	checkRebuilt(func() { a.snapshot.Notes = append([]workspace.Entry(nil), a.snapshot.Notes...) })
	checkRebuilt(func() { a.snapshot.Folders = append([]workspace.Folder(nil), a.snapshot.Folders...) })
	checkRebuilt(func() { a.nav.revision++ })
	if allocations := testing.AllocsPerRun(100, func() { a.sidebarRows() }); allocations != 0 {
		t.Fatalf("settled rebuilt model allocates: %.0f", allocations)
	}
}

func TestSavingHeadingInvalidatesFilteredSidebar(t *testing.T) {
	a, _ := workspaceApp(t)
	a.nav.query = "Changed title"
	if len(a.sidebarRows()) != 1 { // Workspace root, no matching note.
		t.Fatal("unexpected initial filter match")
	}
	a.current().Code.Buffer.Set("# Changed title\nBody")
	a.flush()
	a.save()
	rows := a.sidebarRows()
	if len(rows) != 2 || rows[1].note.Title != "Changed title" {
		t.Fatal("saving a new heading left filter cache stale")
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
	a.nav.query = "Child"
	tt := ui.NewTester(a.sidebar, 340, 500)
	tt.Frame()
	if !tt.HasText("Child") {
		t.Fatal("filter did not reveal matching descendant")
	}
	if err := tt.Click("folder"); err != nil {
		t.Fatal(err)
	}
	if *a.nav.expanded["folder"] {
		t.Fatal("forced filter expansion changed saved folder state")
	}
	a.nav.query = ""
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
	if *a.nav.expanded["folder"] || a.nav.folder != "folder" {
		t.Fatal("folder row must select without expanding")
	}
	if err := tt.Click("Toggle folder"); err != nil {
		t.Fatal(err)
	}
	if !*a.nav.expanded["folder"] {
		t.Fatal("disclosure did not expand folder")
	}
	tt.Key(0, ui.KeyRight) // Enter the first child of the open folder.
	tt.Key(0, ui.KeyLeft)  // Return to its parent.
	tt.Key(0, ui.KeyLeft)  // Close the parent.
	if *a.nav.expanded["folder"] || tt.HasText("Child") {
		t.Fatal("folder/child keyboard focus or collapse failed")
	}
	tt.Key(0, ui.KeyRight)
	if !tt.HasText("Child") {
		t.Fatal("keyboard did not reopen folder")
	}
}

func TestSidebarRootCollapseLeavesPinnedVisible(t *testing.T) {
	a, root := workspaceApp(t)
	a.pinned()["a.md"] = true
	tt := ui.NewTester(a.sidebar, 340, 500)
	tt.Frame()
	if err := tt.Click(filepath.Base(root)); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("First") || tt.HasText("Second") || !a.nav.collapsed {
		t.Fatal("root collapse must hide the tree but retain pinned notes")
	}
	tt.Key(0, ui.KeyRight)
	if !tt.HasText("Second") {
		t.Fatal("keyboard did not reopen root")
	}
	a.nav.collapsed = true
	a.session.Active = "folder/child.md"
	tt.Frame()
	if !tt.HasText("Child") || a.nav.collapsed {
		t.Fatal("tab selection did not reveal its note")
	}
	if err := tt.Click("Toggle folder"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Child") {
		t.Fatal("manual collapse was undone for the same selected note")
	}
}

func TestSidebarLeavesRoomForDocumentWhenWindowNarrows(t *testing.T) {
	a, _ := workspaceApp(t)
	a.nav.width = 700
	tt := ui.NewTester(a.view, 1360, 820)
	wide, ok := tt.Find("Search notes")
	if !ok {
		t.Fatal("sidebar search is missing")
	}
	tt.SetSize(880, 620)
	narrow, ok := tt.Find("Search notes")
	if !ok || narrow.X+narrow.W > 440 || a.nav.width != 700 {
		t.Fatalf("narrow window did not leave room for the document: %+v, preference %v", narrow, a.nav.width)
	}
	tt.SetSize(1360, 820)
	restored, ok := tt.Find("Search notes")
	if !ok || restored != wide {
		t.Fatalf("sidebar width did not recover: %+v, want %+v", restored, wide)
	}
	tt.ClickAt(700.5, 335)
	tt.Key(0, ui.KeyLeft)
	if a.nav.width >= 700 {
		t.Fatalf("keyboard did not resize the divider: %v", a.nav.width)
	}
}

func BenchmarkSidebarFilter2000Notes(b *testing.B) {
	a, err := New()
	if err != nil {
		b.Fatal(err)
	}
	a.store, err = workspace.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	sidebarManyNotes(a, 2000)
	for i := range a.snapshot.Notes {
		a.snapshot.Notes[i].Headings = []string{"Overview", "Details", "References"}
	}
	a.nav.query = "009"
	b.ReportAllocs()
	for b.Loop() {
		a.buildSidebarRows()
	}
}
