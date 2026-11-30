package icons

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (transport transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestRemoteSearchAndPrepare(t *testing.T) {
	original := client
	t.Cleanup(func() { client = original })
	var mutex sync.Mutex
	var downloads []string
	var queries []string
	metadataCalls := 0
	client = &http.Client{Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
		var body string
		switch {
		case request.URL.Path == "/search":
			queries = append(queries, request.URL.Query().Get("query"))
			body = `{"icons":["test-icons:glass","test-icons:folder"],"collections":{"test-icons":{"name":"Test Icons","author":{"name":"Author"},"license":{"spdx":"MIT","url":"https://github.com/example/icons/blob/main/LICENSE"}}}}`
		case request.URL.Path == "/collections":
			metadataCalls++
			body = `{"test-icons":{"name":"Test Icons","author":{"name":"Author"},"license":{"spdx":"MIT","url":"https://github.com/example/icons/blob/main/LICENSE"}}}`
		case request.URL.Path == "/collection":
			body = `{"categories":{"desktop":["folder","home","terminal","globe","apps"]}}`
		case request.URL.Host == "raw.githubusercontent.com":
			body = "MIT License"
		case strings.HasSuffix(request.URL.Path, ".svg"):
			mutex.Lock()
			downloads = append(downloads, request.URL.Path)
			mutex.Unlock()
			body = `<svg xmlns="http://www.w3.org/2000/svg" width="1em" height="1em"><path fill="currentColor" d="M0 0"/></svg>`
		default:
			t.Errorf("unexpected URL: %s", request.URL)
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	sets, err := searchIconify(context.Background(), "nature")
	if err != nil || len(sets) != 1 || sets[0].ID != "test-icons" || sets[0].Preview != "folder" {
		t.Fatalf("unexpected search results: %v, %v", sets, err)
	}
	if len(queries) == 0 || !strings.HasPrefix(queries[0], "folder ") {
		t.Fatalf("search did not target desktop icons: %v", queries)
	}
	result, err := Prepare(context.Background(), "test-icons")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.SVG) != 5 || len(downloads) != 5 || string(result.License) != "MIT License" {
		t.Fatalf("unexpected prepared icons: %v, %v", result.Names, downloads)
	}
	if metadataCalls != 0 {
		t.Fatalf("metadata was unnecessarily fetched %d times", metadataCalls)
	}
	if _, ok := Cached("test-icons"); !ok {
		t.Fatal("prepared set was not cached")
	}
}

func TestDesktopSearchWords(t *testing.T) {
	if got := DesktopSearchWords("minimal glass"); got != "outline" {
		t.Fatalf("unexpected glass style: %q", got)
	}
	if got := DesktopSearchWords("rounded, neon"); got != "rounded outline" {
		t.Fatalf("unexpected style terms: %q", got)
	}
}

func TestAlternativeSourceWhenIconifyUnavailable(t *testing.T) {
	original := client
	t.Cleanup(func() {
		client = original
		detailsCache.Lock()
		delete(detailsCache.sets, "lucide-direct")
		detailsCache.Unlock()
		prepared.Lock()
		delete(prepared.sets, "lucide-direct")
		prepared.Unlock()
	})
	client = &http.Client{Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
		status, body := 404, ""
		switch {
		case request.URL.Host == "api.iconify.design":
			status = 429
		case request.URL.Host == "data.jsdelivr.com" && strings.Contains(request.URL.Path, "lucide-static"):
			status, body = 200, `{"files":[{"name":"/icons/folder.svg"},{"name":"/icons/globe.svg"},{"name":"/icons/terminal.svg"},{"name":"/icons/grid-2x2.svg"},{"name":"/icons/house.svg"}]}`
		case request.URL.Host == "cdn.jsdelivr.net" && strings.HasSuffix(request.URL.Path, "/LICENSE"):
			status, body = 200, "MIT license"
		case request.URL.Host == "cdn.jsdelivr.net" && strings.HasSuffix(request.URL.Path, ".svg"):
			status, body = 200, `<svg xmlns="http://www.w3.org/2000/svg"><path fill="currentColor" d="M0 0"/></svg>`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	sets, err := Search(context.Background(), "minimal")
	if err != nil || len(sets) != 1 || sets[0].ID != "lucide-direct" {
		t.Fatalf("alternative search failed: %v, %v", sets, err)
	}
	for _, key := range []string{"folder", "browser", "terminal", "menu"} {
		if sets[0].PreviewIcons[key] == "" {
			t.Fatalf("missing %s preview", key)
		}
	}
	if _, err := PreviewSVG(context.Background(), "lucide-direct", "folder"); err != nil {
		t.Fatalf("preview failed: %v", err)
	}
	if _, err := PreviewSVG(context.Background(), "lucide-direct", "unexpected"); err == nil {
		t.Fatal("accepted an icon outside the collection")
	}
	result, err := Prepare(context.Background(), "lucide-direct")
	if err != nil || len(result.SVG) != 5 {
		t.Fatalf("alternative prepare failed: %v, %v", result.Names, err)
	}
}

func TestRejectUnsafeIconData(t *testing.T) {
	for _, data := range []string{`<svg><script>alert(1)</script></svg>`, `<svg><image href="https://example.com/a"/></svg>`, `<svg onload="alert(1)"></svg>`, `<!DOCTYPE svg><svg/>`, `<svg><path style="fill:url(https://example.com)"/></svg>`} {
		if validSVG([]byte(data)) {
			t.Errorf("accepted unsafe SVG %q", data)
		}
	}
	for _, address := range []string{"http://github.com/a/b/blob/main/LICENSE", "https://github.com@localhost/a/b/blob/main/LICENSE", "https://github.com/a/b/blob/main/../../key", "https://github.com/a/b/blob/main/LICENSE?x=1"} {
		if _, ok := licenseURL(address); ok {
			t.Errorf("accepted unsafe license URL %q", address)
		}
	}
	if ValidID("../unsafe") || ValidID("a/b") {
		t.Fatal("accepted unsafe icon identifier")
	}
}
