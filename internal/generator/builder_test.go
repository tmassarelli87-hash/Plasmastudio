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

	"theme-studio/internal/models"
)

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
	if !strings.Contains(string(entries["solstice/icons/solstice-icons/scalable/places/folder.svg"]), theme.Accent) {
		t.Error("icon does not use theme accent")
	}
	if !strings.Contains(string(entries["solstice/icons/solstice-icons/index.theme"]), "Inherits=breeze,hicolor") {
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
