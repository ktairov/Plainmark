package desktop

import (
	"context"
	"path/filepath"

	"github.com/egoist/mygo"

	"plainmark/internal/session"
	"plainmark/internal/workspace"
)

func (a *App) switchTo(path string) {
	a.guard(nil, func() {
		old := a.watcher
		watchEnabled := a.win != nil
		roots := a.rootStates()
		a.async(func() (func(), error) {
			loaded, err := prepareWorkspace(path, roots)
			if err != nil {
				return nil, err
			}
			var watch *workspace.Watcher
			if watchEnabled {
				watch, err = loaded.store.Watch(context.Background())
				if err != nil {
					return nil, err
				}
			}
			if old != nil {
				old.Close()
			}
			return func() { a.applyWorkspace(loaded); a.attachWatch(loaded.store, watch) }, nil
		})
	})
}
func (a *App) openAbsolute(path string) {
	full, err := filepath.Abs(path)
	if err != nil {
		a.plainStatus(err.Error())
		return
	}
	if a.store != nil {
		rel, err := filepath.Rel(a.store.Root(), full)
		rel = filepath.ToSlash(rel)
		if err == nil && workspace.ValidateRelative(rel, false) == nil {
			a.openNote(rel, "")
			return
		}
	}
	a.switchTo(full)
}
func (a *App) openNote(path, anchor string) {
	a.navigateNote(path, anchor, true)
}
func (a *App) navigateNote(path, anchor string, newTab bool) {
	if a.busy || a.store == nil {
		return
	}
	a.cancelReplacementReads()
	if t := a.session.Find(path); t != nil {
		a.flush()
		a.activate(path)
		if anchor != "" {
			a.docs[t].MD.Anchor = anchor
			a.docs[t].MD.AnchorVersion++
		}
		return
	}
	a.flush()
	previous := a.current()
	w := a.store
	epoch, version := a.epoch, a.navigationVersion
	request := &noteRead{newTab: newTab}
	if a.noteReads == nil {
		a.noteReads = map[*noteRead]struct{}{}
	}
	a.noteReads[request] = struct{}{}
	a.readingNote = true
	// Reading a note must not disable and dim the toolbar/tree for one frame.
	// Keep the old document interactive until the latest requested read finishes.
	a.run(func() {
		n, err := w.Read(path)
		a.update(func() {
			if _, pending := a.noteReads[request]; !pending || a.epoch != epoch {
				return
			}
			delete(a.noteReads, request)
			a.readingNote = len(a.noteReads) > 0
			defer a.settle()
			if err != nil {
				a.plainStatus(err.Error())
				return
			}
			a.flush()
			alreadyOpen := a.session.Find(n.Path) != nil
			var d *Document
			if version == a.navigationVersion {
				d = a.openTabIn(n, session.Preview, newTab || a.current() != previous)
			} else {
				// Earlier explicit new-tab requests still open, but never steal
				// focus from a newer click or an already-open tab selection.
				active := a.session.Active
				tab := a.session.Open(n, session.Preview)
				a.session.Active = active
				d = a.documentFor(tab)
			}
			if version == a.navigationVersion || !alreadyOpen {
				d.MD.Anchor = anchor
				d.MD.AnchorVersion++
			}
			a.openedStatus(path)
		})
	})
}

func (a *App) cancelNavigation() {
	a.navigationVersion++
	clear(a.noteReads)
	a.readingNote = false
}

func (a *App) cancelReplacementReads() {
	a.navigationVersion++
	for request := range a.noteReads {
		if !request.newTab {
			delete(a.noteReads, request)
		}
	}
	a.readingNote = len(a.noteReads) > 0
}
func (a *App) chooseFolder() {
	a.async(func() (func(), error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Directory: true})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		return func() { a.switchTo(paths[0]) }, nil
	})
}
func (a *App) chooseFile() {
	a.async(func() (func(), error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Filters: []mygo.FileFilter{{Name: "Markdown", Extensions: []string{"md", "mdx"}}}})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		return func() { a.openAbsolute(paths[0]) }, nil
	})
}

func (a *App) focusSidebarSearch() {
	a.nav.visible = true
	a.nav.searchFocus = true
}

func (a *App) setViewMode(mode session.Mode) {
	if d := a.current(); d != nil {
		a.closePopup()
		d.Tab.Mode = mode
	}
}
