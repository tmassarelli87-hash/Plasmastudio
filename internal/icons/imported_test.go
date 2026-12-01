package icons

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"net/netip"
	"testing"

	"github.com/ulikunitz/xz"
)

const testIndex = "[Icon Theme]\nName=Test\nDirectories=scalable/places\n[scalable/places]\nSize=48\n"
const testSVG = `<svg xmlns="http://www.w3.org/2000/svg"><path fill="#123456" d="M0 0"/></svg>`

func testTar(t *testing.T, unsafe bool) []byte {
	t.Helper()
	var raw bytes.Buffer
	writer := tar.NewWriter(&raw)
	entries := map[string]string{"Theme/index.theme": testIndex, "Theme/scalable/places/folder.svg": testSVG, "Theme/LICENSE": "example"}
	if unsafe {
		entries["../escape"] = "bad"
	}
	for name, content := range entries {
		if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return raw.Bytes()
}

func TestImportArchiveFormats(t *testing.T) {
	raw := testTar(t, false)
	for _, format := range []string{"gzip", "xz", "zip"} {
		t.Run(format, func(t *testing.T) {
			var data bytes.Buffer
			switch format {
			case "gzip":
				w := gzip.NewWriter(&data)
				_, _ = w.Write(raw)
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			case "xz":
				w, err := xz.NewWriter(&data)
				if err != nil {
					t.Fatal(err)
				}
				_, _ = w.Write(raw)
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			case "zip":
				w := zip.NewWriter(&data)
				for name, content := range map[string]string{"Theme/index.theme": testIndex, "Theme/scalable/places/folder.svg": testSVG, "Theme/LICENSE": "example"} {
					f, err := w.Create(name)
					if err != nil {
						t.Fatal(err)
					}
					_, _ = f.Write([]byte(content))
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			}
			item, err := ImportArchive(data.Bytes())
			if err != nil || string(item.Files["LICENSE"]) != "example" || item.Preview["folder"] != "scalable/places/folder.svg" {
				t.Fatalf("unexpected import: %+v, %v", item, err)
			}
		})
	}
}

func TestImportRejectsUnsafeContent(t *testing.T) {
	var data bytes.Buffer
	w := gzip.NewWriter(&data)
	_, _ = w.Write(testTar(t, true))
	_ = w.Close()
	if _, err := ImportArchive(data.Bytes()); err == nil {
		t.Fatal("accepted path traversal")
	}
	for _, svg := range []string{`<svg><script>alert(1)</script></svg>`, `<svg><image href="https://example.com/a"/></svg>`, `<svg><style>@import url(https://example.com)</style></svg>`} {
		if safeImportedSVG([]byte(svg)) {
			t.Errorf("accepted unsafe SVG %s", svg)
		}
	}
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.1.1", "::1", "::ffff:127.0.0.1"} {
		if publicIP(netip.MustParseAddr(ip)) {
			t.Errorf("accepted private address %s", ip)
		}
	}
	for _, address := range []string{"http://example.com/a", "https://user@example.com/a", "https://example.com:8080/a"} {
		if validDownloadURL(address) {
			t.Errorf("accepted unsafe URL %s", address)
		}
	}
}

func TestImportResolvesSafeSymlink(t *testing.T) {
	b := newImportBuilder()
	for name, data := range map[string]string{"Theme/index.theme": testIndex, "Theme/scalable/places/folder.svg": testSVG} {
		if err := b.add(name, []byte(data), ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.add("Theme/scalable/places/user-home.svg", nil, "folder.svg"); err != nil {
		t.Fatal(err)
	}
	item, err := b.finish()
	if err != nil || string(item.Files["scalable/places/user-home.svg"]) != testSVG {
		t.Fatalf("file symlink not materialized: %v", err)
	}
	if err := b.add("Theme/scalable@2x", nil, "scalable"); err != nil {
		t.Fatal(err)
	}
	// Directory aliases containing further links are rejected rather than expanded ambiguously.
	if _, err := b.finish(); err == nil {
		t.Fatal("accepted a nested symbolic link")
	}
	delete(b.entries, "Theme/scalable/places/user-home.svg")
	item, err = b.finish()
	if err != nil || string(item.Files["scalable@2x/places/folder.svg"]) != testSVG {
		t.Fatalf("directory symlink not materialized: %v", err)
	}
}
