package desktop

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"plainmark/internal/session"
	"plainmark/internal/workspace"
)

func workspaceApp(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "folder"), 0755); err != nil {
		t.Fatal(err)
	}
	for path, src := range map[string]string{"a.md": "# First\nBody", "b.md": "# Second\nText", "folder/child.md": "# Child\nContent"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a, err := New()
	if err != nil {
		t.Fatal(err)
	}
	a.run = func(fn func()) { fn() }
	if err = a.load(root); err != nil {
		t.Fatal(err)
	}
	return a, root
}

func TestNumberShortcutsFollowTabOrder(t *testing.T) {
	a, _ := workspaceApp(t)
	a.openTab(workspace.Note{Path: "b.md", Title: "Second"}, session.Edit)
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	if err := tt.Click("Markdown editor"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.Key1)
	if a.session.Active != "a.md" {
		t.Fatalf("Cmd+1 selected %q", a.session.Active)
	}
	a.session.Reorder("b.md", "a.md")
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key1)
	if a.session.Active != "b.md" {
		t.Fatalf("Cmd+1 after reordering selected %q", a.session.Active)
	}
	tt.Key(ui.Cmd, ui.Key9)
	if a.session.Active != "b.md" {
		t.Fatalf("Cmd+9 without a ninth tab selected %q", a.session.Active)
	}
}

