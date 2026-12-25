package desktop

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"plainmark/internal/icons"
	"plainmark/internal/session"
)

func folderMenuPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	rel, err := filepath.Rel(home, path)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	if rel == "." {
		return "~"
	}
	return "~" + string(filepath.Separator) + rel
}

func (a *App) folderMenuItems() []popupItem {
	var folders []popupItem
	if recent, show := a.visibleRecentFolders(); show {
		if len(recent) == 0 {
			folders = append(folders, popupItem{label: a.menuText("noRecentFolders"), disabled: true})
		}
		for _, path := range recent {
			folders = append(folders, popupItem{label: folderMenuPath(path), icon: "folder-open", disabled: a.busy, action: func() { a.switchTo(path) }})
		}
		folders = append(folders, popupItem{separator: true})
	}
	folders = append(folders, popupItem{label: a.t("Open folder"), icon: "folder-open", disabled: a.busy, action: a.chooseFolder})
	return folders
}

func (a *App) toolbar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	left := float32(8)
	if bar.Left > 0 {
		left = max(float32(78), bar.Left+8)
	}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		sidebarIcon := "panel-left-open"
		if a.nav.visible {
			sidebarIcon = "panel-left-close"
		}
		if a.windowButton(c, sidebarIcon, "Toggle sidebar", "toggle-sidebar").Clicked() {
			a.nav.visible = !a.nav.visible
		}
		label := a.t("Open folder")
		if a.store != nil {
			label = filepath.Base(a.store.Root())
		}
		folder := ui.ButtonBase(c).Key("open-folder").Label(a.t("Open folder")).Tooltip(a.t("Open folder")).Height(28).MaxWidth(150).Padding(0, 6).Gap(4).Radius(6).Disabled(a.busy)
		if folder.Hovered() {
			folder.Background(t.SurfaceHover)
		}
		folder.Children(func() {
			ui.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0)
			ui.Icon(c, icons.Get("chevron-down")).Size(13, 13).TextColor(t.TextMuted)
		})
		folder.Role(ui.RoleMenuButton)
		a.bindPopupFunc(folder, "workspace-menu", a.folderMenuItems, false)
		create := a.windowButton(c, "plus", "Create", "create").Role(ui.RoleMenuButton).Disabled(a.busy || a.store == nil)
		a.bindPopup(c, create, "create-menu", []popupItem{
			{label: a.contextText("newNote"), icon: "file-plus-2", action: func() { a.dialogs.form = &pathForm{operation: formNote, path: a.nav.folder} }},
			{label: a.contextText("newFolder"), icon: "folder-plus", action: func() { a.dialogs.form = &pathForm{operation: formFolder, path: a.nav.folder} }},
		}, false)

		d := a.current()
		if a.windowButton(c, "save", "Save", "save").Disabled(a.busy || d == nil || (d != nil && !d.Tab.Dirty())).Clicked() {
			a.save()
		}
		ui.Box(c).Width(1).Height(18).Margin(0, 6).Background(t.Border)
		a.tabs(c)

		if d != nil {
			ui.Row(c).Gap(2).Padding(2).Radius(7).Background(t.Surface).Children(func() {
				for _, mode := range []struct {
					icon, label string
					value       session.Mode
				}{{"eye", "Preview", session.Preview}, {"pencil-line", "Edit", session.Edit}, {"columns-2", "Split", session.Split}} {
					button := a.windowButton(c, mode.icon, mode.label, "mode-"+mode.icon).Selected(d.Tab.Mode == mode.value)
					if d.Tab.Mode == mode.value {
						button.Background(t.Accent.Mix(t.Surface, .84)).TextColor(t.Accent)
					}
					if button.Clicked() {
						a.setViewMode(mode.value)
					}
				}
			})
		}
		themeIcon := "moon"
		if t.Dark {
			themeIcon = "sun"
		}
		if a.windowButton(c, themeIcon, "Toggle color mode", "toggle-color").Clicked() {
			a.toggleColor()
		}
	}).Role(ui.RoleToolbar).Label(a.t("View mode")).Height(max(float32(44), bar.Height)).Shrink(0).FillWidth().Padding(0, max(float32(8), bar.Right), 0, left).Gap(4).DragWindow()
}

// Window chrome uses flat icon buttons.
func (a *App) windowButton(c *ui.Context, icon, label, key string) ui.Element {
	button := ui.ButtonBase(c).Size(28, 28).Padding(6).Radius(6).Label(a.t(label)).Tooltip(a.t(label)).TextColor(c.Theme().TextMuted)
	if key != "" {
		button = button.Key(key)
	}
	if button.Hovered() {
		button.Background(c.Theme().Accent.Mix(c.Theme().Surface, .86)).TextColor(c.Theme().Text)
	}
	button.Children(func() { ui.Icon(c, icons.Get(icon)).Size(16, 16) })
	return button
}

// Interactive tabs consume the title bar's pointer events, so handle their
// double clicks explicitly without turning their drag source into a window drag.
func (a *App) headerDoubleClick(element ui.Element) {
	if element.DoubleClicked() && a.win != nil {
		a.win.ToggleMaximize()
	}
}
