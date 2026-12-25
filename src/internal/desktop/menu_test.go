package desktop

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"plainmark/internal/session"
)

func menuEntries(items []*mygo.MenuItem) []string {
	var out []string
	for _, item := range items {
		switch {
		case item.Type == mygo.MenuItemSeparator:
			out = append(out, "-")
		case item.ID != "":
			out = append(out, strings.TrimPrefix(item.ID, "plainmark."))
		default:
			out = append(out, string(item.Role))
		}
	}
	return out
}

func menuByID(items []*mygo.MenuItem, id string) *mygo.MenuItem {
	for _, item := range items {
		if item.ID == "plainmark."+id {
			return item
		}
		if found := menuByID(item.Submenu, id); found != nil {
			return found
		}
	}
	return nil
}

func TestNativeMenuStructureAndState(t *testing.T) {
	a, _ := workspaceApp(t)
	want := [][]string{
		{"about", "-", "settings", "-", "services", "-", "hide", "hideOthers", "unhide", "-", "quit"},
		{"new-note", "new-folder", "-", "open-file", "open-folder", "recent-folders", "-", "save", "-", "close-tab"},
		{"undo", "redo", "-", "cut", "copy", "paste", "selectAll", "-", "find", "search-notes"},
		{"view-preview", "view-editor", "view-split", "-", "increase-text-size", "decrease-text-size", "-", "wrap-lines", "toggle-sidebar", "refresh", "toggle-color-mode", "-", "togglefullscreen"},
		{"toggle-pin", "encrypt-selection", "-", "copy-path", "copy-relative-path", "reveal-note", "-", "rename", "move", "-", "delete"},
		{"previous-tab", "next-tab", "-", "close-other-tabs", "close-all-tabs", "-", "minimize", "zoom"},
	}
	template := a.menuTemplateForPlatform("darwin")
	if len(template) != len(want) {
		t.Fatal("wrong top-level menu count")
	}
	for i, group := range template {
		if got := menuEntries(group.Submenu); !slices.Equal(got, want[i]) {
			t.Fatalf("menu %d: %v; want %v", i, got, want[i])
		}
	}
	if !menuByID(template, "save").Disabled || !menuByID(template, "next-tab").Disabled || !menuByID(template, "encrypt-selection").Disabled {
		t.Fatal("clean/single/preview states are not disabled")
	}
	if !menuByID(template, "view-preview").Checked {
		t.Fatal("current mode not checked")
	}
	if menuByID(template, "find").Accelerator != "CmdOrCtrl+F" || menuByID(template, "settings").Accelerator != "CmdOrCtrl+," || menuByID(template, "search-notes").Accelerator != "CmdOrCtrl+K" {
		t.Fatal("shortcuts changed")
	}
	a.pinned()["a.md"] = true
	a.nav.visible = false
	a.appearance.dark = true
	a.preferences.Language = "ru"
	template = a.menuTemplateForPlatform("darwin")
	for id, label := range map[string]string{"toggle-pin": "Открепить", "toggle-sidebar": "Показать боковую панель", "toggle-color-mode": "Дневной режим", "settings": "Настройки…"} {
		if item := menuByID(template, id); item.Label != label {
			t.Fatalf("%s: %q", id, item.Label)
		}
	}
	a.preferences.Language = "en"
	a.openNote("b.md", "")
	a.current().Tab.Mode = session.Edit
	a.current().Code.Select(0, 3)
	template = a.menuTemplateForPlatform("darwin")
	if menuByID(template, "next-tab").Disabled || menuByID(template, "encrypt-selection").Disabled {
		t.Fatal("multi-tab/selection actions remained disabled")
	}
	a.dialogs.settingsOpen = true
	template = a.menuTemplateForPlatform("darwin")
	if !menuByID(template, "rename").Disabled || !menuByID(template, "find").Disabled {
		t.Fatal("document commands remained enabled under a modal")
	}
}

func TestSettingsMenuOnEachPlatform(t *testing.T) {
	for _, platform := range []string{"darwin", "linux", "windows"} {
		t.Run(platform, func(t *testing.T) {
			a, _ := workspaceApp(t)
			a.preferences.Language = "en"
			menus := a.menuTemplateForPlatform(platform)
			var settings *mygo.MenuItem
			count := 0
			for _, group := range menus {
				for _, entry := range group.Submenu {
					if entry.ID != "plainmark.settings" {
						continue
					}
					count++
					settings = entry
					if platform == "darwin" && group.Role != mygo.RoleAppMenu || platform != "darwin" && group.Label != a.menuText("edit") {
						t.Fatalf("settings in wrong menu: %q/%s", group.Label, group.Role)
					}
				}
			}
			if count != 1 || settings.Disabled || settings.Accelerator != "CmdOrCtrl+," {
				t.Fatalf("missing or invalid settings command: count=%d item=%+v", count, settings)
			}
			settings.Click(settings, nil)
			if !a.dialogs.settingsOpen {
				t.Fatal("settings command did not open dialog")
			}
			if !menuByID(a.menuTemplateForPlatform(platform), "settings").Disabled {
				t.Fatal("settings command remains enabled under modal")
			}
		})
	}
}

func TestSettingsPrimaryCommaShortcut(t *testing.T) {
	a, _ := workspaceApp(t)
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyComma)
	if !a.dialogs.settingsOpen {
		t.Fatal("platform primary modifier + comma did not open settings")
	}
	tt.Key(0, ui.KeyEscape)
	a.dialogs.form = &pathForm{operation: formNote}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyComma)
	if a.dialogs.settingsOpen {
		t.Fatal("settings shortcut opened over another modal")
	}
}

