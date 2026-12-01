package wallpapers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (transport transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestSearchPreservesPageAndAllResults(t *testing.T) {
	original := searchClient
	t.Cleanup(func() { searchClient = original })
	searchClient = &http.Client{Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
		query := request.URL.Query()
		if query.Get("q") != "mountains" || query.Get("page") != "2" || query.Get("purity") != "100" {
			t.Errorf("unexpected query: %v", query)
		}
		items := make([]string, 24)
		for i := range items {
			items[i] = fmt.Sprintf(`{"id":"%06d"}`, i)
		}
		body := `{"data":[` + strings.Join(items, ",") + `],"meta":{"current_page":2,"last_page":3}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	result, err := Search(context.Background(), "mountains", 2)
	if err != nil || len(result.Wallpapers) != 24 || result.CurrentPage != 2 || result.LastPage != 3 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
}

func TestSearchRejectsInvalidPagination(t *testing.T) {
	original := searchClient
	t.Cleanup(func() { searchClient = original })
	searchClient = &http.Client{Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[],"meta":{"current_page":1,"last_page":3}}`)), Header: make(http.Header)}, nil
	})}
	if _, err := Search(context.Background(), "mountains", 0); err == nil {
		t.Fatal("accepted invalid page")
	}
	if _, err := Search(context.Background(), "mountains", 2); err == nil {
		t.Fatal("accepted incorrect upstream page")
	}
}
