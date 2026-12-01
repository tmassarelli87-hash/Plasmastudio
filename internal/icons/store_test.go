package icons

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSearchStorePaginationAndSafeLinks(t *testing.T) {
	original := storeClient
	t.Cleanup(func() { storeClient = original })
	storeClient = &http.Client{Transport: transportFunc(func(request *http.Request) (*http.Response, error) {
		query := request.URL.Query()
		if request.URL.Host != "api.opendesktop.org" || query.Get("categories") != "132" || query.Get("page") != "1" || query.Get("search") != "dark" {
			t.Errorf("unexpected request: %s", request.URL)
		}
		body := `<ocs><meta><statuscode>100</statuscode><totalitems>21</totalitems><itemsperpage>10</itemsperpage></meta><data>` +
			`<content><id>123</id><name>Dark</name><personid>Author</personid><previewpic1>https://images.pling.com/image.png</previewpic1></content>` +
			`<content><id>456</id><name>Other</name><previewpic1>https://evil.example/image.png</previewpic1></content>` +
			`<content><id>bad/id</id><name>Invalid</name></content></data></ocs>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	result, err := SearchStore(context.Background(), "dark", 2)
	if err != nil || len(result.Items) != 2 || !result.HasMore || result.Page != 2 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
	if result.Items[0].URL != "https://store.kde.org/p/123" || result.Items[0].Image == "" || result.Items[1].Image != "" {
		t.Fatalf("unsafe or missing links: %+v", result.Items)
	}
}

func TestSearchStoreEmptyAndFailure(t *testing.T) {
	original := storeClient
	t.Cleanup(func() { storeClient = original })
	body := `<ocs><meta><statuscode>100</statuscode><totalitems>0</totalitems><itemsperpage>0</itemsperpage></meta><data/></ocs>`
	storeClient = &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	result, err := SearchStore(context.Background(), "none", 1)
	if err != nil || len(result.Items) != 0 || result.HasMore {
		t.Fatalf("unexpected empty result: %+v, %v", result, err)
	}
	body = `<ocs><meta><statuscode>500</statuscode></meta></ocs>`
	if _, err := SearchStore(context.Background(), "", 1); err == nil {
		t.Fatal("accepted upstream error")
	}
}