func TestSidebarSearchShortcutDoesNotEditNote(t *testing.T) {
	a, _ := workspaceApp(t)
	d := a.current()
	d.Tab.Mode = session.Edit
	a.nav.visible = false
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	if err := tt.Click("Markdown editor"); err != nil {
		t.Fatal(err)
	}
	source := d.Code.Buffer.String()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("Second")
	if !a.nav.visible || a.nav.query != "Second" || d.Code.Buffer.String() != source {
		t.Fatal("primary+K did not focus sidebar search without editing note")
	}
	tt.Key(0, ui.KeyEscape)
	if a.nav.query != "" {
		t.Fatal("Escape did not clear sidebar query")
	}
	d.Tab.Mode = session.Preview
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	if !d.FindOpen || a.nav.query != "" {
		t.Fatal("primary+F did not remain note search")
	}
}

func TestViewModeShortcuts(t *testing.T) {
	a, _ := workspaceApp(t)
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	for _, step := range []struct {
		key  ui.Key
		mode session.Mode
	}{
		{ui.Key2, session.Edit},
		{ui.Key3, session.Split},
		{ui.Key1, session.Preview},
	} {
		tt.Key(ui.Alt, step.key)
		if got := a.current().Tab.Mode; got != step.mode {
			t.Fatalf("shortcut %v set mode %v, want %v", step.key, got, step.mode)
		}
	}
	a.openSettings()
	tt.Frame()
	tt.Key(ui.Alt, ui.Key2)
	if a.current().Tab.Mode != session.Preview {
		t.Fatal("mode shortcut ran behind settings")
	}
}

func TestSidebarContextMenusAndOpenNewTab(t *testing.T) {
	a, _ := workspaceApp(t)
	tt := ui.NewTester(a.view, 1220, 820)
	tt.Frame()
	openMenu := func(target string, want ...string) {
		t.Helper()
		if err := tt.RightClick(target); err != nil {
			t.Fatal(err)
		}
		if a.dialogs.popup == nil {
			t.Fatalf("no context menu for %q", target)
		}
		var got []string
		for _, item := range a.dialogs.popup.items {
			got = append(got, item.label)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("context menu for %q: got %q, want %q", target, got, want)
		}
	}
	openMenu("Second", "Copy path", "Open in new tab", "Pin", "Rename", "Move", "Move to Trash…")
	if err := tt.Click("Pin"); err != nil {
		t.Fatal(err)
	}
	if !a.pinned()["b.md"] {
		t.Fatal("pin action failed")
	}
	openMenu("Second", "Copy path", "Open in new tab", "Unpin", "Rename", "Move", "Move to Trash…")
	tt.Key(0, ui.KeyEscape)
	openMenu("folder", "New note", "New folder", "Rename", "Move", "Move to Trash…")
	tt.Key(0, ui.KeyEscape)
	rootItems := a.pathItems("", true)
	if len(rootItems) != 2 || rootItems[0].label != "New note" || rootItems[1].label != "New folder" {
		t.Fatal("unexpected workspace root actions")
	}
	openMenu("Second", "Copy path", "Open in new tab", "Unpin", "Rename", "Move", "Move to Trash…")
	if err := tt.Click("Open in new tab"); err != nil {
		t.Fatal(err)
	}
	if len(a.session.Tabs) != 2 || a.session.Active != "b.md" {
		t.Fatal("context navigation replaced the current tab")
	}
}

func TestWrapLinesMenuUpdatesEditor(t *testing.T) {
	a, _ := workspaceApp(t)
	a.current().Tab.Mode = session.Edit
	tt := ui.NewTester(a.view, 1000, 700)
	item := menuByID(a.menuTemplate(), "wrap-lines")
	if !item.Checked {
		t.Fatal("wrap is enabled by default")
	}
	item.Click(nil, nil)
	tt.Frame()
	if a.current().Code.SoftWrap || menuByID(a.menuTemplate(), "wrap-lines").Checked {
		t.Fatal("menu did not disable wrapping")
	}
}

func TestRecentFolderSettingsMenus(t *testing.T) {
	a, _ := workspaceApp(t)
	for range 6 {
		if err := a.load(t.TempDir()); err != nil {
			t.Fatal(err)
		}
	}
	history := slices.Clone(a.nav.recent)
	if len(history) != 7 {
		t.Fatalf("opening folders truncated the history: %v", history)
	}
	check := func(count int) {
		t.Helper()
		native := menuByID(a.menuTemplate(), "recent-folders")
		popup := a.folderMenuItems()
		if popup[len(popup)-1].label != a.t("Open folder") {
			t.Fatal("Open folder missing")
		}
		if count == 0 {
			if native != nil || len(popup) != 1 {
				t.Fatal("hidden folders still visible")
			}
			return
		}
		if native == nil || len(native.Submenu) != count || len(popup) != count+2 || !popup[count].separator {
			t.Fatalf("expected %d recent folders in both menus", count)
		}
		for i, path := range history[:count] {
			want := folderMenuPath(path)
			if popup[i].label != want || native.Submenu[i].Label != want {
				t.Fatalf("expected %q at position %d", want, i)
			}
		}
	}
	check(5)
	tt := ui.NewTester(a.view, 880, 620)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	open := func() {
		a.openSettings()
		tt.Frame()
		click("Recent folders")
	}
	open()
	click("Increase")
	check(5)
	click("Apply")
	check(6)
	open()
	click("Unlimited")
	click("Apply")
	check(7)
	open()
	click("Hide")
	click("Cancel")
	check(7)
	open()
	click("Hide")
	click("Apply")
	check(0)
	open()
	click("Limited")
	click("Apply")
	check(6)
}
