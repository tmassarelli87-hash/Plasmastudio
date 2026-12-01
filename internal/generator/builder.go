package generator

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"text/template"
	"time"

	assets "theme-studio"
	"theme-studio/internal/icons"
	"theme-studio/internal/models"
)

type templateData struct {
	models.ThemeConfig
	WallpaperExt  string
	FallbackIcons string
	ButtonShape   string
}

func Build(ctx context.Context, theme models.ThemeConfig) ([]byte, error) {
	if err := theme.Validate(); err != nil {
		return nil, fmt.Errorf("validate theme: %w", err)
	}
	data := templateData{ThemeConfig: theme, WallpaperExt: "jpg"}
	data.FallbackIcons = theme.IconFallback
	if data.FallbackIcons == "" {
		red, _ := strconv.ParseUint(theme.Background[1:3], 16, 8)
		green, _ := strconv.ParseUint(theme.Background[3:5], 16, 8)
		blue, _ := strconv.ParseUint(theme.Background[5:7], 16, 8)
		data.FallbackIcons = "breeze"
		if 299*red+587*green+114*blue < 128000 {
			data.FallbackIcons = "breeze-dark"
		}
	}
	var wallpaper []byte
	if theme.WallpaperURL != "" {
		var err error
		wallpaper, data.WallpaperExt, err = downloadWallpaper(ctx, theme.WallpaperURL)
		if err != nil {
			return nil, fmt.Errorf("download wallpaper: %w", err)
		}
	} else {
		var err error
		wallpaper, err = assets.Files.ReadFile("web/assets/landscape.jpg")
		if err != nil {
			return nil, fmt.Errorf("read default wallpaper: %w", err)
		}
	}
	files := map[string]string{
		"install.sh": "install.sh.tmpl",
		"look-and-feel/" + theme.Name + "/metadata.json":                                     "metadata.json.tmpl",
		"look-and-feel/" + theme.Name + "/contents/defaults":                                 "defaults.tmpl",
		"look-and-feel/" + theme.Name + "/contents/layouts/org.kde.plasma.desktop-layout.js": "layout.js.tmpl",
		"color-schemes/" + theme.Name + ".colors":                                            "colors.tmpl",
		"aurorae/" + theme.Name + "/metadata.json":                                           "aurorae-metadata.json.tmpl",
		"aurorae/" + theme.Name + "/" + theme.Name + "rc":                                    "auroraerc.tmpl",
		"aurorae/" + theme.Name + "/decoration.svg":                                          "decoration.svg.tmpl",
		"aurorae/" + theme.Name + "/close.svg":                                               "close.svg.tmpl",
		"aurorae/" + theme.Name + "/minimize.svg":                                            "close.svg.tmpl",
		"aurorae/" + theme.Name + "/maximize.svg":                                            "close.svg.tmpl",
		"aurorae/" + theme.Name + "/restore.svg":                                             "close.svg.tmpl",
		"desktoptheme/" + theme.Name + "/metadata.json":                                      "style-metadata.json.tmpl",
		"desktoptheme/" + theme.Name + "/colors":                                             "colors.tmpl",
		"desktoptheme/" + theme.Name + "/widgets/panel-background.svg":                       "panel.svg.tmpl",
	}
	imported, importedReady := icons.ImportedSet(theme.IconSet)
	if theme.IconSet != "" && !importedReady {
		files["icons/"+theme.Name+"-icons/index.theme"] = "icons-index.tmpl"
	}
	wallpaperPath := "wallpapers/" + theme.Name + "/contents/images/1920x1080." + data.WallpaperExt
	if wallpaper == nil {
		files[wallpaperPath] = "wallpaper.svg.tmpl"
	}
	funcs := template.FuncMap{
		"json": func(value string) string { encoded, _ := json.Marshal(value); return string(encoded) },
		"rgb": func(color string) string {
			red, _ := strconv.ParseUint(color[1:3], 16, 8)
			green, _ := strconv.ParseUint(color[3:5], 16, 8)
			blue, _ := strconv.ParseUint(color[5:7], 16, 8)
			return fmt.Sprintf("%d,%d,%d", red, green, blue)
		},
		"alpha": func(value int) string { return fmt.Sprintf("%.2f", float64(value)/100) },
	}
	var output bytes.Buffer
	compressed := gzip.NewWriter(&output)
	archive := tar.NewWriter(compressed)
	write := func(name string, content []byte, mode int64) error {
		if err := archive.WriteHeader(&tar.Header{Name: path.Join(theme.Name, name), Mode: mode, Size: int64(len(content))}); err != nil {
			return err
		}
		_, err := archive.Write(content)
		return err
	}
	for destination, source := range files {
		switch path.Base(destination) {
		case "close.svg":
			data.ButtonShape = "M8 8l8 8m0-8l-8 8"
		case "minimize.svg":
			data.ButtonShape = "M7 14h10"
		case "maximize.svg":
			data.ButtonShape = "M7 7h10v10H7z"
		case "restore.svg":
			data.ButtonShape = "M8 10h8v8H8z M10 7h8v8"
		}
		raw, err := assets.Files.ReadFile("templates/kde6/" + source)
		if err != nil {
			return nil, fmt.Errorf("read template %s: %w", source, err)
		}
		tmpl, err := template.New(source).Funcs(funcs).Parse(string(raw))
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", source, err)
		}
		var rendered bytes.Buffer
		if err := tmpl.Execute(&rendered, data); err != nil {
			return nil, fmt.Errorf("render template %s: %w", source, err)
		}
		mode := int64(0644)
		if destination == "install.sh" {
			mode = 0755
		}
		if err := write(destination, rendered.Bytes(), mode); err != nil {
			return nil, fmt.Errorf("write archive entry %s: %w", destination, err)
		}
	}
	if importedReady {
		for name, content := range imported.Files {
			if err := write("icons/"+theme.Name+"-icons/"+name, content, 0644); err != nil {
				return nil, fmt.Errorf("write imported icon theme: %w", err)
			}
		}
	} else if theme.IconSet != "" {
		iconDirectory := "icons/" + theme.Name + "-icons/"
		remote, ready := icons.Cached(theme.IconSet)
		_, bundled := icons.Lookup(theme.IconSet)
		if !ready && !bundled {
			return nil, fmt.Errorf("icon set must be downloaded before building the theme")
		}
		for destination, source := range icons.Files {
			var svg []byte
			if ready {
				svg = remote.SVG[source]
				if len(svg) == 0 {
					continue
				}
			} else {
				var err error
				svg, err = assets.Files.ReadFile("web/icon-sets/" + theme.IconSet + "/" + source + ".svg")
				if err != nil {
					return nil, fmt.Errorf("read icon %s: %w", source, err)
				}
			}
			svg = bytes.ReplaceAll(svg, []byte("currentColor"), []byte(theme.Accent))
			if end := bytes.IndexByte(svg, '>'); end > 0 && !bytes.Contains(svg[:end], []byte("fill=")) {
				svg = bytes.Replace(svg, []byte("<svg "), []byte("<svg fill=\""+theme.Accent+"\" "), 1)
			}
			svg = bytes.ReplaceAll(svg, []byte(`width="1em"`), []byte(`width="48"`))
			svg = bytes.ReplaceAll(svg, []byte(`height="1em"`), []byte(`height="48"`))
			if err := write(iconDirectory+destination, svg, 0644); err != nil {
				return nil, fmt.Errorf("write icon %s: %w", destination, err)
			}
		}
		var license []byte
		if ready {
			license = remote.License
		} else {
			var err error
			license, err = assets.Files.ReadFile("web/icon-sets/" + theme.IconSet + "/LICENSE")
			if err != nil {
				return nil, fmt.Errorf("read icon license: %w", err)
			}
		}
		if err := write(iconDirectory+"LICENSE", license, 0644); err != nil {
			return nil, fmt.Errorf("write icon license: %w", err)
		}
		if theme.IconSet == "mdi" {
			apache, err := assets.Files.ReadFile("web/icon-sets/mdi/LICENSE-APACHE-2.0")
			if err != nil {
				return nil, fmt.Errorf("read Apache icon license: %w", err)
			}
			if err := write(iconDirectory+"LICENSE-APACHE-2.0", apache, 0644); err != nil {
				return nil, fmt.Errorf("write Apache icon license: %w", err)
			}
		}
		set, _ := icons.Lookup(theme.IconSet)
		author := ""
		if ready {
			set, author = remote.Set, remote.Author
		}
		notice := fmt.Sprintf("Icons: %s (%s)\nLicense: https://spdx.org/licenses/%s.html\nAuthor: %s\nSource: %s\nModified: color and intrinsic SVG dimensions adapted for this theme.\n", set.Name, set.License, set.License, author, set.Source)
		if err := write(iconDirectory+"NOTICE", []byte(notice), 0644); err != nil {
			return nil, fmt.Errorf("write icon attribution: %w", err)
		}
	}
	if wallpaper != nil {
		if err := write(wallpaperPath, wallpaper, 0644); err != nil {
			return nil, fmt.Errorf("write wallpaper: %w", err)
		}
	}
	if err := archive.Close(); err != nil {
		return nil, fmt.Errorf("close archive: %w", err)
	}
	if err := compressed.Close(); err != nil {
		return nil, fmt.Errorf("close gzip: %w", err)
	}
	return output.Bytes(), nil
}

func downloadWallpaper(ctx context.Context, address string) ([]byte, string, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "w.wallhaven.cc" || parsed.User != nil {
		return nil, "", fmt.Errorf("wallpaper URL must use https://w.wallhaven.cc")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", fmt.Errorf("create request: %w", err)
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("request wallpaper: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("wallpaper server returned HTTP %d", resp.StatusCode)
	}
	content, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20+1))
	if err != nil {
		return nil, "", fmt.Errorf("read wallpaper: %w", err)
	}
	if len(content) > 20<<20 {
		return nil, "", fmt.Errorf("wallpaper exceeds 20 MiB")
	}
	ext := ""
	switch http.DetectContentType(content) {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	default:
		return nil, "", fmt.Errorf("wallpaper must be JPEG or PNG")
	}
	if strings.TrimSpace(address) != address {
		return nil, "", fmt.Errorf("invalid wallpaper URL")
	}
	return content, ext, nil
}
