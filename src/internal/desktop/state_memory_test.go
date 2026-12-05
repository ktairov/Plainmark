package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"plainmark/internal/session"
	"plainmark/internal/settings"
	"plainmark/internal/workspace"
)

func BenchmarkPersistUnchanged100Tabs(b *testing.B) {
	a, err := New()
	if err != nil {
		b.Fatal(err)
	}
	a.store, err = workspace.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		a.openTab(workspace.Note{Path: fmt.Sprintf("note-%03d.md", i), Title: fmt.Sprintf("Note %d", i), Markdown: "# Note\nBody"}, session.Preview)
	}
	a.persist.writer = settings.NewWriter(filepath.Join(b.TempDir(), "state.json"))
	a.persistState()
	// Stop disk work before measuring the unchanged UI path.
	if err := a.persist.writer.Close(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		a.persistState()
	}
}

func TestUnchangedPersistenceDoesNotAllocate(t *testing.T) {
	a, _ := workspaceApp(t)
	a.persist.writer = settings.NewWriter(filepath.Join(t.TempDir(), "state.json"))
	a.persistState()
	if err := a.persist.writer.Close(); err != nil {
		t.Fatal(err)
	}
	if allocations := testing.AllocsPerRun(100, a.persistState); allocations != 0 {
		t.Fatalf("unchanged state still allocates: %.0f", allocations)
	}
	// A closed queue must not acknowledge a changed snapshot.
	a.preferences.ContentFontSize = 22
	a.persistState()
	if a.persist.queued.matches(a) {
		t.Fatal("closed writer accepted a changed observation")
	}
}

func TestPersistenceObservationTracksChanges(t *testing.T) {
	type change struct {
		name  string
		apply func(*App)
		check func(settings.State) bool
	}
	rootState := func(s settings.State) settings.RootState { return s.Roots[s.Root] }
	changes := []change{
		{"preferences", func(a *App) { a.preferences.ContentFontSize = 22 }, func(s settings.State) bool { return s.Preferences.ContentFontSize == 22 }},
		{"sidebar", func(a *App) { a.nav.visible = false }, func(s settings.State) bool { return !s.SidebarVisible }},
		{"sidebar width", func(a *App) { a.nav.width = 450 }, func(s settings.State) bool { return s.SidebarWidth == 450 }},
		{"split", func(a *App) { a.ratio = 60 }, func(s settings.State) bool { return s.SplitPercent == 60 }},
		{"wrap", func(a *App) { a.wrap = false }, func(s settings.State) bool { return !s.Wrap }},
		{"recent", func(a *App) { a.nav.recent = []string{a.store.Root(), filepath.Join(a.store.Root(), "other")} }, func(s settings.State) bool { return len(s.Recent) == 2 }},
		{"active", func(a *App) { a.session.Active = "a.md" }, func(s settings.State) bool { return rootState(s).Active == "a.md" }},
		{"folder", func(a *App) { a.nav.folder = "folder" }, func(s settings.State) bool { return rootState(s).SelectedFolder == "folder" }},
		{"pin", func(a *App) { a.pinned()["a.md"] = true }, func(s settings.State) bool { return len(rootState(s).Pinned) == 1 }},
		{"expand", func(a *App) { value := true; a.nav.expanded["folder"] = &value }, func(s settings.State) bool { return len(rootState(s).Expanded) == 1 }},
		{"mode", func(a *App) { a.current().Tab.Mode = session.Edit }, func(s settings.State) bool { return rootState(s).Tabs[1].Mode == "edit" }},
		{"preview scroll", func(a *App) { a.current().Scroll.Y = 123 }, func(s settings.State) bool { return rootState(s).Tabs[1].PreviewY == 123 }},
		{"editor scroll", func(a *App) { value := float64(120); a.current().pendingEditorY = &value }, func(s settings.State) bool { return rootState(s).Tabs[1].EditorY == 120 }},
		{"cursor", func(a *App) { a.current().Code.Select(3, 3) }, func(s settings.State) bool { return rootState(s).Tabs[1].CursorColumn == 3 }},
		{"reorder", func(a *App) { a.session.Reorder("b.md", "a.md") }, func(s settings.State) bool { return rootState(s).Tabs[0].Path == "b.md" }},
		{"open tab", func(a *App) {
			a.openTab(workspace.Note{Path: "folder/child.md", Title: "Child", Markdown: "# Child"}, session.Split)
		}, func(s settings.State) bool { return len(rootState(s).Tabs) == 3 }},
		{"close tab", func(a *App) { a.session.Close([]string{"a.md"}); a.cleanupDocs() }, func(s settings.State) bool { return len(rootState(s).Tabs) == 1 }},
		{"window", func(a *App) { a.persist.state.Window.Width = 1440 }, func(s settings.State) bool { return s.Window.Width == 1440 }},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := workspaceApp(t)
			note, err := a.store.Read("b.md")
			if err != nil {
				t.Fatal(err)
			}
			a.openTab(note, session.Preview)
			path := filepath.Join(t.TempDir(), "state.json")
			a.persist.writer = settings.NewWriter(path)
			defer a.persist.writer.Close()
			a.persistState()
			tc.apply(a)
			a.persistState()
			if err := a.persist.writer.Close(); err != nil {
				t.Fatal(err)
			}
			state, err := settings.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.check(state) {
				t.Fatalf("changed state not saved: %+v", state)
			}
		})
	}
}

