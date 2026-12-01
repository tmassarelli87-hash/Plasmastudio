package icons

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type StoreItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Author  string `json:"author"`
	Summary string `json:"summary"`
	Image   string `json:"image,omitempty"`
	URL     string `json:"url"`
}

type StorePage struct {
	Items   []StoreItem `json:"items"`
	Page    int         `json:"page"`
	HasMore bool        `json:"hasMore"`
}

var storeClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var storeID = regexp.MustCompile(`^[0-9]{1,12}$`)

func SearchStore(ctx context.Context, query string, page int) (StorePage, error) {
	if len(query) > 160 || page < 1 || page > 100 {
		return StorePage{}, fmt.Errorf("invalid store search")
	}
	params := url.Values{"categories": {"132"}, "page": {strconv.Itoa(page - 1)}, "sortmode": {"new"}}
	if query != "" {
		params.Set("search", query)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.opendesktop.org/ocs/v1/content/data?"+params.Encode(), nil)
	if err != nil {
		return StorePage{}, fmt.Errorf("create KDE Store search: %w", err)
	}
	response, err := storeClient.Do(req)
	if err != nil {
		return StorePage{}, fmt.Errorf("search KDE Store: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return StorePage{}, fmt.Errorf("KDE Store returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20+1))
	if err != nil || len(body) > 8<<20 {
		return StorePage{}, fmt.Errorf("KDE Store response is unavailable or too large")
	}
	var payload struct {
		Meta struct {
			Status   int `xml:"statuscode"`
			Total    int `xml:"totalitems"`
			PageSize int `xml:"itemsperpage"`
		} `xml:"meta"`
		Content []struct {
			ID      string `xml:"id"`
			Name    string `xml:"name"`
			Author  string `xml:"personid"`
			Summary string `xml:"summary"`
			Image   string `xml:"previewpic1"`
		} `xml:"data>content"`
	}
	if err := xml.Unmarshal(body, &payload); err != nil {
		return StorePage{}, fmt.Errorf("decode KDE Store response: %w", err)
	}
	if payload.Meta.Status != 100 || payload.Meta.Total < 0 || payload.Meta.PageSize < 0 || (payload.Meta.Total > 0 && payload.Meta.PageSize == 0) {
		return StorePage{}, fmt.Errorf("invalid KDE Store response")
	}
	result := StorePage{Items: []StoreItem{}, Page: page, HasMore: page < 100 && page*payload.Meta.PageSize < payload.Meta.Total}
	for _, item := range payload.Content {
		if !storeID.MatchString(item.ID) || strings.TrimSpace(item.Name) == "" {
			continue
		}
		image := ""
		if parsed, err := url.Parse(item.Image); err == nil && parsed.Scheme == "https" && parsed.Host == "images.pling.com" && parsed.User == nil && parsed.Fragment == "" {
			image = parsed.String()
		}
		result.Items = append(result.Items, StoreItem{ID: item.ID, Name: item.Name, Author: item.Author, Summary: item.Summary, Image: image, URL: "https://store.kde.org/p/" + item.ID})
	}
	return result, nil
}
