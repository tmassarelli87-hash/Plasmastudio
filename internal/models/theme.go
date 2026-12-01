package models

import (
	"fmt"
	"regexp"
	"strings"

	"theme-studio/internal/icons"
)

var namePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var colorPattern = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)

type ThemeConfig struct {
	Name          string `json:"name"`
	DisplayName   string `json:"displayName"`
	Background    string `json:"background"`
	Foreground    string `json:"foreground"`
	Accent        string `json:"accent"`
	Surface       string `json:"surface"`
	Muted         string `json:"muted"`
	Opacity       int    `json:"opacity"`
	Radius        int    `json:"radius"`
	PanelPosition string `json:"panelPosition"`
	WallpaperURL  string `json:"wallpaperUrl"`
	IconSet       string `json:"iconSet,omitempty"`
	IconFallback  string `json:"iconFallback,omitempty"`
	MenuIcon      string `json:"menuIcon,omitempty"`
}

func DefaultTheme() ThemeConfig {
	return ThemeConfig{Name: "solstice", DisplayName: "Solstice", Background: "#151a1e", Foreground: "#f4f3ec", Accent: "#d8f36a", Surface: "#252d30", Muted: "#a4b0ab", Opacity: 90, Radius: 12, PanelPosition: "bottom"}
}

func (theme ThemeConfig) Validate() error {
	if !namePattern.MatchString(theme.Name) || len(theme.Name) > 48 {
		return fmt.Errorf("theme name must contain only letters, numbers, underscores or hyphens (maximum 48 characters)")
	}
	if len(theme.DisplayName) == 0 || len(theme.DisplayName) > 80 || strings.ContainsAny(theme.DisplayName, "\r\n\x00") {
		return fmt.Errorf("display name must be between 1 and 80 characters without line breaks")
	}
	for name, color := range map[string]string{"background": theme.Background, "foreground": theme.Foreground, "accent": theme.Accent, "surface": theme.Surface, "muted": theme.Muted} {
		if !colorPattern.MatchString(color) {
			return fmt.Errorf("%s must be a six-digit hex color", name)
		}
	}
	if theme.Opacity < 40 || theme.Opacity > 100 || theme.Radius < 0 || theme.Radius > 32 {
		return fmt.Errorf("opacity or corner radius is out of range")
	}
	if theme.PanelPosition != "bottom" && theme.PanelPosition != "top" {
		return fmt.Errorf("panel position must be top or bottom")
	}
	if theme.IconSet != "" {
		if !icons.ValidID(theme.IconSet) {
			return fmt.Errorf("unsupported icon set")
		}
	}
	if theme.IconFallback != "" && theme.IconFallback != "breeze" && theme.IconFallback != "breeze-dark" {
		return fmt.Errorf("unsupported fallback icon theme")
	}
	switch theme.MenuIcon {
	case "", "start-here-kde-symbolic", "view-applications", "system-search", "user-home", "preferences-system":
	default:
		return fmt.Errorf("unsupported application menu icon")
	}
	return nil
}
