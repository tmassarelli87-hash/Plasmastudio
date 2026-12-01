package generator

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"theme-studio/internal/icons"
	"theme-studio/internal/models"
)

func TestBuildIncludesImportedThemeUnchanged(t *testing.T) {
	index := "[Icon Theme]\nName=Test\nDirectories=scalable/places\n[scalable/places]\nSize=48\n"
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><path fill="#123456" d="M0 0"/></svg>`
	item, err := icons.ImportFiles(map[string][]byte{"Theme/index.theme": []byte(index), "Theme/scalable/places/folder.svg": []byte(svg), "Theme/LICENSE": []byte("example")})
	if err != nil {
		t.Fatal(err)
	}
	theme := models.DefaultTheme()
	theme.IconSet = item.ID
	archive, err := Build(context.Background(), theme)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	found := map[string]string{}
	tr := tar.NewReader(reader)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(header.Name, "solstice/icons/solstice-icons/") {
			content, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			found[strings.TrimPrefix(header.Name, "solstice/icons/solstice-icons/")] = string(content)
		}
	}
	if found["index.theme"] != index || found["scalable/places/folder.svg"] != svg || found["LICENSE"] != "example" {
		t.Fatalf("imported theme changed or incomplete: %v", found)
	}
}

func TestBuildAndInstall(t *testing.T) {
	theme := models.DefaultTheme()
	theme.IconSet = "mdi"
	theme.MenuIcon = "system-search"
	archive, err := Build(context.Background(), theme)
	if err != nil {
		t.Fatal(err)
	}
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(compressed)
	root := t.TempDir()
	entries := map[string][]byte{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		entries[header.Name] = content
		destination := filepath.Join(root, filepath.FromSlash(header.Name))
		if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, content, os.FileMode(header.Mode)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"solstice/install.sh", "solstice/look-and-feel/solstice/metadata.json", "solstice/color-schemes/solstice.colors", "solstice/aurorae/solstice/decoration.svg", "solstice/desktoptheme/solstice/widgets/panel-background.svg", "solstice/wallpapers/solstice/contents/images/1920x1080.jpg", "solstice/icons/solstice-icons/index.theme", "solstice/icons/solstice-icons/LICENSE", "solstice/icons/solstice-icons/NOTICE", "solstice/icons/solstice-icons/scalable/places/folder.svg"} {
		if len(entries[name]) == 0 {
			t.Errorf("missing archive entry %s", name)
		}
	}
	var metadata map[string]any
	if err := json.Unmarshal(entries["solstice/look-and-feel/solstice/metadata.json"], &metadata); err != nil {
		t.Fatalf("invalid metadata: %v", err)
	}
	if !strings.Contains(string(entries["solstice/color-schemes/solstice.colors"]), "BackgroundNormal=21,26,30") {
		t.Error("incorrect KDE RGB color")
	}
	for _, button := range []string{"close", "minimize", "maximize", "restore"} {
		for _, state := range []string{"active-center", "inactive-center", "hover-center", "pressed-center"} {
			if !strings.Contains(string(entries["solstice/aurorae/solstice/"+button+".svg"]), `id="`+state+`"`) {
				t.Errorf("%s button missing %s", button, state)
			}
		}
	}
	if !strings.Contains(string(entries["solstice/icons/solstice-icons/scalable/places/folder.svg"]), theme.Accent) {
		t.Error("icon does not use theme accent")
	}
	if !strings.Contains(string(entries["solstice/icons/solstice-icons/index.theme"]), "Inherits=breeze-dark,breeze,hicolor") {
		t.Error("icon theme does not specify a fallback")
	}
	if !strings.Contains(string(entries["solstice/look-and-feel/solstice/contents/layouts/org.kde.plasma.desktop-layout.js"]), `launcher.writeConfig("icon", "system-search")`) {
		t.Error("layout does not configure the chosen launcher icon")
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0755); err != nil {
		t.Fatal(err)
	}
	for _, utility := range []string{"mkdir", "cp", "dirname"} {
		binary, err := exec.LookPath(utility)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(binary, filepath.Join(bin, utility)); err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(root, "home")
	for attempt := 0; attempt < 2; attempt++ {
		cmd := exec.Command("/bin/sh", filepath.Join(root, "solstice/install.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin}
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("install attempt %d: %s: %v", attempt, output, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".local/share/plasma/look-and-feel/solstice/metadata.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local/share/plasma/look-and-feel/solstice/solstice")); !os.IsNotExist(err) {
		t.Error("reinstall created a nested theme directory")
	}
	if _, err := os.Stat(filepath.Join(home, ".local/share/icons/solstice-icons/scalable/places/folder.svg")); err != nil {
		t.Fatal(err)
	}
}

func TestRejectUnsafeInput(t *testing.T) {
	for _, name := range []string{"../escape", "bad;command", "", "space name"} {
		theme := models.DefaultTheme()
		theme.Name = name
		if _, err := Build(context.Background(), theme); err == nil {
			t.Errorf("accepted unsafe name %q", name)
		}
	}
	for _, address := range []string{"http://w.wallhaven.cc/image.jpg", "https://localhost/image.jpg", "https://w.wallhaven.cc@localhost/image.jpg", "https://w.wallhaven.cc:443/image.jpg"} {
		theme := models.DefaultTheme()
		theme.WallpaperURL = address
		if _, err := Build(context.Background(), theme); err == nil {
			t.Errorf("accepted unsafe wallpaper URL %q", address)
		}
	}
	theme := models.DefaultTheme()
	theme.Accent = "#fff"
	if _, err := Build(context.Background(), theme); err == nil {
		t.Error("accepted invalid color")
	}
	theme = models.DefaultTheme()
	theme.IconSet = "../../unsafe"
	if _, err := Build(context.Background(), theme); err == nil {
		t.Error("accepted unsafe icon set")
	}
	theme = models.DefaultTheme()
	theme.MenuIcon = `"; malicious()`
	if _, err := Build(context.Background(), theme); err == nil {
		t.Error("accepted unsafe menu icon")
	}
}

