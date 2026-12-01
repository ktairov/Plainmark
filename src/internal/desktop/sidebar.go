package desktop

import (
	"maps"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"plainmark/internal/icons"
	"plainmark/internal/workspace"
)

type sidebarRow struct {
	key             string
	depth           int
	note            *workspace.Entry
	folder          *workspace.Folder
	pinned, section bool
}

type sidebarCache struct {
	ready    bool
	store    *workspace.Workspace
	revision uint64
	query    string
	notes    []workspace.Entry
	folders  []workspace.Folder
	pinned   map[string]bool
	expanded map[string]bool
	rows     []sidebarRow
}

func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func sameExpanded(current map[string]*bool, saved map[string]bool) bool {
	if len(current) != len(saved) {
		return false
	}
	for path, value := range current {
		old, ok := saved[path]
		if !ok || old != (value != nil && *value) {
			return false
		}
	}
	return true
}

func copyExpanded(dst map[string]bool, src map[string]*bool) map[string]bool {
	if dst == nil {
		dst = make(map[string]bool, len(src))
	} else {
		clear(dst)
	}
	for path, value := range src {
		dst[path] = value != nil && *value
	}
	return dst
}

func (a *App) sidebarRows() []sidebarRow {
	cache := &a.sidebarCache
	if a.store == nil {
		*cache = sidebarCache{}
		return nil
	}
	pins := a.pinned()
	if cache.ready && cache.store == a.store && cache.revision == a.sidebarRevision && cache.query == a.query &&
		sameSlice(cache.notes, a.snapshot.Notes) && sameSlice(cache.folders, a.snapshot.Folders) &&
		maps.Equal(cache.pinned, pins) && sameExpanded(a.expanded, cache.expanded) {
		return cache.rows
	}
	if cache.store != a.store {
		*cache = sidebarCache{}
	}
	cache.rows = a.buildSidebarRows()
	cache.ready, cache.store, cache.revision, cache.query = true, a.store, a.sidebarRevision, a.query
	cache.notes, cache.folders = a.snapshot.Notes, a.snapshot.Folders
	cache.pinned = maps.Clone(pins)
	// Building rows initializes missing closed folders; capture that final state.
	cache.expanded = copyExpanded(cache.expanded, a.expanded)
	return cache.rows
}

// Like Chatmark 193381b, flatten metadata but build widgets only for the
// viewport. References avoid copying entries and their heading slices.
func (a *App) buildSidebarRows() []sidebarRow {
	if a.store == nil {
		return nil
	}
	folders := make(map[string][]*workspace.Folder)
	notes := make(map[string][]*workspace.Entry)
	visible := make(map[string]bool)
	var pinned []*workspace.Entry
	filtered := strings.TrimSpace(a.query) != ""
	for i := range a.snapshot.Folders {
		f := &a.snapshot.Folders[i]
		folders[parent(f.Path)] = append(folders[parent(f.Path)], f)
	}
	for i := range a.snapshot.Notes {
		n := &a.snapshot.Notes[i]
		if !a.matches(*n) {
			continue
		}
		if a.pinned()[n.Path] {
			pinned = append(pinned, n)
		} else {
			notes[n.Folder] = append(notes[n.Folder], n)
		}
		for p := n.Folder; p != ""; p = parent(p) {
			visible[p] = true
		}
	}
	sort.Slice(pinned, func(i, j int) bool { return pinned[i].Title < pinned[j].Title })
	rows := make([]sidebarRow, 0, len(a.snapshot.Notes)+len(a.snapshot.Folders)+2)
	if len(pinned) > 0 {
		rows = append(rows, sidebarRow{key: "pinned-heading", section: true, depth: -1})
		for _, n := range pinned {
			rows = append(rows, sidebarRow{key: "pinned:" + n.Path, note: n, pinned: true})
		}
	}
	rows = append(rows, sidebarRow{key: "workspace-root", depth: -1})
	var walk func(string, int)
	walk = func(folder string, depth int) {
		for _, f := range folders[folder] {
			if filtered && !visible[f.Path] {
				continue
			}
			rows = append(rows, sidebarRow{key: "folder:" + f.Path, folder: f, depth: depth})
			open := a.expanded[f.Path]
			if open == nil {
				value := false
				open = &value
				a.expanded[f.Path] = open
			}
			if filtered || *open {
				walk(f.Path, depth+1)
			}
		}
		for _, n := range notes[folder] {
			rows = append(rows, sidebarRow{key: "note:" + n.Path, note: n, depth: depth})
		}
	}
	walk("", 0)
	return rows
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().FontSize(float32(a.preferences.TreeFontSize)).Children(func() {
		c.Key("note-search")
		search := ui.SearchField(c, &a.query).Label(a.t("Search notes")).Placeholder(a.t("Search notes")).Height(30).Radius(8).Background(t.Surface).Border(1, t.Border).Margin(10, 12, 8, 12)
		if a.focusSearch {
			search.Focus()
			a.focusSearch = false
		}
		root := ""
		if a.store != nil {
			root = a.store.Root()
		}
		panel := ui.Column(c).Key("sidebar:" + root).Grow(1).FillWidth().MinHeight(0)
		state := ui.Local(panel, "list", func() ui.ListState { return ui.ListState{} })
		rows := a.sidebarRows()
		state.Key = func(i int) any { return rows[i].key }
		panel.Children(func() {
			list := ui.List(c, state, len(rows)).Grow(1).FillWidth().MinHeight(0).Padding(0, 10, 16, 10).Role(ui.RoleTree).Rows(func(r ui.ListRow) {
				item := rows[r.Index]
				if item.section {
					ui.Text(r.Context, a.t("Pinned")).FontSize(12).Bold().Padding(8).Height(30)
					return
				}
				ui.Row(r.Context).FillWidth().PaddingStart(float32(max(0, item.depth) * 16)).Children(func() {
					row := a.sidebarRow(r.Context, item)
					if item.note != nil || item.folder != nil {
						row.Level(item.depth + 1)
					}
					a.sidebarKeys(r.Context, row, rows, r.Index, state)
				})
			})
			if a.store != nil {
				a.pathPopup(c, list, "", true)
			}
		})
	})
}

