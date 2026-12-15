package desktop

import (
	"runtime"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"plainmark/internal/icons"
	"plainmark/internal/locales"
)

func (a *App) previewFindBar(c *ui.Context, d *Document, gutter float32) {
	if !d.FindOpen {
		return
	}
	t := c.Theme()
	locale := a.language()
	label := func(key string) string { return locales.Catalog.Format(locale, "mygo."+key, nil) }
	count := len(d.Matches)
	step := func(delta int) {
		if count > 0 {
			d.Match = (d.Match + delta + count) % count
			// Reveal the match again even if it is the only one.
			d.searchRevision++
			c.Invalidate()
		}
	}

	bar := ui.Row(c).Key("preview-find").FillWidth().Height(42).Shrink(0).Padding(5, gutter).
		Justify(ui.Center).AlignItems(ui.Center).Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		Role(ui.RoleToolbar).Label(label("find"))
	opening := ui.Local(bar, "opening", func() bool { return true })
	bar.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).MaxWidth(float32(a.preferences.PreviewWidth)).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Height(30).Padding(0, 8).Gap(6).AlignItems(ui.Center).
				Radius(6).Background(t.Background).Border(1, t.Border).Children(func() {
				ui.Icon(c, icons.Get("search")).Size(15, 15).Shrink(0).TextColor(t.TextMuted)
				input := ui.TextInputBase(c, &d.Query).Label(label("find")).Placeholder(a.t("Find in preview")).
					Grow(1).MinWidth(0).FontSize(14)
				if *opening {
					*opening = false
					input.Focus().SetTextSelection(0, utf8.RuneCountInString(d.Query))
				}
				if input.Submitted() {
					if c.Modifiers()&ui.Shift != 0 {
						step(-1)
					} else {
						step(1)
					}
				}
			})
			if d.Query != "" {
				status := label("noMatches")
				if count > 0 {
					key := "mygo.matches"
					if d.matchesTruncated {
						key = "mygo.matchesMore"
					}
					status = locales.Catalog.Format(locale, key, map[string]any{"current": d.Match + 1, "total": count})
				}
				ink := a.visual(c).muted
				if c.Preferences().HighContrast {
					ink = t.TextMuted
				}
				ui.Text(c, status).TextColor(ink).FontSize(14).FontFeatures("tnum").SingleLine().
					Ellipsis("…").MinWidth(0).Role(ui.RoleStatus)
			}
			for _, direction := range []struct {
				key   string
				delta int
			}{{"previous", -1}, {"next", 1}} {
				button := ui.ButtonBase(c).Label(label(direction.key)).Tooltip(label(direction.key)).
					Size(32, 32).Shrink(0).Radius(8).Center().KeepFocus().Disabled(count == 0)
				if count > 0 && button.Hovered() {
					button.Background(t.SurfaceHover)
				}
				button.Children(func() {
					ink := t.Text
					if count == 0 {
						ink = t.TextMuted
					}
					arrow := ui.Icon(c, icons.Get("chevron-down")).Size(17, 17).Shrink(0).TextColor(ink)
					if direction.delta < 0 {
						arrow.Rotate(180)
					}
				})
				if button.Clicked() {
					step(direction.delta)
				}
			}
			done := ui.Button(c, label("done")).Shrink(0).BorderWidth(0).FontSize(12).Padding(4, 7).
				Background(ui.Transparent)
			if done.Hovered() {
				done.Background(t.SurfaceHover)
			}
			if done.Clicked() {
				d.FindOpen = false
			}
		})
	})
	mods, key := ui.Modifiers(0), ui.KeyF3
	if runtime.GOOS == "darwin" {
		mods, key = ui.Cmd, ui.KeyG
	}
	switch {
	case c.Shortcut(0, ui.KeyEscape):
		d.FindOpen = false
	case c.Shortcut(mods|ui.Shift, key):
		step(-1)
	case c.Shortcut(mods, key):
		step(1)
	}
}
