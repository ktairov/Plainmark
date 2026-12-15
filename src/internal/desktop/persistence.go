package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sort"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"
	"plainmark/internal/session"
	"plainmark/internal/settings"
	"plainmark/internal/workspace"
)

func (a *App) rememberRoot() {
	if a.store == nil {
		return
	}
	r := settings.RootState{Tabs: []settings.StoredTab{}, Active: a.session.Active, SelectedFolder: a.nav.folder}
	for _, tab := range a.session.Tabs {
		r.Tabs = append(r.Tabs, a.storedTab(tab))
	}
	for p, on := range a.pinned() {
		if on {
			r.Pinned = append(r.Pinned, p)
		}
	}
	sort.Strings(r.Pinned)
	for p, open := range a.nav.expanded {
		if *open {
			r.Expanded = append(r.Expanded, p)
		}
	}
	sort.Strings(r.Expanded)
	a.persist.state.Roots[a.store.Root()] = r
}
func (a *App) captureState() ([]byte, error) {
	a.rememberRoot()
	a.persist.state.Version = settings.StateVersion
	a.persist.state.Preferences = a.preferences
	if a.dialogs.settingsOpen {
		a.persist.state.Preferences = a.dialogs.beforePreferences
	}
	a.persist.state.Recent = append([]string(nil), a.nav.recent...)
	if a.store != nil {
		a.persist.state.Root = a.store.Root()
	}
	a.persist.state.SidebarVisible, a.persist.state.SidebarWidth, a.persist.state.SplitPercent, a.persist.state.Wrap = a.nav.visible, a.nav.width, a.ratio, a.wrap
	return json.MarshalIndent(a.persist.state, "", "  ")
}
func (a *App) persistState() {
	if a.persist.writer == nil || a.persist.queued.matches(a) {
		return
	}
	data, err := a.captureState()
	if err != nil {
		a.settingsStatus(err.Error())
		return
	}
	if a.persist.writer.Queue(data) {
		// This records accepted work, not a successful disk write. Writer
		// retains and retries the latest snapshot until it is saved.
		a.persist.queued.record(a)
	}
}
func (a *App) readState(path string) error {
	s, err := settings.Load(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	a.persist.state = s
	a.persist.queued = stateObservation{}
	a.persist.windowLoaded = err == nil
	a.preferences = s.Preferences
	a.nav.recent = append([]string(nil), s.Recent...)
	a.nav.visible, a.nav.width, a.ratio, a.wrap = s.SidebarVisible, s.SidebarWidth, s.SplitPercent, s.Wrap
	for root, r := range s.Roots {
		pins := map[string]bool{}
		for _, p := range r.Pinned {
			pins[p] = true
		}
		a.nav.pins[root] = pins
	}
	return nil
}
func (a *App) watchStateWrites() {
	writer := a.persist.writer
	if writer == nil {
		return
	}
	a.run(func() {
		for err := range writer.Results {
			a.update(func() {
				if err != nil {
					a.settingsStatus(err.Error())
				} else if a.status.kind == statusSettings {
					a.status = appStatus{}
				}
			})
		}
	})
}
func (a *App) windowOptions() mygo.WindowOptions {
	b := a.persist.state.Window
	return mygo.WindowOptions{Title: "Plainmark", Width: b.Width, Height: b.Height, StateKey: "main", MinWidth: settings.MinWindowWidth, MinHeight: settings.MinWindowHeight, TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 44, TrafficLightPosition: &mygo.Point{X: 12, Y: 14}}
}

// MyGo captures settled normal bounds and window mode before OnQuit. Keep its
// state in the same atomic writer as the session, flushed by OnQuit afterwards.
func (a *App) LoadWindowStates() (map[string]mygo.WindowState, error) {
	if !a.persist.windowLoaded {
		return nil, nil
	}
	return map[string]mygo.WindowState{"main": mygo.WindowState(a.persist.state.Window)}, nil
}
func (a *App) SaveWindowStates(states map[string]mygo.WindowState) error {
	if state, ok := states["main"]; ok {
		a.persist.state.Window = settings.WindowState(state)
		a.persist.windowLoaded = true
		a.persistState()
	}
	return nil
}
func (a *App) requestQuit() {
	a.update(func() {
		if a.busy {
			return
		}
		a.guard(nil, func() { a.closeAllowed = true; a.persistState(); mygo.App.Quit() })
		if !a.closeAllowed && a.dialogs.pending != nil && a.win != nil && !a.win.IsVisible() {
			a.win.Show()
		}
	})
}
func (a *App) pumpFiles() {
	if a.win == nil || a.readingNote || a.menuBlocked() || len(a.pendingFiles) == 0 {
		return
	}
	path := a.pendingFiles[0]
	a.pendingFiles = a.pendingFiles[1:]
	a.openAbsolute(path)
}

type loadedWorkspace struct {
	store     *workspace.Workspace
	snapshot  workspace.Snapshot
	initial   *workspace.Note
	rootState settings.RootState
	hasState  bool
	notes     map[string]workspace.Note
	explicit  bool
}

func prepareWorkspace(path string, roots map[string]settings.RootState) (loadedWorkspace, error) {
	w, s, n, err := resolveInitial(path)
	if err != nil {
		return loadedWorkspace{}, err
	}
	state, ok := roots[w.Root()]
	info, err := os.Stat(path)
	if err != nil {
		return loadedWorkspace{}, err
	}
	loaded := loadedWorkspace{store: w, snapshot: s, initial: n, rootState: state, hasState: ok, notes: map[string]workspace.Note{}, explicit: !info.IsDir()}
	if ok {
		for _, t := range state.Tabs {
			note, err := w.Read(t.Path)
			if errors.Is(err, os.ErrNotExist) || workspace.IsCode(err, "invalidText") {
				continue
			}
			if err != nil {
				return loadedWorkspace{}, fmt.Errorf("restore %s: %w", t.Path, err)
			}
			loaded.notes[t.Path] = note
		}
	}
	return loaded, nil
}
func (a *App) restoreRoot(loaded loadedWorkspace) {
	skippedInvalidTab := false
	if loaded.hasState {
		for _, tab := range loaded.rootState.Tabs {
			note, ok := loaded.notes[tab.Path]
			if !ok {
				skippedInvalidTab = skippedInvalidTab || slices.Contains(loaded.snapshot.InvalidNotes, tab.Path)
				continue
			}
			mode, _ := session.ParseMode(tab.Mode)
			d := a.openTab(note, mode)
			d.Scroll.Y = tab.PreviewY
			d.Code.GoTo(editor.Pos{Line: tab.CursorLine, Col: tab.CursorColumn})
			y := tab.EditorY
			d.pendingEditorY = &y
		}
		if a.session.Find(loaded.rootState.Active) != nil {
			a.activate(loaded.rootState.Active)
		}
		folders := map[string]bool{}
		for _, f := range loaded.snapshot.Folders {
			folders[f.Path] = true
		}
		for _, p := range loaded.rootState.Expanded {
			if folders[p] {
				open := true
				a.nav.expanded[p] = &open
			}
		}
		if folders[loaded.rootState.SelectedFolder] {
			a.nav.folder = loaded.rootState.SelectedFolder
		}
		known := map[string]bool{}
		for _, n := range loaded.snapshot.Notes {
			known[n.Path] = true
		}
		for _, path := range loaded.snapshot.InvalidNotes {
			known[path] = true
		}
		pins := map[string]bool{}
		for _, p := range loaded.rootState.Pinned {
			if known[p] {
				pins[p] = true
			}
		}
		a.nav.pins[loaded.store.Root()] = pins
	}
	if loaded.initial != nil && (loaded.explicit || !loaded.hasState || (skippedInvalidTab && len(a.session.Tabs) == 0)) {
		a.openTab(*loaded.initial, session.Preview)
	}
}
func (a *App) rootStates() map[string]settings.RootState {
	a.rememberRoot()
	return maps.Clone(a.persist.state.Roots)
}
