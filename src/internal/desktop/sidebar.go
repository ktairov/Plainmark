package desktop

import (
	"maps"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"plainmark/internal/icons"
	"plainmark/internal/settings"
	"plainmark/internal/workspace"
)

type sidebarRow struct {
	key             string
	depth           int
	note            *workspace.Entry
	folder          *workspace.Folder
	pinned, section bool
	hasChildren     bool
}

type sidebarCache struct {
	ready         bool
	rootCollapsed bool
	store         *workspace.Workspace
	revision      uint64
	query         string
	notes         []workspace.Entry
	folders       []workspace.Folder
	pinned        map[string]bool
	expanded      map[string]bool
	rows          []sidebarRow
}

// sameSlice compares slices by backing-array identity rather than content.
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

// valid reports whether cached rows can be reused for the app's current
// state. A Scan always replaces the snapshot slices, so their unchanged
// backing-array identity means unchanged content.
func (c *sidebarCache) valid(app *App, pins map[string]bool) bool {
	return c.ready && c.rootCollapsed == app.nav.collapsed && c.store == app.store &&
		c.revision == app.nav.revision && c.query == app.nav.query &&
		sameSlice(c.notes, app.snapshot.Notes) && sameSlice(c.folders, app.snapshot.Folders) &&
		maps.Equal(c.pinned, pins) && sameExpanded(app.nav.expanded, c.expanded)
}

