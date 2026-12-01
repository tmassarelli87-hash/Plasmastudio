package icons

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (transport transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestSearchFiltersCatalogWithoutNetwork(t *testing.T) {
	original := client
	t.Cleanup(func() { client = original })
	client = &http.Client{Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
		t.Errorf("unexpected network request: %s", request.URL)
		return nil, context.Canceled
	})}
	for _, test := range []struct {
		query string
		want  []string
	}{
		{"bootstrap filled", []string{"bootstrap-filled"}},
		{"heroicons", []string{"heroicons-github", "heroicons-solid"}},
		{"no-such-set", nil},
	} {
		sets, err := Search(context.Background(), test.query)
		if err != nil || len(sets) != len(test.want) {
			t.Fatalf("search %q: %v, %v", test.query, sets, err)
		}
		for i, id := range test.want {
			if sets[i].ID != id {
				t.Errorf("search %q: got %s, want %s", test.query, sets[i].ID, id)
			}
		}
	}
	if _, err := Search(context.Background(), strings.Repeat("a", 161)); err == nil {
		t.Fatal("accepted oversized query")
	}
	if _, _, err := Details(context.Background(), "unknown"); err == nil {
		t.Fatal("accepted unknown collection")
	}
}

func TestAlternativePreviewAndPrepare(t *testing.T) {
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
		case request.URL.Host == "data.jsdelivr.com" && strings.Contains(request.URL.Path, "lucide-static"):
			status, body = 200, `{"files":[{"name":"/icons/folder.svg"},{"name":"/icons/globe.svg"},{"name":"/icons/terminal.svg"},{"name":"/icons/grid-2x2.svg"},{"name":"/icons/house.svg"}]}`
		case request.URL.Host == "cdn.jsdelivr.net" && strings.HasSuffix(request.URL.Path, "/LICENSE"):
			status, body = 200, "MIT license"
		case request.URL.Host == "cdn.jsdelivr.net" && strings.HasSuffix(request.URL.Path, ".svg"):
			status, body = 200, `<svg xmlns="http://www.w3.org/2000/svg"><path fill="currentColor" d="M0 0"/></svg>`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	if _, err := PreviewSVG(context.Background(), "lucide-direct", "folder"); err != nil {
		t.Fatalf("preview failed: %v", err)
	}
	if _, err := PreviewSVG(context.Background(), "lucide-direct", "unexpected"); err == nil {
		t.Fatal("accepted an icon outside the collection")
	}
	result, err := Prepare(context.Background(), "lucide-direct")
	if err != nil || len(result.SVG) != 5 {
		t.Fatalf("prepare failed: %v, %v", result.Names, err)
	}
}

func TestRejectUnsafeIconData(t *testing.T) {
	for _, data := range []string{`<svg><script>alert(1)</script></svg>`, `<svg><image href="https://example.com/a"/></svg>`, `<svg onload="alert(1)"></svg>`, `<!DOCTYPE svg><svg/>`, `<svg><path style="fill:url(https://example.com)"/></svg>`} {
		if validSVG([]byte(data)) {
			t.Errorf("accepted unsafe SVG %q", data)
		}
	}
	if ValidID("../unsafe") || ValidID("a/b") {
		t.Fatal("accepted unsafe icon identifier")
	}
}
