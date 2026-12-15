package settings

import (
	"path/filepath"
	"testing"
)

func TestLoadDefaultsClampsAndSystemTheme(t *testing.T) {
	p, err := loadPreferenceState(t, `{"preferences":{"language":"ru","colorMode":"system","contentFontSize":99,"previewWidth":3,"dayTheme":"missing"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if p.Language != "ru" || p.ContentFontSize != 26 || p.PreviewWidth != 560 || p.DayTheme != "ayu" || p.NightTheme != "mariana" || p.TreeFontSize != 13 {
		t.Fatalf("%+v", p)
	}
	if !p.Dark(true) || p.Dark(false) {
		t.Fatal("system appearance ignored")
	}
	if p, err := loadPreferenceState(t, `broken`); err == nil || p != Defaults() {
		t.Fatal("broken settings lost defaults")
	}
	for _, id := range ThemeOrder {
		theme, ok := Themes[id]
		if !ok || theme.Light.Page == "" || theme.Dark.Text == "" {
			t.Fatal("palette missing", id)
		}
	}
}

func TestRemovedThemeAndPortableFontPreferences(t *testing.T) {
	p, err := loadPreferenceState(t, `{"preferences":{"dayTheme":"graphite","nightTheme":"graphite","uiFont":"go-mono","readingFont":"family:Unavailable Test Font"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(ThemeOrder) != 6 || len(Themes) != 6 || p.DayTheme != "ayu" || p.NightTheme != "mariana" {
		t.Fatalf("removed theme did not fall back: %+v", p)
	}
	if p.UIFont != "go-mono" || Font(p.UIFont) != "Go Mono" {
		t.Fatalf("bundled font was not preserved: %q", p.UIFont)
	}
	if p.ReadingFont != "family:Unavailable Test Font" || Font(p.ReadingFont) != "Go Sans" {
		t.Fatalf("missing font did not fall back: %q", p.ReadingFont)
	}
}

func loadPreferenceState(t *testing.T, data string) (Preferences, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := Save(path, []byte(data)); err != nil {
		t.Fatal(err)
	}
	state, err := Load(path)
	return state.Preferences, err
}