func TestSidebarClickReplacesAndCommandClickAddsTab(t *testing.T) {
	a, _ := workspaceApp(t)
	first := a.current()
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.session.Tabs) != 1 || a.session.Active != "b.md" || a.docs[first.Tab] != nil {
		t.Fatal("plain click did not replace and release the clean tab")
	}
	if err := tt.ClickWith(ui.Cmd, "First"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.session.Tabs) != 2 || a.session.Active != "a.md" {
		t.Fatal("Cmd-click did not add a tab")
	}
	if err := tt.ClickWith(ui.Cmd, "First"); err != nil {
		t.Fatal(err)
	}
	if len(a.session.Tabs) != 2 {
		t.Fatal("Cmd-click duplicated an existing tab")
	}
	draft := a.current()
	draft.Code.Buffer.Edit(editor.Edit{Start: 0, End: draft.Code.Buffer.Len(), Text: "Unsaved draft"})
	a.nav.query = "Child"
	tt.Frame()
	if err := tt.Click("Child"); err != nil {
		t.Fatal(err)
	}
	if len(a.session.Tabs) != 3 || a.session.Active != "folder/child.md" || draft.Code.Buffer.String() != "Unsaved draft" || a.docs[draft.Tab] != draft {
		t.Fatal("plain navigation lost a dirty tab")
	}
	a.navigateNote("missing.md", "", false)
	if a.session.Active != "folder/child.md" || len(a.session.Tabs) != 3 {
		t.Fatal("failed read removed the current tab")
	}
}
func TestTabsKeepBuffersAndUndo(t *testing.T) {
	a, _ := workspaceApp(t)
	first := a.current()
	first.Tab.Mode = session.Edit
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	if err := tt.Click("Markdown editor"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Type("# First draft\nChanged")
	a.openNote("b.md", "")
	second := a.current()
	second.Tab.Mode = session.Edit
	tt.Frame()
	if err := tt.Click("Markdown editor"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Type("# Second draft\nChanged")
	a.openNote("a.md", "")
	tt.Frame()
	if a.current() != first || !strings.Contains(first.Code.Buffer.String(), "First draft") || !strings.Contains(second.Code.Buffer.String(), "Second draft") {
		t.Fatal("switch lost separate buffers")
	}
	if err := tt.Click("Markdown editor"); err != nil {
		t.Fatal(err)
	}
	tt.Command("undo")
	if first.Code.Buffer.String() != "# First\nBody" {
		t.Fatal("undo history was not retained")
	}
	if !strings.Contains(second.Code.Buffer.String(), "Second draft") {
		t.Fatal("undo modified another tab")
	}
}
func TestGuardCancelDiscardAndSaveAll(t *testing.T) {
	a, root := workspaceApp(t)
	a.current().Code.Buffer.Set("# Draft")
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	a.closeTabs([]string{"a.md"})
	tt.Frame()
	if a.dialogs.pending == nil {
		t.Fatal("dirty close did not ask")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if a.dialogs.pending != nil || a.session.Find("a.md") == nil {
		t.Fatal("cancel closed tab")
	}
	a.closeTabs([]string{"a.md"})
	tt.Frame()
	if err := tt.Click("Save all"); err != nil {
		t.Fatal(err)
	}
	if a.session.Find("a.md") != nil || a.dialogs.pending != nil {
		t.Fatal("save-and-close did not finish")
	}
	data, err := os.ReadFile(filepath.Join(root, "a.md"))
	if err != nil || string(data) != "# Draft" {
		t.Fatalf("save guard: %q %v", data, err)
	}
	a.openNote("b.md", "")
	a.current().Code.Buffer.Set("discard me")
	a.closeTabs([]string{"b.md"})
	tt.Frame()
	if err := tt.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(root, "b.md"))
	if err != nil || string(data) != "# Second\nText" {
		t.Fatal("discard wrote draft")
	}
	if len(a.session.Tabs) != 0 {
		t.Fatal("discard failed to close")
	}
}
func TestRenameRemapsDraftAndPinnedPaths(t *testing.T) {
	a, _ := workspaceApp(t)
	a.openNote("folder/child.md", "")
	d := a.current()
	d.Code.Buffer.Set("# Unsaved child")
	a.pinned()["folder/child.md"] = true
	open := true
	a.nav.expanded["folder"] = &open
	a.nav.folder = "folder"
	a.operation("folder", false, func(w *workspace.Workspace) (workspace.Result, error) { return w.Rename("folder", "renamed") })
	if a.current() != d || d.Tab.Note.Path != "renamed/child.md" || d.Code.Buffer.String() != "# Unsaved child" || !a.pinned()["renamed/child.md"] || a.nav.folder != "renamed" {
		t.Fatal("rename lost draft or paths")
	}
	a.save()
	n, err := a.store.Read("renamed/child.md")
	if err != nil || n.Markdown != "# Unsaved child" {
		t.Fatal(err)
	}
}
func TestExternalChangesAndDeletionKeepDirtyTabs(t *testing.T) {
	a, root := workspaceApp(t)
	first := a.current()
	a.openNote("b.md", "")
	second := a.current()
	second.Code.Buffer.Set("# Local draft")
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("# External clean"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.md"), []byte("# External conflict"), 0600); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	if first.Code.Buffer.String() != "# External clean" {
		t.Fatal("clean tab did not reload")
	}
	if second.Code.Buffer.String() != "# Local draft" || !second.Tab.Conflict {
		t.Fatal("dirty tab lost draft")
	}
	if err := os.Remove(filepath.Join(root, "b.md")); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	if !second.Tab.Removed || second.Tab.Invalid || !second.Tab.Conflict || second.Code.Buffer.String() != "# Local draft" {
		t.Fatal("deletion lost dirty tab")
	}
}
func TestWorkspaceSwitchProtectsDrafts(t *testing.T) {
	a, _ := workspaceApp(t)
	original := a.store.Root()
	a.current().Code.Buffer.Set("unsaved")
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "other.md"), []byte("# Other"), 0600); err != nil {
		t.Fatal(err)
	}
	a.switchTo(other)
	if a.dialogs.pending == nil || a.store.Root() != original {
		t.Fatal("switch did not protect drafts")
	}
	p := a.dialogs.pending
	a.dialogs.pending = nil
	p.action()
	if a.store.Root() == original || a.session.Find("other.md") == nil {
		t.Fatal("confirmed switch failed")
	}
}
func TestFormCreatesAndTrashProtectsDraft(t *testing.T) {
	a, _ := workspaceApp(t)
	a.dialogs.form = &pathForm{operation: formNote, path: "folder", value: "new"}
	a.submitForm()
	if a.current().Tab.Note.Path != "folder/new.md" {
		t.Fatal("new note did not open")
	}
	a.current().Code.Buffer.Set("draft")
	a.askDelete("folder/new.md")
	if a.dialogs.pending == nil {
		t.Fatal("delete did not guard draft")
	}
	p := a.dialogs.pending
	a.dialogs.pending = nil
	p.action()
	if a.dialogs.deleting == nil {
		t.Fatal("trash info missing")
	}
	a.trash = func(path string) error { return os.Rename(path, filepath.Join(t.TempDir(), "trashed.md")) }
	a.deleteConfirmed()
	if a.session.Find("folder/new.md") != nil {
		t.Fatal("trashed tab remained")
	}
}

