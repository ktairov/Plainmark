package desktop

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"plainmark/internal/locales"
	"plainmark/internal/session"
	"plainmark/internal/settings"
)

var viewModes = [...]struct {
	id, label, accelerator string
	key                    ui.Key
	mode                   session.Mode
}{
	{"preview", "preview", "Alt+1", ui.Key1, session.Preview},
	{"editor", "editor", "Alt+2", ui.Key2, session.Edit},
	{"split", "split", "Alt+3", ui.Key3, session.Split},
}

// menuSignature lists every state the native menu depends on. Comparing it
// avoids reinstalling the menu on unchanged frames; adding menu-affecting
// state means adding a field here.
type menuSignature struct {
	busy             bool
	hasStore         bool
	active           string
	dirty            bool
	tabCount         int
	mode             session.Mode
	sidebarVisible   bool
	contentFontSize  int
	recent           string
	pending          bool
	form             bool
	modalOpen        bool // deleting, crypto, or settings dialog
	cryptoOrSettings bool
	selection        bool
	dark             bool
	language         string
	colorMode        string
	pinned           bool
}

func (a *App) menuSigFor() menuSignature {
	sig := menuSignature{
		busy:             a.busy,
		hasStore:         a.store != nil,
		tabCount:         len(a.session.Tabs),
		mode:             session.Preview,
		sidebarVisible:   a.nav.visible,
		contentFontSize:  a.preferences.ContentFontSize,
		recent:           strings.Join(a.nav.recent, "\x00"),
		pending:          a.dialogs.pending != nil,
		form:             a.dialogs.form != nil,
		modalOpen:        a.dialogs.deleting != nil || a.dialogs.crypto != nil || a.dialogs.settingsOpen,
		cryptoOrSettings: a.dialogs.crypto != nil || a.dialogs.settingsOpen,
		dark:             a.appearance.dark,
		language:         a.language(),
		colorMode:        a.preferences.ColorMode,
	}
	if d := a.current(); d != nil {
		sig.active = d.Tab.Note.Path
		sig.dirty = d.Tab.Dirty()
		sig.mode = d.Tab.Mode
		sig.pinned = a.pinned()[d.Tab.Note.Path]
		for _, s := range d.Code.Selections() {
			if !s.Empty() {
				sig.selection = true
				break
			}
		}
	}
	return sig
}

func (a *App) syncMenu() {
	if a.win == nil {
		return
	}
	sig := a.menuSigFor()
	if sig == a.menuSig {
		return
	}
	a.menuSig = sig
	a.installMenu()
}
func (a *App) menuText(key string) string {
	return locales.Catalog.Format(a.language(), "menu."+key, nil)
}
func (a *App) contextText(key string) string {
	return locales.Catalog.Format(a.language(), "context."+key, nil)
}
func (a *App) menuBlocked() bool {
	return a.busy || a.dialogs.pending != nil || a.dialogs.form != nil || a.dialogs.deleting != nil || a.dialogs.crypto != nil || a.dialogs.settingsOpen
}
func (a *App) menuTemplate() []*mygo.MenuItem {
	return a.menuTemplateForPlatform(runtime.GOOS)
}

