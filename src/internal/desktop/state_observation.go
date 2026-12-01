package desktop

import (
	"maps"
	"slices"

	"plainmark/internal/session"
	"plainmark/internal/settings"
)

// stateObservation keeps only persistence inputs, never documents or buffers.
// Comparing them is allocation-free; unchanged frames need no JSON snapshot.
type stateObservation struct {
	writer                   *settings.Writer
	preferences              settings.Preferences
	window                   settings.WindowState
	root, active, folder     string
	workspace, sidebar, wrap bool
	width, split             float32
	recent                   []string
	tabs                     []settings.StoredTab
	pinned, expanded         map[string]bool
}

func (a *App) storedTab(tab *session.Tab) settings.StoredTab {
	d := a.docs[tab]
	pos := d.Code.CursorPos()
	y := d.Code.ScrollY()
	if d.pendingEditorY != nil {
		y = *d.pendingEditorY
	}
	return settings.StoredTab{Path: tab.Note.Path, Mode: modeName(tab.Mode), PreviewY: d.Scroll.Y,
		EditorY: y, CursorLine: pos.Line, CursorColumn: pos.Col}
}

func (a *App) storedPreferences() settings.Preferences {
	if a.settingsOpen {
		return a.beforePreferences
	}
	return a.preferences
}

func (a *App) storedRoot() string {
	if a.store != nil {
		return a.store.Root()
	}
	return a.saved.Root
}

func (o *stateObservation) matches(a *App) bool {
	if o.writer != a.writer || o.preferences != a.storedPreferences() || o.window != a.saved.Window ||
		o.root != a.storedRoot() || o.workspace != (a.store != nil) || o.sidebar != a.sidebarVisible ||
		o.width != a.sidebarWidth || o.split != a.ratio || o.wrap != a.wrap || !slices.Equal(o.recent, a.recent) {
		return false
	}
	if a.store == nil {
		return true
	}
	if o.active != a.session.Active || o.folder != a.activeFolder || len(o.tabs) != len(a.session.Tabs) ||
		!maps.Equal(o.pinned, a.pinned()) || !sameExpanded(a.expanded, o.expanded) {
		return false
	}
	for i, tab := range a.session.Tabs {
		if o.tabs[i] != a.storedTab(tab) {
			return false
		}
	}
	return true
}

func (o *stateObservation) record(a *App) {
	o.writer, o.preferences, o.window = a.writer, a.storedPreferences(), a.saved.Window
	o.root, o.workspace = a.storedRoot(), a.store != nil
	o.sidebar, o.width, o.split, o.wrap = a.sidebarVisible, a.sidebarWidth, a.ratio, a.wrap
	clear(o.recent)
	o.recent = append(o.recent[:0], a.recent...)
	clear(o.tabs)
	o.tabs = o.tabs[:0]
	if a.store == nil {
		o.active, o.folder, o.pinned, o.expanded = "", "", nil, nil
		return
	}
	o.active, o.folder = a.session.Active, a.activeFolder
	for _, tab := range a.session.Tabs {
		o.tabs = append(o.tabs, a.storedTab(tab))
	}
	o.pinned = maps.Clone(a.pinned())
	o.expanded = copyExpanded(o.expanded, a.expanded)
}