func (a *App) sidebarRows() []sidebarRow {
	cache := &a.nav.cache
	if a.store == nil {
		*cache = sidebarCache{}
		return nil
	}
	pins := a.pinned()
	if cache.valid(a, pins) {
		return cache.rows
	}
	if cache.store != a.store {
		*cache = sidebarCache{}
	}
	cache.rows = a.buildSidebarRows()
	cache.rootCollapsed = a.nav.collapsed
	cache.ready, cache.store, cache.revision, cache.query = true, a.store, a.nav.revision, a.nav.query
	cache.notes, cache.folders = a.snapshot.Notes, a.snapshot.Folders
	cache.pinned = maps.Clone(pins)
	// Building rows initializes missing closed folders; capture that final state.
	cache.expanded = copyExpanded(cache.expanded, a.nav.expanded)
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
	filtered := strings.TrimSpace(a.nav.query) != ""
	for i := range a.snapshot.Folders {
		f := &a.snapshot.Folders[i]
		folders[workspace.Parent(f.Path)] = append(folders[workspace.Parent(f.Path)], f)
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
		for p := n.Folder; p != ""; p = workspace.Parent(p) {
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
	if a.nav.collapsed && !filtered {
		return rows
	}
	var walk func(string, int)
	walk = func(folder string, depth int) {
		for _, f := range folders[folder] {
			if filtered && !visible[f.Path] {
				continue
			}
			rows = append(rows, sidebarRow{key: "folder:" + f.Path, folder: f, depth: depth, hasChildren: len(folders[f.Path])+len(notes[f.Path]) > 0})
			open := a.nav.expanded[f.Path]
			if open == nil {
				value := false
				open = &value
				a.nav.expanded[f.Path] = open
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

// Reveal a note selected through a tab or navigation without undoing a manual
// collapse on every frame. Pinned notes remain in their separate top section.
func (a *App) revealSidebarSelection() {
	path := a.session.Active
	if path == a.nav.selection {
		return
	}
	a.nav.selection = path
	if path == "" || a.pinned()[path] {
		return
	}
	a.nav.collapsed = false
	for folder := workspace.Parent(path); folder != ""; folder = workspace.Parent(folder) {
		open := true
		a.nav.expanded[folder] = &open
	}
}

func (a *App) sidebar(c *ui.Context) {
	a.revealSidebarSelection()
	font := settings.Font(a.preferences.UIFont)
	if a.preferences.UIFont == "system" {
		font = "Inter, system-ui"
	}
	ui.Column(c).Fill().Font(font).FontSize(float32(a.preferences.TreeFontSize)).Children(func() {
		a.sidebarSearch(c)
		root := ""
		if a.store != nil {
			root = a.store.Root()
		}
		panel := ui.Column(c).Key("sidebar:" + root).Grow(1).FillWidth().MinHeight(0)
		state := ui.Local(panel, "list", func() ui.ListState { return ui.ListState{} })
		rows := a.sidebarRows()
		state.Key = func(i int) any { return rows[i].key }
		panel.Children(func() {
			trackWidth := c.Theme().ScrollbarWidth
			if trackWidth <= 0 {
				trackWidth = 6
			}
			list := ui.List(c, state, len(rows)).Grow(1).FillWidth().MinHeight(0).Padding(0, trackWidth+6, 0, 10).Gap(2).Role(ui.RoleTree).Rows(func(r ui.ListRow) {
				item := rows[r.Index]
				if item.section {
					ui.Text(r.Context, a.t("Pinned")).FontSize(12).Bold().Padding(8).Height(30)
					return
				}
				ui.Row(r.Context).FillWidth().PaddingStart(float32(max(0, item.depth) * 19)).Children(func() {
					for depth := 0; depth < item.depth; depth++ {
						ui.Box(r.Context).Absolute().Left(float32(14 + depth*19)).Top(0).Bottom(-2).
							Width(1).Background(r.Context.Theme().Border).PassThrough()
					}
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

// Match Chatmark's flat search control and primary-modifier + K shortcut.
func (a *App) sidebarSearch(c *ui.Context) {
	t := c.Theme()
	muted := a.visual(c).muted
	if c.Preferences().HighContrast {
		muted = t.TextMuted
	}
	ui.Column(c).FillWidth().Shrink(0).Padding(10, 12, 8, 12).Children(func() {
		ui.Row(c).FillWidth().Height(36).Padding(0, 9).Gap(7).AlignItems(ui.Center).
			Radius(8).Border(1, t.Border).Background(t.Surface).Children(func() {
			ui.Icon(c, icons.Get("search")).Size(17, 17).TextColor(muted)
			c.Key("note-search")
			input := ui.TextInputBase(c, &a.nav.query).Placeholder(a.t("Search notes")).Label(a.t("Search notes")).
				FontSize(14).TextColor(t.Text).PlaceholderColor(muted).Grow(1).MinWidth(0)
			if a.nav.searchFocus {
				input.Focus()
				a.nav.searchFocus = false
			}
			if input.Shortcut(0, ui.KeyEscape) && a.nav.query != "" {
				a.nav.query = ""
				c.Invalidate()
			}
			if a.nav.query == "" {
				shortcut := "Ctrl K"
				if runtime.GOOS == "darwin" {
					shortcut = "⌘ K"
				}
				ui.Text(c, shortcut).Font(settings.Font("mono")).FontSize(10).TextColor(t.TextMuted).
					Padding(2, 4).Radius(4).Border(1, t.Border)
			} else {
				clear := ui.ButtonBase(c).Label(a.t("Clear search")).Tooltip(a.t("Clear search")).Size(22, 24).Radius(8).Center()
				if clear.Hovered() {
					clear.Background(t.SurfaceHover)
				}
				clear.Children(func() { ui.Icon(c, icons.Get("x")).Size(17, 17).TextColor(t.Text) })
				if clear.Clicked() {
					a.nav.query = ""
					input.Focus()
				}
			}
		})
	})
}

func sidebarHoverColor(c *ui.Context) ui.Color {
	t := c.Theme()
	return t.Background.Mix(t.Text, .07)
}

func (a *App) sidebarRow(c *ui.Context, item sidebarRow) ui.Element {
	if item.note != nil {
		return a.noteRow(c, *item.note, item.pinned)
	}
	if item.folder == nil {
		open := !a.nav.collapsed || strings.TrimSpace(a.nav.query) != ""
		row := ui.ButtonBase(c).Key("workspace-root").Label(filepath.Base(a.store.Root())).Role(ui.RoleTreeItem).Expanded(open).
			FillWidth().Height(36).Padding(0, 9).Gap(6).Radius(7).Justify(ui.Start).AlignItems(ui.Center)
		ink := a.visual(c).muted
		selected := a.session.Active == "" && a.nav.folder == ""
		if selected {
			ink = c.Theme().Text
			row.Background(ui.Hex(a.palette(c.Theme().Dark).AccentSoft))
		} else if row.Hovered() {
			ink = c.Theme().Text
			row.Background(sidebarHoverColor(c))
		}
		row.Children(func() {
			size := float32(a.preferences.TreeFontSize)
			ui.Icon(c, icons.Get("folder-open")).Size(size, size).TextColor(ink)
			ui.Text(c, filepath.Base(a.store.Root())).TextColor(ink).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			chevron := ui.Icon(c, icons.Get("chevron-down")).Size(13, 13).TextColor(ink)
			if !open {
				chevron.Rotate(-90)
			}
		})
		context := a.pathPopup(c, row, "", true)
		if row.Clicked() && !context {
			a.nav.folder = ""
			if strings.TrimSpace(a.nav.query) == "" {
				a.nav.collapsed = !a.nav.collapsed
			}
			c.Invalidate()
		}
		a.dropFolder(row, "", c.Theme().Accent)
		return row
	}
	f := item.folder
	open := a.nav.expanded[f.Path]
	filtered := strings.TrimSpace(a.nav.query) != ""
	expanded := *open || filtered
	row := ui.ButtonBase(c).Key(item.key).Role(ui.RoleTreeItem).Label(f.Name).FillWidth().Height(36).Padding(0, 8, 0, 2).Gap(6).Justify(ui.Start).AlignItems(ui.Center).Radius(7).TextColor(c.Theme().TextMuted).Disabled(a.busy).Drag(fileDrag{f.Path})
	if item.hasChildren {
		row.Expanded(expanded)
	}
	ink := a.visual(c).muted
	selected := a.session.Active == "" && a.nav.folder == f.Path
	if selected || row.Hovered() {
		ink = c.Theme().Text
	}
	row.TextColor(ink)
	row.Children(func() {
		if item.hasChildren {
			arrow := ui.ButtonBase(c).Label("Toggle "+f.Name).Size(22, 28).Center().TextColor(c.Theme().TextMuted).Role(ui.RoleNone).Disabled(a.busy)
			arrow.Children(func() {
				chevron := ui.Icon(c, icons.Get("chevron-down")).Size(14, 14)
				if !expanded {
					chevron.Rotate(-90)
				}
			})
			if arrow.Clicked() {
				if !filtered {
					*open = !*open
				}
				row.Focus()
				c.Invalidate()
			}
		} else {
			ui.Box(c).Width(22)
		}
		size := float32(a.preferences.TreeFontSize)
		ui.Icon(c, icons.Get("folder")).Size(size, size)
		ui.Text(c, f.Name).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
	})
	if selected {
		row.Background(ui.Hex(a.palette(c.Theme().Dark).AccentSoft))
	} else if row.Hovered() {
		row.Background(sidebarHoverColor(c))
	}
	context := a.pathPopup(c, row, f.Path, true)
	if row.Clicked() && !context {
		a.nav.folder = f.Path
		c.Invalidate()
	}
	a.dropFolder(row, f.Path, c.Theme().Accent)
	return row
}

func (a *App) sidebarKeys(c *ui.Context, row ui.Element, rows []sidebarRow, index int, state *ui.ListState) {
	if a.nav.focus == rows[index].key {
		row.Focus()
		a.nav.focus = ""
	}
	next := index
	switch {
	case row.Shortcut(0, ui.KeyDown):
		next++
	case row.Shortcut(0, ui.KeyUp):
		next--
	case row.Shortcut(0, ui.KeyRight):
		if rows[index].key == "workspace-root" && a.nav.collapsed {
			a.nav.collapsed = false
			c.Invalidate()
		} else if f := rows[index].folder; f != nil {
			if !*a.nav.expanded[f.Path] && strings.TrimSpace(a.nav.query) == "" {
				*a.nav.expanded[f.Path] = true
				c.Invalidate()
			} else if index+1 < len(rows) && rows[index+1].depth > rows[index].depth {
				next++
			}
		}
	case row.Shortcut(0, ui.KeyLeft):
		if rows[index].key == "workspace-root" && strings.TrimSpace(a.nav.query) == "" {
			a.nav.collapsed = true
			c.Invalidate()
		} else if f := rows[index].folder; f != nil && *a.nav.expanded[f.Path] && strings.TrimSpace(a.nav.query) == "" {
			*a.nav.expanded[f.Path] = false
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
		a.nav.focus = rows[next].key
		state.ScrollIntoView(next)
		c.Invalidate()
	}
}
