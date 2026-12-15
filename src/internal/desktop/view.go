package desktop

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"plainmark/internal/icons"
	"plainmark/internal/session"
	"plainmark/internal/settings"
	"plainmark/internal/workspace"
)

type fileDrag struct{ Path string }
type tabDrag struct{ Path string }

func (a *App) view(c *ui.Context) {
	if a.dialogs.popup != nil {
		a.dialogs.popup.seen = false
	}
	a.applyStyle(c)
	a.flush()
	t := c.Theme()
	root := ui.Column(c).Fill()
	if root.Shortcut(ui.Cmd, ui.KeyS) {
		a.save()
	}
	if root.Shortcut(ui.Cmd, ui.KeyO) {
		a.chooseFile()
	}
	if root.Shortcut(ui.Cmd|ui.Shift, ui.KeyO) {
		a.chooseFolder()
	}
	if root.Shortcut(ui.Cmd, ui.KeyW) {
		if d := a.current(); d != nil {
			a.closeTabs([]string{d.Tab.Note.Path})
		}
	}
	if !a.menuBlocked() {
		if a.store != nil && c.Shortcut(ui.Cmd, ui.KeyK) {
			a.nav.visible = true
			a.nav.searchFocus = true
		}
		if c.Shortcut(ui.Cmd, ui.KeyComma) {
			a.closePopup()
			a.openSettings()
		}
		switch {
		case c.Shortcut(ui.Cmd, ui.KeyEqual) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual):
			a.changeDocumentTextSize(1)
		case c.Shortcut(ui.Cmd, ui.KeyMinus):
			a.changeDocumentTextSize(-1)
		}
		// Cmd+1..Cmd+9 picks a tab. ui.Key0..ui.Key9 are consecutive
		// key codes, so Key1+i addresses the digit above tab i.
		for i := range min(len(a.session.Tabs), 9) {
			if c.Shortcut(ui.Cmd, ui.Key1+ui.Key(i)) {
				a.activate(a.session.Tabs[i].Note.Path)
			}
		}
		if d := a.current(); d != nil {
			for _, choice := range viewModes {
				if c.Shortcut(ui.Alt, choice.key) {
					d.Tab.Mode = choice.mode
				}
			}
		}
	}
	if root.Shortcut(ui.Cmd, ui.KeyN) && a.store != nil && !a.busy {
		a.dialogs.form = &pathForm{operation: formNote, path: a.nav.folder}
	}
	if d := a.current(); d != nil && d.Tab.Mode == session.Preview && root.Shortcut(ui.Cmd, ui.KeyF) {
		a.find()
	}
	root.Children(func() {
		a.toolbar(c)
		if a.nav.visible {
			a.sidebarSplit(c)
		} else {
			a.documentArea(c)
		}
		ui.Row(c).FillWidth().Padding(4, 14, 8).Children(func() {
			ui.Text(c, a.displayStatus()).Key("status").FontSize(12).TextColor(t.TextMuted).SingleLine().MinWidth(0).Ellipsis("…")
			if len(a.snapshot.InvalidNotes) > 0 {
				warning := a.t("Skipped notes with invalid UTF-8: {paths}", "paths", strings.Join(a.snapshot.InvalidNotes, ", "))
				ui.Text(c, warning).Key("invalid-notes").FontSize(12).TextColor(t.Warning).
					SingleLine().MinWidth(0).Ellipsis("…").Tooltip(warning).Role(ui.RoleStatus)
			}
			ui.Box(c).Grow(1)
			if d := a.current(); d != nil && d.Tab.Mode != session.Preview {
				p := d.Code.CursorPos()
				ui.Text(c, a.positionText(p.Line+1, p.Col+1)).FontSize(12)
			}
		})
	})
	a.modals(c)
	a.cryptoModal(c)
	a.preferencesModal(c)
	a.drawPopup(c)
	a.flush()
	a.maybeRefresh()
	a.syncMenu()
	a.persistState()
	a.pumpFiles()
}

func (a *App) sidebarSplit(c *ui.Context) {
	// Keep room for both document panes at the minimum window width.
	const minDocumentWidth = 440
	windowWidth, _ := c.Size()
	maxWidth := min(float32(settings.MaxSidebarWidth), max(0, windowWidth-minDocumentWidth-1))
	minWidth := min(float32(settings.MinSidebarWidth), maxWidth)
	shown := min(max(a.nav.width, minWidth), maxWidth)
	width := shown

	theme := c.Theme()
	splitTheme := *theme
	// MyGo paints the divider with Border at rest and Accent on hover or drag.
	splitTheme.Border = ui.Transparent
	splitTheme.Accent = ui.Transparent
	ui.Themed(c, &splitTheme).Background(ui.Transparent).Grow(1).FillWidth().MinHeight(0).Children(func() {
		split := ui.Split(c, &width, func() {
			ui.Themed(c, theme).Background(ui.Transparent).Fill().Children(func() { a.sidebar(c) })
		}, func() {
			ui.Themed(c, theme).Background(ui.Transparent).Fill().MinWidth(0).Children(func() { a.documentArea(c) })
		}).Grow(1).FillWidth()
		if split.Changed() {
			// A temporary window resize should not overwrite the preferred width.
			if adjusted := min(max(width, minWidth), maxWidth); adjusted != shown {
				a.nav.width = adjusted
			}
		}
	})
}