func TestAllIconSetsBuild(t *testing.T) {
	for _, id := range []string{"mdi", "tabler", "ph"} {
		theme := models.DefaultTheme()
		theme.IconSet = id
		if _, err := Build(context.Background(), theme); err != nil {
			t.Errorf("build icon set %s: %v", id, err)
		}
	}
}

func TestFallbackValidation(t *testing.T) {
	for _, fallback := range []string{"", "breeze", "breeze-dark"} {
		theme := models.DefaultTheme()
		theme.IconFallback = fallback
		if err := theme.Validate(); err != nil {
			t.Errorf("valid fallback %q: %v", fallback, err)
		}
	}
	theme := models.DefaultTheme()
	theme.IconFallback = "breeze\nhacked"
	if err := theme.Validate(); err == nil {
		t.Fatal("accepted invalid fallback")
	}
}

func TestFallbackSelection(t *testing.T) {
	for _, test := range []struct{ background, fallback, expected string }{
		{"#ffffff", "", "Inherits=breeze,hicolor"},
		{"#000000", "", "Inherits=breeze-dark,breeze,hicolor"},
		{"#ffffff", "breeze-dark", "Inherits=breeze-dark,breeze,hicolor"},
		{"#000000", "breeze", "Inherits=breeze,hicolor"},
	} {
		theme := models.DefaultTheme()
		theme.IconSet, theme.Background, theme.IconFallback = "mdi", test.background, test.fallback
		archive, err := Build(context.Background(), theme)
		if err != nil {
			t.Fatal(err)
		}
		compressed, err := gzip.NewReader(bytes.NewReader(archive))
		if err != nil {
			t.Fatal(err)
		}
		reader := tar.NewReader(compressed)
		found := false
		for {
			header, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(header.Name, "/index.theme") {
				content, err := io.ReadAll(reader)
				if err != nil {
					t.Fatal(err)
				}
				found = strings.Contains(string(content), test.expected)
				break
			}
		}
		_ = compressed.Close()
		if !found {
			t.Errorf("background %s, fallback %s: missing %s", test.background, test.fallback, test.expected)
		}
	}
}
