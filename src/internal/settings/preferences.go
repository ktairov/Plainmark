package settings

import (
	_ "embed"
	"encoding/json"
	"slices"
)

const (
	MinTreeFontSize           = 13
	MaxTreeFontSize           = 21
	MinContentFontSize        = 13
	MaxContentFontSize        = 26
	MinPreviewWidth           = 560
	MaxPreviewWidth           = 1400
	DefaultRecentFoldersLimit = 5
	MaxRecentFoldersLimit     = 99
	RecentFoldersLimited      = "limited"
	RecentFoldersHidden       = "hidden"
	RecentFoldersAll          = "all"
)

type Preferences struct {
	Language           string `json:"language"`
	ColorMode          string `json:"colorMode"`
	DayTheme           string `json:"dayTheme"`
	NightTheme         string `json:"nightTheme"`
	UIFont             string `json:"uiFont"`
	ReadingFont        string `json:"readingFont"`
	TreeFontSize       int    `json:"treeFontSize"`
	ContentFontSize    int    `json:"contentFontSize"`
	PreviewWidth       int    `json:"previewWidth"`
	RecentFoldersMode  string `json:"recentFoldersMode"`
	RecentFoldersLimit int    `json:"recentFoldersLimit"`
}

func Defaults() Preferences {
	return Preferences{
		Language: "system", ColorMode: "system", DayTheme: "ayu", NightTheme: "mariana",
		UIFont: "system", ReadingFont: "system", TreeFontSize: 13, ContentFontSize: 16, PreviewWidth: 860,
		RecentFoldersMode: RecentFoldersLimited, RecentFoldersLimit: DefaultRecentFoldersLimit,
	}
}
func (p *Preferences) Normalize() {
	d := Defaults()
	if !slices.Contains([]string{"system", "en", "ru"}, p.Language) {
		p.Language = d.Language
	}
	if !slices.Contains([]string{"system", "light", "dark"}, p.ColorMode) {
		p.ColorMode = d.ColorMode
	}
	if _, ok := Themes[p.DayTheme]; !ok {
		p.DayTheme = d.DayTheme
	}
	if _, ok := Themes[p.NightTheme]; !ok {
		p.NightTheme = d.NightTheme
	}
	for _, value := range []*string{&p.UIFont, &p.ReadingFont} {
		if !validFont(*value) {
			*value = "system"
		}
	}
	p.TreeFontSize = min(max(p.TreeFontSize, MinTreeFontSize), MaxTreeFontSize)
	p.ContentFontSize = min(max(p.ContentFontSize, MinContentFontSize), MaxContentFontSize)
	p.PreviewWidth = min(max(p.PreviewWidth, MinPreviewWidth), MaxPreviewWidth)
	switch p.RecentFoldersMode {
	case RecentFoldersLimited, RecentFoldersHidden, RecentFoldersAll:
	default:
		p.RecentFoldersMode = RecentFoldersLimited
	}
	if p.RecentFoldersLimit < 1 {
		p.RecentFoldersLimit = DefaultRecentFoldersLimit
	}
	p.RecentFoldersLimit = min(p.RecentFoldersLimit, MaxRecentFoldersLimit)
}
func (p Preferences) Dark(system bool) bool {
	if p.ColorMode == "dark" {
		return true
	}
	if p.ColorMode == "light" {
		return false
	}
	return system
}

type Palette struct{ Page, Control, Code, Text, TextSecondary, Muted, Border, Accent, AccentSoft, AccentContrast, Selected, Selection, Heading, Link, Success, Warning, Danger string }
type Theme struct {
	ID, Label   string
	Light, Dark Palette
}

//go:embed themes.json
var themeData []byte
var Themes = func() map[string]Theme {
	var t map[string]Theme
	if err := json.Unmarshal(themeData, &t); err != nil {
		panic(err)
	}
	return t
}()
var ThemeOrder = []string{"solarized", "gruvbox", "catppuccin", "ayu", "nord", "mariana"}
