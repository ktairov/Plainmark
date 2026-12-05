package desktop

import (
	"errors"
	"os"
	"path/filepath"

	"plainmark/internal/session"
	"plainmark/internal/workspace"
)

func resolveInitial(path string) (*workspace.Workspace, workspace.Snapshot, *workspace.Note, error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, workspace.Snapshot{}, nil, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return nil, workspace.Snapshot{}, nil, err
	}
	root := full
	if !info.IsDir() {
		root = filepath.Dir(full)
		if !workspace.IsMarkdown(full) {
			return nil, workspace.Snapshot{}, nil, errors.New("Only Markdown files can be opened")
		}
	}
	w, err := workspace.Open(root)
	if err != nil {
		return nil, workspace.Snapshot{}, nil, err
	}
	s, err := w.Scan()
	if err != nil {
		return nil, s, nil, err
	}
	var n *workspace.Note
	if !info.IsDir() {
		note, err := w.Read(filepath.Base(full))
		if err != nil {
			return nil, s, nil, err
		}
		n = &note
	} else if len(s.Notes) > 0 {
		note, err := w.Read(s.Notes[0].Path)
		if err != nil {
			return nil, s, nil, err
		}
		n = &note
	}
	return w, s, n, nil
}
func (a *App) applyWorkspace(loaded loadedWorkspace) {
	a.cancelNavigation()
	a.rememberRoot()
	w, s := loaded.store, loaded.snapshot
	a.epoch++
	a.busy = false
	a.refreshNeeded = false
	a.store = w
	a.snapshot = s
	a.session = session.Session{}
	a.docs = map[*session.Tab]*Document{}
	a.nav.folder = ""
	a.nav.query = ""
	a.nav.expanded = map[string]*bool{}
	a.nav.collapsed = false
	a.nav.selection = ""
	if a.nav.pins[w.Root()] == nil {
		a.nav.pins[w.Root()] = map[string]bool{}
	}
	recent := []string{w.Root()}
	for _, p := range a.nav.recent {
		if p != w.Root() && len(recent) < 5 {
			recent = append(recent, p)
		}
	}
	a.nav.recent = recent
	a.restoreRoot(loaded)
	a.openedStatus(w.Root())
}

// Synchronous initialization before the event loop, and in headless tests.
func (a *App) load(path string) error {
	loaded, err := prepareWorkspace(path, a.rootStates())
	if err != nil {
		return err
	}
	a.applyWorkspace(loaded)
	return nil
}

func (a *App) attachWatch(w *workspace.Workspace, watch *workspace.Watcher) {
	a.watcher = watch
	if watch == nil {
		return
	}
	a.run(func() {
		for {
			select {
			case _, ok := <-watch.Changes:
				if !ok {
					return
				}
				a.update(func() {
					if a.store == w {
						if a.busy {
							a.refreshNeeded = true
						} else {
							a.refresh()
						}
					}
				})
			case err, ok := <-watch.Errors:
				if !ok {
					return
				}
				a.update(func() {
					if a.store == w {
						a.watcherStatus(err.Error())
					}
				})
			}
		}
	})
}
func (a *App) refresh() {
	if a.store == nil {
		return
	}
	if a.busy || a.readingNote {
		a.refreshNeeded = true
		return
	}
	a.flush()
	w := a.store
	paths := a.allPaths()
	a.async(func() (func(), error) {
		s, err := w.Scan()
		if err != nil {
			return nil, err
		}
		found := map[string]*workspace.Note{}
		for _, path := range paths {
			n, err := w.Read(path)
			if err == nil {
				found[path] = &n
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
		return func() {
			a.flush()
			a.snapshot = s
			for _, path := range paths {
				if a.session.External(path, found[path]) {
					t := a.session.Find(path)
					d := a.docs[t]
					d.Code.Buffer.Reset(t.Note.Markdown)
					d.Code.Buffer.MarkSaved()
					d.previewReady = false
					d.Unlocked = map[string]string{}
					d.unlockRevision++
				}
			}
			a.cleanupDocs()
			a.plainStatus("Workspace refreshed")
		}, nil
	})
}
