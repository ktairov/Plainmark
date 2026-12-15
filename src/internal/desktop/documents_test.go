package desktop

import (
	"plainmark/internal/session"
	"plainmark/internal/workspace"
)

func (a *App) setDocument(path string, data []byte) {
	n := workspace.Note{Path: path, Markdown: string(data), Title: workspace.TitleFor(path, string(data), nil)}
	a.session = session.Session{}
	a.docs = map[*session.Tab]*Document{}
	a.openTab(n, session.Split)
}