func TestPersistenceObservationExcludesSettingsPreview(t *testing.T) {
	a, _ := workspaceApp(t)
	path := filepath.Join(t.TempDir(), "state.json")
	a.persist.writer = settings.NewWriter(path)
	defer a.persist.writer.Close()
	a.persistState()
	a.openSettings()
	a.preferences.ContentFontSize = 22
	if !a.persist.queued.matches(a) {
		t.Fatal("temporary settings preview changed persisted inputs")
	}
	a.closeSettings(true)
	a.persistState()
	a.openSettings()
	a.preferences.ContentFontSize = 26
	a.closeSettings(false)
	if !a.persist.queued.matches(a) {
		t.Fatal("cancelled settings differ from queued state")
	}
	if err := a.persist.writer.Close(); err != nil {
		t.Fatal(err)
	}
	state, err := settings.Load(path)
	if err != nil || state.Preferences.ContentFontSize != 22 {
		t.Fatalf("applied settings lost: %+v %v", state, err)
	}
}

func TestPersistenceObservationTracksWorkspaceSwitch(t *testing.T) {
	a, _ := workspaceApp(t)
	oldRoot := a.store.Root()
	path := filepath.Join(t.TempDir(), "state.json")
	a.persist.writer = settings.NewWriter(path)
	defer a.persist.writer.Close()
	a.persistState()
	newRoot := t.TempDir()
	if err := a.load(newRoot); err != nil {
		t.Fatal(err)
	}
	a.persistState()
	if err := a.persist.writer.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := settings.Load(path)
	if err != nil || s.Root != a.store.Root() || s.Root == oldRoot || len(s.Roots[oldRoot].Tabs) != 1 {
		t.Fatalf("workspace switch lost old or new navigation: %+v %v", s, err)
	}
}

func TestPersistenceRetriesEvenWhenObservationIsUnchanged(t *testing.T) {
	a, _ := workspaceApp(t)
	blocker := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocker, "state.json")
	a.persist.writer = settings.NewWriter(path)
	defer a.persist.writer.Close()
	wait := func(success bool) {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case err := <-a.persist.writer.Results:
				if (err == nil) == success {
					return
				}
			case <-timer.C:
				t.Fatal("write did not complete")
			}
		}
	}
	a.persistState()
	wait(false)
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}
	a.persistState() // Unchanged observation: Writer itself must retry.
	wait(true)
	if _, err := settings.Load(path); err != nil {
		t.Fatal(err)
	}
}