func TestNavigationReadKeepsChromeStableAndLatestClickWins(t *testing.T) {
	a, _ := workspaceApp(t)
	var queue []func()
	a.run = func(fn func()) { queue = append(queue, fn) }
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	before := append([]byte(nil), tt.Image().Pix...)
	a.navigateNote("b.md", "", false)
	tt.Frame()
	if a.busy || !a.readingNote || a.session.Active != "a.md" {
		t.Fatal("navigation blocked the app or discarded the old document while reading")
	}
	if !bytes.Equal(before, tt.Image().Pix) {
		t.Fatal("pending navigation visibly changed the UI before the read finished")
	}
	a.navigateNote("folder/child.md", "", false)
	if len(queue) != 2 {
		t.Fatal("a second click was blocked while reading")
	}
	queue[1]()
	queue[0]()
	if a.session.Active != "folder/child.md" || len(a.session.Tabs) != 1 || a.readingNote {
		t.Fatal("an older read replaced the latest navigation")
	}
}

func TestNavigationReadCannotReopenClosedTab(t *testing.T) {
	a, _ := workspaceApp(t)
	var queue []func()
	a.run = func(fn func()) { queue = append(queue, fn) }
	a.navigateNote("b.md", "", false)
	a.closeTabs([]string{"a.md"})
	queue[0]()
	if len(a.session.Tabs) != 0 || a.readingNote {
		t.Fatal("an unfinished read reopened a document after Close")
	}
}

func TestRapidNewTabRequestsSurviveEitherCompletionOrder(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%t", reverse), func(t *testing.T) {
			a, _ := workspaceApp(t)
			var queue []func()
			a.run = func(fn func()) { queue = append(queue, fn) }
			a.navigateNote("b.md", "", true)
			a.navigateNote("folder/child.md", "", true)
			if reverse {
				queue[1]()
				if !a.readingNote {
					t.Fatal("another read is still pending")
				}
				queue[0]()
			} else {
				queue[0]()
				if !a.readingNote {
					t.Fatal("another read is still pending")
				}
				queue[1]()
			}
			if len(a.session.Tabs) != 3 || a.session.Find("b.md") == nil || a.session.Active != "folder/child.md" || a.readingNote || a.busy {
				t.Fatal("new-tab request was lost or an older read stole focus")
			}
		})
	}
}

func TestNewTabReadSurvivesLaterNavigationWithoutStealingFocus(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing=%t", existing), func(t *testing.T) {
			a, _ := workspaceApp(t)
			var queue []func()
			a.run = func(fn func()) { queue = append(queue, fn) }
			a.navigateNote("b.md", "", true)
			if existing {
				a.activate("a.md")
			} else {
				a.navigateNote("folder/child.md", "", false)
				queue[1]()
			}
			active := a.session.Active
			queue[0]()
			if a.session.Find("b.md") == nil || a.session.Active != active || a.readingNote {
				t.Fatal("new-tab request was discarded or changed the later selection")
			}
		})
	}
}

func TestDuplicatePendingNewTabRequestsDoNotDuplicateDocuments(t *testing.T) {
	a, _ := workspaceApp(t)
	var queue []func()
	a.run = func(fn func()) { queue = append(queue, fn) }
	a.navigateNote("b.md", "older-anchor", true)
	a.navigateNote("b.md", "latest-anchor", true)
	queue[1]()
	queue[0]()
	if len(a.session.Tabs) != 2 || len(a.docs) != 2 || a.readingNote {
		t.Fatal("duplicate reads produced duplicate tabs or documents")
	}
	if a.current().MD.Anchor != "latest-anchor" {
		t.Fatal("an older duplicate request replaced the latest anchor")
	}
}

func TestWatcherRefreshWaitsForNavigationRead(t *testing.T) {
	a, _ := workspaceApp(t)
	var queue []func()
	a.run = func(fn func()) { queue = append(queue, fn) }
	a.navigateNote("b.md", "", false)
	a.refresh()
	if len(queue) != 1 || !a.refreshNeeded {
		t.Fatal("watcher refresh interrupted a pending navigation")
	}
	queue[0]()
	if a.session.Active != "b.md" || len(queue) != 2 {
		t.Fatal("navigation or deferred watcher refresh was lost")
	}
	queue[1]()
	if a.busy || a.refreshNeeded || a.readingNote {
		t.Fatal("refresh did not finish")
	}
}