func (a *App) sidebarRow(c *ui.Context, item sidebarRow) ui.Element {
	if item.note != nil {
		return a.noteRow(c, *item.note, item.pinned)
	}
	if item.folder == nil {
		row := ui.ButtonBase(c).Key("workspace-root").Label(filepath.Base(a.store.Root())).FillWidth().Height(30).Padding(0, 12).Gap(8).Justify(ui.Start).Children(func() {
			ui.Icon(c, icons.Get("folder-open")).Size(16, 16).TextColor(c.Theme().TextMuted)
			ui.Text(c, filepath.Base(a.store.Root())).Bold().SingleLine().Ellipsis("…")
		})
		context := a.pathPopup(c, row, "", true)
		if row.Clicked() && !context {
			a.activeFolder = ""
		}
		a.dropFolder(row, "", c.Theme().Accent)
		return row
	}
	f := item.folder
	open := a.expanded[f.Path]
	filtered := strings.TrimSpace(a.query) != ""
	expanded := *open || filtered
	row := ui.ButtonBase(c).Key(item.key).Role(ui.RoleTreeItem).Expanded(expanded).Label(f.Name).FillWidth().Height(30).Padding(0, 8, 0, 4).Gap(7).Justify(ui.Start).Radius(7).TextColor(c.Theme().TextMuted).Disabled(a.busy).Drag(fileDrag{f.Path})
	row.Children(func() {
		arrow := ui.ButtonBase(c).Size(16, 16).TextColor(c.Theme().TextMuted).Role(ui.RoleNone).Disabled(a.busy)
		// Use the existing down chevron rotated for the closed state.
		arrow.Children(func() {
			icon := ui.Icon(c, icons.Get("chevron-down")).Size(14, 14)
			if !expanded {
				icon.Rotate(-90)
			}
		})
		if arrow.Clicked() {
			if !filtered {
				*open = !*open
			}
			row.Focus()
			c.Invalidate()
		}
		icon := "folder"
		if expanded {
			icon = "folder-open"
		}
		ui.Icon(c, icons.Get(icon)).Size(14, 14)
		ui.Text(c, f.Name).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
	})
	if a.activeFolder == f.Path {
		row.Background(c.Theme().SurfaceHover)
	} else if row.Hovered() {
		row.Background(c.Theme().Surface)
	}
	context := a.pathPopup(c, row, f.Path, true)
	if row.Clicked() && !context {
		a.activeFolder = f.Path
		if !filtered {
			*open = !*open
		}
		c.Invalidate()
	}
	a.dropFolder(row, f.Path, c.Theme().Accent)
	return row
}

func (a *App) sidebarKeys(c *ui.Context, row ui.Element, rows []sidebarRow, index int, state *ui.ListState) {
	if a.sidebarFocus == rows[index].key {
		row.Focus()
		a.sidebarFocus = ""
	}
	next := index
	switch {
	case row.Shortcut(0, ui.KeyDown):
		next++
	case row.Shortcut(0, ui.KeyUp):
		next--
	case row.Shortcut(0, ui.KeyRight):
		if f := rows[index].folder; f != nil {
			if !*a.expanded[f.Path] && strings.TrimSpace(a.query) == "" {
				*a.expanded[f.Path] = true
				c.Invalidate()
			} else if index+1 < len(rows) && rows[index+1].depth > rows[index].depth {
				next++
			}
		}
	case row.Shortcut(0, ui.KeyLeft):
		if f := rows[index].folder; f != nil && *a.expanded[f.Path] && strings.TrimSpace(a.query) == "" {
			*a.expanded[f.Path] = false
			c.Invalidate()
		} else {
			for i := index - 1; i >= 0; i-- {
				if !rows[i].section && rows[i].note == nil && rows[i].depth < rows[index].depth {
					next = i
					break
				}
			}
		}
	}
	if next == index {
		return
	}
	direction := 1
	if next < index {
		direction = -1
	}
	for next >= 0 && next < len(rows) && rows[next].section {
		next += direction
	}
	if next >= 0 && next < len(rows) {
		a.sidebarFocus = rows[next].key
		state.ScrollIntoView(next)
		c.Invalidate()
	}
}