func (a *App) menuTemplateForPlatform(goos string) []*mygo.MenuItem {
	d := a.current()
	hasNote := d != nil
	dirty := hasNote && d.Tab.Dirty()
	blocked := a.menuBlocked()
	item := func(id, key, shortcut string, disabled bool, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{ID: "plainmark." + id, Label: a.menuText(key), Accelerator: shortcut, Disabled: disabled, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.update(func() {
				if !a.menuBlocked() {
					a.closePopup()
					fn()
					a.menuSig = menuSignature{} // Restore checkmarks even when reselecting the current mode.
				}
			})
		}}
	}
	newForm := func(op formOperation) func() {
		return func() { a.dialogs.form = &pathForm{operation: op, path: a.nav.folder} }
	}
	recent := []*mygo.MenuItem{}
	for _, path := range a.nav.recent {
		target := path
		entry := item("recent-folder:"+path, "recentFolders", "", blocked, func() { a.switchTo(target) })
		entry.Label = folderMenuPath(path)
		recent = append(recent, entry)
	}
	if len(recent) == 0 {
		recent = append(recent, &mygo.MenuItem{Label: a.menuText("noRecentFolders"), Disabled: true})
	}
	file := []*mygo.MenuItem{
		item("new-note", "newNote", "CmdOrCtrl+N", blocked || a.store == nil, newForm(formNote)),
		item("new-folder", "newFolder", "CmdOrCtrl+Shift+N", blocked || a.store == nil, newForm(formFolder)),
		mygo.Separator(),
		item("open-file", "openFile", "CmdOrCtrl+O", blocked, a.chooseFile),
		item("open-folder", "openFolder", "CmdOrCtrl+Shift+O", blocked, a.chooseFolder),
		{ID: "plainmark.recent-folders", Label: a.menuText("recentFolders"), Submenu: recent, Disabled: blocked},
		mygo.Separator(),
		item("save", "save", "CmdOrCtrl+S", blocked || !dirty, a.save),
		mygo.Separator(),
		item("close-tab", "closeTab", "CmdOrCtrl+W", blocked || !hasNote, func() {
			if d := a.current(); d != nil {
				a.closeTabs([]string{d.Tab.Note.Path})
			}
		}),
	}
	edit := []*mygo.MenuItem{
		{Role: mygo.RoleUndo}, {Role: mygo.RoleRedo}, mygo.Separator(),
		{Role: mygo.RoleCut}, {Role: mygo.RoleCopy}, {Role: mygo.RolePaste}, {Role: mygo.RoleSelectAll}, mygo.Separator(),
		item("find", "find", "CmdOrCtrl+F", blocked || !hasNote, a.find),
		item("search-notes", "searchNotes", "CmdOrCtrl+K", blocked || a.store == nil, func() { a.nav.visible = true; a.nav.searchFocus = true }),
	}
	view := []*mygo.MenuItem{}
	for _, choice := range viewModes {
		entry := item("view-"+choice.id, choice.label, choice.accelerator, blocked || !hasNote, func() {
			if d := a.current(); d != nil {
				d.Tab.Mode = choice.mode
			}
		})
		entry.Type = mygo.MenuItemCheckbox
		entry.Checked = hasNote && d.Tab.Mode == choice.mode
		view = append(view, entry)
	}
	sidebarKey, colorKey := "showSidebar", "nightMode"
	if a.nav.visible {
		sidebarKey = "hideSidebar"
	}
	if a.appearance.dark {
		colorKey = "dayMode"
	}
	view = append(view, mygo.Separator(),
		item("increase-text-size", "increaseTextSize", "CmdOrCtrl+Plus", blocked || a.preferences.ContentFontSize >= settings.MaxContentFontSize, func() { a.changeDocumentTextSize(1) }),
		item("decrease-text-size", "decreaseTextSize", "CmdOrCtrl+-", blocked || a.preferences.ContentFontSize <= settings.MinContentFontSize, func() { a.changeDocumentTextSize(-1) }),
		mygo.Separator(),
		item("toggle-sidebar", sidebarKey, "CmdOrCtrl+B", blocked, func() { a.nav.visible = !a.nav.visible }),
		item("refresh", "refresh", "CmdOrCtrl+R", blocked || a.store == nil, a.refresh),
		item("toggle-color-mode", colorKey, "", blocked, a.toggleColor),
		mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleToggleFullScreen},
	)
	path, pinKey := "", "pin"
	canEncrypt := false
	if hasNote {
		path = d.Tab.Note.Path
		if a.pinned()[path] {
			pinKey = "unpin"
		}
		if d.Tab.Mode != session.Preview {
			selections := d.Code.Selections()
			canEncrypt = len(selections) > 0 && !selections[0].Empty()
		}
	}
	note := []*mygo.MenuItem{
		item("toggle-pin", pinKey, "", blocked || !hasNote, func() { a.pinned()[path] = !a.pinned()[path] }),
		item("encrypt-selection", "encryptSelection", "", blocked || !canEncrypt, a.beginEncrypt),
		mygo.Separator(),
		item("copy-path", "copyPath", "", blocked || !hasNote, func() { a.pathAction(path, false) }),
		item("copy-relative-path", "copyRelativePath", "", blocked || !hasNote, func() { mygo.Clipboard.WriteText(path) }),
		item("reveal-note", "reveal", "", blocked || !hasNote, func() { a.pathAction(path, true) }),
		mygo.Separator(),
		item("rename", "rename", "", blocked || !hasNote, func() { a.dialogs.form = &pathForm{operation: formRename, path: path, value: filepath.Base(path)} }),
		item("move", "move", "", blocked || !hasNote, func() { a.dialogs.form = &pathForm{operation: formMove, path: path} }),
		mygo.Separator(),
		item("delete", "delete", "", blocked || !hasNote, func() { a.askDelete(path) }),
	}
	window := []*mygo.MenuItem{
		item("previous-tab", "previousTab", "Ctrl+Shift+Tab", blocked || len(a.session.Tabs) < 2, func() { a.cycleTab(-1) }),
		item("next-tab", "nextTab", "Ctrl+Tab", blocked || len(a.session.Tabs) < 2, func() { a.cycleTab(1) }),
		mygo.Separator(),
		item("close-other-tabs", "closeOtherTabs", "", blocked || !hasNote || len(a.session.Tabs) < 2, a.closeOtherTabs),
		item("close-all-tabs", "closeAllTabs", "", blocked || len(a.session.Tabs) == 0, func() { a.closeTabs(a.allPaths()) }),
		mygo.Separator(), {Role: mygo.RoleMinimize}, {Role: mygo.RoleZoom},
	}
	settings := item("settings", "settings", "CmdOrCtrl+,", blocked, a.openSettings)
	quit := &mygo.MenuItem{ID: "plainmark.quit", Role: mygo.RoleQuit, Label: a.menuText("quit")}
	app := []*mygo.MenuItem{
		{Role: mygo.RoleAbout}, mygo.Separator(),
		settings, mygo.Separator(),
		{Role: mygo.RoleServices}, mygo.Separator(),
		{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(),
		quit,
	}
	if goos != "darwin" {
		edit = append(edit, mygo.Separator(), settings)
		file = append(file, mygo.Separator(), quit)
	}
	menus := []*mygo.MenuItem{
		{Label: a.menuText("file"), Submenu: file},
		{Label: a.menuText("edit"), Submenu: edit},
		{Label: a.menuText("view"), Submenu: view},
		{Label: a.menuText("note"), Submenu: note},
		{Label: a.menuText("window"), Submenu: window},
	}
	if goos == "darwin" {
		menus = append([]*mygo.MenuItem{{Role: mygo.RoleAppMenu, Submenu: app}}, menus...)
	}
	return menus
}

// closeTabsExcept closes every tab whose note path differs from keep.
func (a *App) closeTabsExcept(keep string) {
	var paths []string
	for _, tab := range a.session.Tabs {
		if tab.Note.Path != keep {
			paths = append(paths, tab.Note.Path)
		}
	}
	a.closeTabs(paths)
}
func (a *App) closeOtherTabs() { a.closeTabsExcept(a.session.Active) }
func (a *App) installMenu() {
	if a.win == nil {
		return
	}
	mygo.App.SetMenu(mygo.NewMenu(a.menuTemplate()))
	title := "Plainmark — Go"
	if d := a.current(); d != nil {
		title = d.Tab.Note.Title + " — Plainmark"
		if d.Tab.Dirty() {
			title = "• " + title
		}
	}
	a.win.SetTitle(title)
}
func (a *App) cycleTab(delta int) {
	if len(a.session.Tabs) == 0 {
		return
	}
	index := 0
	for i, t := range a.session.Tabs {
		if t.Note.Path == a.session.Active {
			index = i
			break
		}
	}
	index = (index + delta + len(a.session.Tabs)) % len(a.session.Tabs)
	a.activate(a.session.Tabs[index].Note.Path)
}