func TestCancelledNavigationDoesNotLoseWatcherRefresh(t *testing.T) {
	a, _ := workspaceApp(t)
	var queue []func()
	a.run = func(fn func()) { queue = append(queue, fn) }
	a.navigateNote("b.md", "", false)
	a.refresh()
	a.activate("a.md")
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	if len(queue) != 2 {
		t.Fatal("cancelled navigation left the watcher refresh pending")
	}
	queue[0]()
	queue[1]()
	if a.session.Active != "a.md" || a.busy || a.refreshNeeded || a.readingNote {
		t.Fatal("cancelled read changed the document or prevented refresh")
	}
}

func TestObsoleteReadCannotReplaceNewWorkspace(t *testing.T) {
	a, _ := workspaceApp(t)
	var queue []func()
	a.run = func(fn func()) { queue = append(queue, fn) }
	a.openNote("b.md", "")
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "other.md"), []byte("# Other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.load(other); err != nil {
		t.Fatal(err)
	}
	if len(queue) != 1 {
		t.Fatal("read not queued")
	}
	queue[0]()
	if a.current().Tab.Note.Path != "other.md" || a.session.Find("b.md") != nil || a.busy {
		t.Fatal("obsolete read changed new workspace")
	}
}

func TestFileDragMovesAndTabDragReorders(t *testing.T) {
	a, _ := workspaceApp(t)
	open := true
	a.nav.expanded["folder"] = &open
	if _, err := a.store.CreateFolder("", "destination"); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	source, ok := tt.Find("Child")
	if !ok {
		t.Fatal("missing child row")
	}
	target, ok := tt.Find("destination")
	if !ok {
		t.Fatal("missing destination")
	}
	tt.Press(source.X+source.W/2, source.Y+source.H/2)
	tt.Move(source.X+source.W/2+10, source.Y+source.H/2+10)
	tt.Move(target.X+target.W/2, target.Y+target.H/2)
	tt.Release(target.X+target.W/2, target.Y+target.H/2)
	if _, err := a.store.Read("destination/child.md"); err != nil {
		t.Fatal("file drag did not move", err)
	}
	a.openNote("b.md", "")
	tt.Frame()
	source, ok = tt.Find("Tab Second")
	if !ok {
		t.Fatal("missing second tab")
	}
	target, ok = tt.Find("Tab First")
	if !ok {
		t.Fatal("missing first tab")
	}
	tt.Press(source.X+source.W/2, source.Y+source.H/2)
	tt.Move(source.X+source.W/2+10, source.Y+source.H/2+10)
	tt.Move(target.X+target.W/2, target.Y+target.H/2)
	tt.Release(target.X+target.W/2, target.Y+target.H/2)
	if a.session.Tabs[0].Note.Path != "b.md" {
		t.Fatal("tab reorder failed")
	}
}

func TestConflictSaveCopyDoesNotOverwriteOriginal(t *testing.T) {
	a, root := workspaceApp(t)
	d := a.current()
	d.Code.Buffer.Set("# Local draft")
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("# External"), 0600); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	copyPath := filepath.Join(t.TempDir(), "copy.md")
	a.chooseSave = func(string) (string, error) { return copyPath, nil }
	a.saveCopy(d)
	copy, err := os.ReadFile(copyPath)
	if err != nil || string(copy) != "# Local draft" {
		t.Fatalf("copy: %q %v", copy, err)
	}
	original, err := os.ReadFile(filepath.Join(root, "a.md"))
	if err != nil || string(original) != "# External" || !d.Tab.Conflict || !d.Tab.Dirty() {
		t.Fatal("save copy changed original or discarded draft")
	}
}