func (a *App) pinned() map[string]bool {
	root := ""
	if a.store != nil {
		root = a.store.Root()
	}
	if a.nav.pins[root] == nil {
		a.nav.pins[root] = map[string]bool{}
	}
	return a.nav.pins[root]
}
func (a *App) matches(n workspace.Entry) bool {
	q := strings.ToLower(strings.TrimSpace(a.nav.query))
	if q == "" {
		return true
	}
	text := n.Path + " " + n.Title + " " + n.Folder
	for _, h := range n.Headings {
		text += " " + h
	}
	return strings.Contains(strings.ToLower(text), q)
}
func (a *App) noteRow(c *ui.Context, n workspace.Entry, pinned bool) ui.Element {
	active := a.session.Active == n.Path
	color := c.Theme().TextMuted
	if active {
		color = c.Theme().Text
	}
	prefix := "note:"
	if pinned {
		prefix = "pinned:"
	}
	c.Key(prefix + n.Path)
	var row ui.Element
	if pinned {
		row = ui.ButtonBase(c).FillWidth().Padding(0, 12).Justify(ui.Start).Selected(active)
	} else {
		row = ui.ButtonBase(c).FillWidth().Padding(0, 8, 0, 4).Justify(ui.Start).Role(ui.RoleTreeItem).Selected(active)
	}
	row.Label(n.Title).Gap(4).Height(36).AlignItems(ui.Center).Radius(7).TextColor(color).Children(func() {
		if pinned {
			ui.Icon(c, icons.Get("pin")).Size(14, 14).TextColor(color)
		} else {
			ui.Box(c).Width(18)
		}
		ui.Text(c, n.Title).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
	})
	if active {
		row.Background(ui.Hex(a.palette(c.Theme().Dark).Selected))
	} else if row.Hovered() {
		row.Background(sidebarHoverColor(c))
	}
	row.Tooltip(n.Path).Disabled(a.busy).Drag(fileDrag{n.Path})
	context := a.pathPopup(c, row, n.Path, false)
	if row.Clicked() && !context {
		a.nav.folder = n.Folder
		a.navigateNote(n.Path, "", row.ClickModifiers()&(ui.Cmd|ui.Ctrl) != 0)
	}
	return row
}
func (a *App) dropFolder(row ui.Element, path string, accent ui.Color) {
	if _, over := ui.DragOver[fileDrag](row); over {
		row.Border(1, accent)
	}
	if drag, ok := ui.Drop[fileDrag](row); ok && !a.busy {
		a.movePath(drag.Path, path)
	}
}

func (a *App) documentArea(c *ui.Context) {
	t := c.Theme()
	left := float32(10)
	if a.nav.visible {
		// Put the document border inside the split handle's hit area.
		left = 0
	}
	ui.Column(c).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Padding(8, 12, 4, left).Children(func() {
		ui.Column(c).Grow(1).FillWidth().MinHeight(0).Radius(12).Border(1, t.Border).Background(t.Background).Clip().Children(func() {
			a.documentContent(c)
		})
	})
}

