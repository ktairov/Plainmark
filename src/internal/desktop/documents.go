package desktop

import (
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"plainmark/internal/session"
	"plainmark/internal/workspace"
)

func (a *App) openTab(n workspace.Note, mode session.Mode) *Document {
	return a.openTabIn(n, mode, true)
}
func (a *App) openTabIn(n workspace.Note, mode session.Mode, newTab bool) *Document {
	if a.session.Active != n.Path {
		a.lockAll()
	}
	previous := a.session.Current()
	t := a.session.Navigate(n, mode, newTab)
	if previous != nil && a.session.Find(previous.Note.Path) == nil {
		delete(a.docs, previous)
	}
	return a.documentFor(t)
}

func (a *App) documentFor(t *session.Tab) *Document {
	if d := a.docs[t]; d != nil {
		return d
	}
	n := t.Note
	b := editor.NewBuffer(n.Markdown)
	b.SetLanguage(editor.LanguageFor(n.Path))
	b.MarkSaved()
	d := &Document{Tab: t, Code: &editor.State{Buffer: b, SoftWrap: true}, MD: markdown.Options{Extensions: parser.Default | parser.ExtDollarMath}, Unlocked: map[string]string{}}
	d.draftVersion, d.draftReady = b.Version(), true
	a.docs[t] = d
	return d
}
func (a *App) setDocument(path string, data []byte) {
	n := workspace.Note{Path: path, Markdown: string(data), Title: workspace.TitleFor(path, string(data), nil)}
	a.session = session.Session{}
	a.docs = map[*session.Tab]*Document{}
	a.openTab(n, session.Split)
}
func (a *App) cleanupDocs() {
	for t := range a.docs {
		if a.session.Find(t.Note.Path) != t {
			delete(a.docs, t)
		}
	}
}
func (a *App) closeTabs(paths []string) {
	a.guard(paths, func() { a.session.Close(paths); a.cleanupDocs() })
}
func (a *App) allPaths() []string {
	var paths []string
	for _, t := range a.session.Tabs {
		paths = append(paths, t.Note.Path)
	}
	return paths
}