func TestOpenWorkspaceWithInvalidMarkdown(t *testing.T) {
	a, root := workspaceApp(t)
	a.openNote("b.md", "")
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.load(root); err != nil {
		t.Fatal(err)
	}
	if len(a.session.Tabs) != 1 || a.session.Active != "b.md" {
		t.Fatal("the readable tab was not restored")
	}
	if len(a.snapshot.Notes) != 2 || len(a.snapshot.InvalidNotes) != 1 || a.snapshot.InvalidNotes[0] != "a.md" {
		t.Fatalf("unexpected index: %+v", a.snapshot)
	}
	a.preferences.Language = "en"
	tt := ui.NewTester(a.view, 880, 620)
	tt.Frame()
	if !tt.HasText("Skipped notes with invalid UTF-8: a.md") {
		t.Fatal("missing invalid-note warning")
	}

	fresh, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := fresh.load(root); err != nil || fresh.session.Active != "b.md" {
		t.Fatalf("folder open did not select a readable note: %v", err)
	}
	if err := fresh.load(filepath.Join(root, "a.md")); !workspace.IsCode(err, "invalidText") {
		t.Fatalf("opening the invalid note directly returned %v", err)
	}
}

func TestRefreshWithInvalidMarkdownPreservesDraftAndUpdatesOtherNotes(t *testing.T) {
	a, root := workspaceApp(t)
	first := a.current()
	a.openNote("b.md", "")
	second := a.current()
	second.Code.Buffer.Set("# Local draft")
	for path, content := range map[string][]byte{"a.md": []byte("# Updated"), "b.md": {0xff}} {
		if err := os.WriteFile(filepath.Join(root, path), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.refresh()
	if first.Code.Buffer.String() != "# Updated" {
		t.Fatal("refresh did not update the readable note")
	}
	if a.session.Find("b.md") != second.Tab || second.Tab.Removed || !second.Tab.Invalid || !second.Tab.Conflict || second.Code.Buffer.String() != "# Local draft" {
		t.Fatal("refresh lost the draft for the invalid note")
	}
	if err := os.WriteFile(filepath.Join(root, "b.md"), []byte("# Repaired"), 0600); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	if len(a.snapshot.InvalidNotes) != 0 || second.Tab.Invalid || !second.Tab.Conflict || second.Code.Buffer.String() != "# Local draft" {
		t.Fatal("refresh did not reindex the repaired note and preserve the draft")
	}
}

func TestDeleteConfirmationCannotCrossWorkspaces(t *testing.T) {
	a, _ := workspaceApp(t)
	other, _ := workspaceApp(t)
	a.askDelete("a.md")
	pending := a.dialogs.deleting
	if pending == nil || !a.menuBlocked() {
		t.Fatal("confirmation must block file opening")
	}
	if err := a.load(other.store.Root()); err != nil {
		t.Fatal(err)
	}
	if a.dialogs.deleting != nil {
		t.Fatal("workspace change kept an old confirmation")
	}
	a.dialogs.deleting = pending
	a.trash = func(path string) error {
		t.Fatalf("stale confirmation attempted to trash %s", path)
		return nil
	}
	a.deleteConfirmed()
}

func TestInvalidOnlyRestoredTabFallsBackAndKeepsPin(t *testing.T) {
	a, root := workspaceApp(t)
	a.pinned()["a.md"] = true
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.load(root); err != nil {
		t.Fatal(err)
	}
	if a.session.Active != "b.md" || !a.pinned()["a.md"] {
		t.Fatal("restoration did not open a readable note and keep the pin")
	}
}

func TestDeleteClosedNoteDoesNotGuardUnrelatedDraft(t *testing.T) {
	a, _ := workspaceApp(t)
	a.current().Code.Buffer.Set("unrelated draft")
	a.askDelete("folder/child.md")
	if a.dialogs.pending != nil || a.dialogs.deleting == nil {
		t.Fatal("confirmation should only guard drafts under the deletion target")
	}
}

func TestConflictActionsFitWithWideSidebar(t *testing.T) {
	a, _ := workspaceApp(t)
	a.preferences.Language = "ru"
	a.nav.width = 800
	a.current().Tab.Conflict = true
	tt := ui.NewTester(a.view, 880, 620)
	tt.Frame()
	for _, label := range []string{"Reload", "Save copy", "Overwrite"} {
		bounds, ok := tt.Find(a.t(label))
		if !ok || bounds.W < 50 || bounds.X+bounds.W > 880 {
			t.Fatalf("conflict action %q does not fit: %+v", label, bounds)
		}
	}
}