func (a *App) documentContent(c *ui.Context) {
	d := a.current()
	if d == nil {
		ui.Column(c).Grow(1).FillWidth().Center().Children(func() { ui.Text(c, a.t("Open a note from the sidebar")).TextColor(c.Theme().TextMuted) })
		return
	}
	if d.Tab.Conflict {
		ui.Column(c).FillWidth().Gap(8).Padding(8).Background(c.Theme().Surface).Children(func() {
			message := "File changed on disk. Your draft is kept."
			if d.Tab.Removed {
				message = "File was removed. Your draft is kept."
			} else if d.Tab.Invalid {
				message = "File is not valid UTF-8. You can save a copy."
			}
			ui.Text(c, a.t(message)).FillWidth()
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				if ui.Button(c, a.t("Reload")).Disabled(a.busy || d.Tab.Removed || d.Tab.Invalid).Clicked() {
					a.reload(d)
				}
				if ui.Button(c, a.t("Save copy")).Disabled(a.busy).Clicked() {
					a.saveCopy(d)
				}
				if ui.Button(c, a.t("Overwrite")).Disabled(a.busy || d.Tab.Removed || d.Tab.Invalid).Clicked() {
					a.saveDocument(d, true, nil)
				}
			})
		})
	}
	ui.Column(c).Key(d.Tab).Grow(1).FillWidth().MinHeight(0).Children(func() {
		switch d.Tab.Mode {
		case session.Preview:
			d.splitScroll.ready = false
			a.preview(c, d)
		case session.Edit:
			d.splitScroll.ready = false
			a.edit(c, d)
		default:
			ui.SplitPercent(c, &a.ratio, func() { a.edit(c, d) }, func() { a.preview(c, d) }).Grow(1).FillWidth()
			d.syncSplitScroll(c)
		}
	})
}
func (a *App) edit(c *ui.Context, d *Document) {
	d.Code.SoftWrap = a.wrap
	d.Code.Font = ui.Font{Family: settings.Font("mono"), Size: float32(a.preferences.ContentFontSize)}
	c.Key("editor")
	view := editor.View(c, d.Code).Label(a.t("Markdown editor")).Disabled(a.busy).Grow(1).FillWidth()
	if d.pendingEditorY != nil {
		if view.Bounds().W > 0 && view.Bounds().H > 0 {
			d.Code.SetScrollY(*d.pendingEditorY)
			d.pendingEditorY = nil
		}
		c.After(0)
	}
}

func (a *App) tabs(c *ui.Context) ui.Element {
	strip := ui.ScrollHorizontal(c).Key("tab-strip").Grow(1).MinWidth(0).FillHeight().Children(func() {
		ui.Row(c).Gap(3).Padding(0, 2).Height(max(float32(44), c.TitleBar().Height)).AlignItems(ui.Center).Children(func() {
			for _, tab := range slices.Clone(a.session.Tabs) {
				tabRow := ui.Row(c).Key(tab).Drag(tabDrag{tab.Note.Path}).AlignItems(ui.Center).Radius(7).Width(190).MinWidth(104).MaxWidth(220).Height(28)
				if a.session.Active == tab.Note.Path {
					tabRow.Background(c.Theme().SurfaceHover).Border(1, c.Theme().Border)
					if a.lastVisibleTab != tab {
						tabRow.ScrollIntoView()
						a.lastVisibleTab = tab
					}
				}
				tabRow.Children(func() {
					button := ui.ButtonBase(c).Height(28).Grow(1).MinWidth(0).Justify(ui.Start).Padding(0, 10).TextColor(c.Theme().TextMuted).Children(func() {
						ui.Text(c, tab.Note.Title).SingleLine().MaxWidth(180).MinWidth(0).Shrink(1).Ellipsis("…")
						if tab.Dirty() {
							ui.Box(c).Key("tab-dirty:"+tab.Note.Path).Size(6, 6).Shrink(0).Radius(3).Margin(0, 0, 0, 6).Background(c.Theme().Accent).Role(ui.RoleImage).Label(a.t("Unsaved changes"))
						}
					}).Label(a.t("Tab {title}", "title", tab.Note.Title)).Selected(a.session.Active == tab.Note.Path).Tooltip(tab.Note.Path)
					if a.session.Active == tab.Note.Path {
						button.Background(ui.Transparent).TextColor(c.Theme().Text)
					}
					if tabRow.Hovered() && a.session.Active != tab.Note.Path {
						tabRow.Background(c.Theme().SurfaceHover)
					}
					if button.Clicked() {
						a.activate(tab.Note.Path)
					}
					a.headerDoubleClick(button)
					if drag, ok := ui.Drop[tabDrag](button); ok {
						a.session.Reorder(drag.Path, tab.Note.Path)
					}
					button.ContextMenu(func(m *ui.Menu) {
						if m.Item(a.menuText("closeTab")).Chosen() {
							a.closeTabs([]string{tab.Note.Path})
						}
						if m.Item(a.menuText("closeOtherTabs")).Disabled(a.busy || len(a.session.Tabs) < 2).Chosen() {
							a.closeTabsExcept(tab.Note.Path)
						}
						if m.Item(a.menuText("closeAllTabs")).Chosen() {
							a.closeTabs(a.allPaths())
						}
					})
					closeLabel := a.t("Close {title}", "title", tab.Note.Title)
					closeButton := ui.ButtonBase(c).Size(20, 20).Shrink(0).Padding(2).Center().Margin(0, 4, 0, 0).
						Label(closeLabel).Tooltip(closeLabel).TextColor(c.Theme().TextMuted).Disabled(a.busy).
						Children(func() { ui.Icon(c, icons.Get("x")).Size(16, 16).Shrink(0) })
					if closeButton.Clicked() {
						a.closeTabs([]string{tab.Note.Path})
					}
				})
				a.headerDoubleClick(tabRow)
			}
		})
	})
	a.headerDoubleClick(strip)
	return strip
}
