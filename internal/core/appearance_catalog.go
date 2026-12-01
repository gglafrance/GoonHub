package core

import (
	"regexp"
	"strings"
)

// Appearance catalog (docs/THEMES.md): the color themes and the accent presets the app knows.
// Their colors live in the frontend (web/app/utils/themes.ts); a test checks that both lists
// match.
const (
	ThemeDeepSpace = "deep-space"
	ThemeOLED      = "oled"
	ThemeGraphite  = "graphite"
	ThemeEmber     = "ember"
	ThemeContrast  = "contrast"

	// DefaultAppearanceTheme and DefaultAccentColor are the built-in instance default (the
	// look of the app before themes existed)
	DefaultAppearanceTheme = ThemeDeepSpace
	DefaultAccentColor     = "#ff4d4d"
)

// AppearanceThemes are the theme ids, in display order.
var AppearanceThemes = []string{ThemeDeepSpace, ThemeOLED, ThemeGraphite, ThemeEmber, ThemeContrast}

// AccentPresets are the preset accent colors, in display order. Any other color needs
// appearance:custom_accent.
var AccentPresets = []string{
	DefaultAccentColor, // Lava
	"#ff4d8d",          // Rose
	"#ff7a33",          // Orange
	"#ffb020",          // Amber
	"#a3e635",          // Lime
	"#2dd4bf",          // Mint
	"#38bdf8",          // Sky
	"#5b7cff",          // Blue
	"#a78bfa",          // Violet
	"#d4d4d8",          // Silver
}

var accentColorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// IsAppearanceTheme reports whether id is a known theme.
func IsAppearanceTheme(id string) bool {
	for _, t := range AppearanceThemes {
		if t == id {
			return true
		}
	}
	return false
}

// NormalizeAccentColor returns the color as stored ("#rrggbb", lower case) from "#RRGGBB" or
// "RRGGBB" (spaces around are ignored); false when it is not such a color.
func NormalizeAccentColor(color string) (string, bool) {
	c := strings.ToLower(strings.TrimSpace(color))
	if !strings.HasPrefix(c, "#") {
		c = "#" + c
	}
	if !accentColorPattern.MatchString(c) {
		return "", false
	}
	return c, true
}

// IsAccentPreset reports whether a normalized color is one of the presets.
func IsAccentPreset(color string) bool {
	for _, p := range AccentPresets {
		if p == color {
			return true
		}
	}
	return false
}
