package desktop

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"plainmark/internal/locales"
	"plainmark/internal/settings"
)

func (a *App) language() string {
	if a.preferences.Language != "system" {
		return a.preferences.Language
	}
	return a.appearance.language
}
func (a *App) t(text string, args ...string) string { return locales.Text(a.language(), text, args...) }
func (a *App) applyStyle(c *ui.Context) {
	a.appearance.language = c.Locale()
	// Read the system theme before replacing the context's palette. A toolbar
	// override lasts until the next system appearance change in automatic mode.
	systemDark := c.Theme().Dark
	if a.appearance.systemDarkKnown && a.appearance.systemDark != systemDark && a.preferences.ColorMode == "system" {
		a.appearance.colorOverride = ""
	}
	a.appearance.systemDark, a.appearance.systemDarkKnown = systemDark, true
	colorMode := a.preferences.ColorMode
	if !a.dialogs.settingsOpen && a.appearance.colorOverride != "" {
		colorMode = a.appearance.colorOverride
	}
	if a.dialogs.settingsOpen && a.dialogs.settingsPreviewMode != "" {
		colorMode = a.dialogs.settingsPreviewMode
	}
	if a.win != nil {
		if a.appearance.nativeLocale != a.preferences.Language {
			tag := a.preferences.Language
			if tag == "system" {
				tag = ""
			}
			mygo.App.SetLocale(tag)
			a.appearance.nativeLocale = a.preferences.Language
		}
	}
	preview := a.preferences
	preview.ColorMode = colorMode
	dark := preview.Dark(systemDark)
	if a.win != nil && (!a.appearance.nativeButtonsKnown || a.appearance.dark != dark) {
		source := mygo.ThemeLight
		if dark {
			source = mygo.ThemeDark
		}
		a.win.SetWindowButtonsTheme(source)
		a.appearance.nativeButtonsKnown = true
	}
	a.appearance.dark = dark
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	p := a.palette(dark)
	t.Background = ui.Hex(p.Page)
	t.Surface = ui.Hex(p.Control)
	t.SurfaceHover = ui.Hex(p.Selected)
	t.SurfacePressed = ui.Hex(p.Selection)
	t.Text = ui.Hex(p.Text)
	t.TextMuted = ui.Hex(p.TextSecondary)
	t.Border = ui.Hex(p.Border)
	t.Accent = ui.Hex(p.Accent)
	t.AccentText = ui.Hex(p.AccentContrast)
	t.AccentHover = t.Accent.Mix(t.Text, .1)
	t.AccentPressed = t.Accent.Mix(t.Text, .2)
	t.Selection = ui.Hex(p.Selection)
	t.Focus = t.Accent.Alpha(.6)
	t.Danger = ui.Hex(p.Danger)
	t.Warning = ui.Hex(p.Warning)
	t.Success = ui.Hex(p.Success)
	t.Font = settings.Font(a.preferences.UIFont)
	if c.Preferences().HighContrast {
		t.Border = t.Border.Mix(t.Text, .4)
		t.TextMuted = t.TextMuted.Mix(t.Text, .3)
	}
	c.SetTheme(t)
}
func (a *App) palette(dark bool) settings.Palette {
	if dark {
		return settings.Themes[a.preferences.NightTheme].Dark
	}
	return settings.Themes[a.preferences.DayTheme].Light
}

func (a *App) openSettings() {
	if a.busy || a.dialogs.settingsOpen {
		return
	}
	a.dialogs.settingsSection = "appearance"
	a.dialogs.settingsPreviewMode = ""
	a.dialogs.beforePreferences = a.preferences
	a.dialogs.settingsOpen = true
}
func (a *App) toggleColor() {
	if a.appearance.dark {
		a.appearance.colorOverride = "light"
	} else {
		a.appearance.colorOverride = "dark"
	}
}

func (a *App) changeDocumentTextSize(delta int) {
	a.preferences.ContentFontSize = min(max(a.preferences.ContentFontSize+delta, settings.MinContentFontSize), settings.MaxContentFontSize)
}

func (a *App) positionText(line, column int) string {
	return a.t("Ln {line}, Col {column}", "line", strconv.Itoa(line), "column", strconv.Itoa(column))
}
