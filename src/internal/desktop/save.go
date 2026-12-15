package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"plainmark/internal/session"
	"plainmark/internal/workspace"
)

func (a *App) save() {
	if d := a.current(); d != nil {
		a.saveDocument(d, false, nil)
	}
}
func (a *App) saveDocument(d *Document, force bool, done func(error)) {
	if a.busy || a.store == nil {
		return
	}
	a.flush()
	w, n := a.store, d.Tab.Note
	var content bytes.Buffer
	_, err := d.Code.Buffer.Snapshot().WriteTo(&content)
	if err != nil {
		a.plainStatus(err.Error())
		return
	}
	submitted := content.String()
	a.async(func() (func(), error) {
		saved, err := w.Save(n.Path, submitted, n.Revision, force)
		if err != nil {
			return func() {
				if workspace.IsCode(err, "invalidText") {
					d.Tab.MarkInvalid()
				} else if workspace.IsCode(err, "conflict") || errors.Is(err, os.ErrNotExist) {
					d.Tab.Invalid = false
					d.Tab.Conflict = true
					d.Tab.Removed = errors.Is(err, os.ErrNotExist)
				}
				if done != nil {
					done(err)
				}
			}, fmt.Errorf("Save: %w", err)
		}
		return func() {
			a.flush()
			d.Tab.Saved(saved, session.Normalize(submitted))
			d.Unlocked = map[string]string{}
			d.unlockRevision++
			for i := range a.snapshot.Notes {
				entry := &a.snapshot.Notes[i]
				if entry.Path == saved.Path {
					entry.Title = saved.Title
					entry.Headings = saved.Headings
					a.nav.revision++
				}
			}
			if d.Code.Buffer.String() == session.Normalize(submitted) {
				d.Code.Buffer.MarkSaved()
			}
			a.savedStatus(n.Path)
			if done != nil {
				done(nil)
			}
		}, nil
	})
}
func (a *App) saveGuard(p *pendingAction) {
	a.flush()
	dirty := a.session.Dirty(p.paths)
	if len(dirty) == 0 {
		a.dialogs.pending = nil
		p.action()
		return
	}
	d := a.docs[dirty[0]]
	a.saveDocument(d, false, func(err error) {
		if err == nil {
			a.saveGuard(p)
		} else {
			a.dialogs.pending = nil
		}
	})
}
