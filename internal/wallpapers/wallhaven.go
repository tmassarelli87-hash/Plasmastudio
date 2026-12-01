package wallpapers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"
)

var thumbnailPath = regexp.MustCompile(`^/small/[a-z0-9]{2}/[a-z0-9]{6}\.jpg$`)

type Wallpaper struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	Resolution string `json:"resolution"`
	Thumbs     struct {
		Small    string `json:"small"`
		Original string `json:"original"`
	} `json:"thumbs"`
}

type SearchResult struct {
	Wallpapers  []Wallpaper `json:"wallpapers"`
	CurrentPage int         `json:"currentPage"`
	LastPage    int         `json:"lastPage"`
}

var searchClient = &http.Client{Timeout: 20 * time.Second}

func Search(ctx context.Context, query string, page int) (SearchResult, error) {
	if page < 1 {
		return SearchResult{}, fmt.Errorf("invalid wallpaper page")
	}
	params := url.Values{"q": {query}, "page": {strconv.Itoa(page)}, "purity": {"100"}, "sorting": {"relevance"}, "atleast": {"1920x1080"}}
	if key := os.Getenv("WALLHAVEN_API_KEY"); key != "" {
		params.Set("apikey", key)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://wallhaven.cc/api/v1/search?"+params.Encode(), nil)
	if err != nil {
		return SearchResult{}, fmt.Errorf("create wallpaper request: %w", err)
	}
	resp, err := searchClient.Do(req)
	if err != nil {
		return SearchResult{}, fmt.Errorf("search wallpapers: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return SearchResult{}, fmt.Errorf("Wallhaven returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Data []Wallpaper `json:"data"`
		Meta struct {
			CurrentPage int `json:"current_page"`
			LastPage    int `json:"last_page"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result); err != nil {
		return SearchResult{}, fmt.Errorf("decode wallpapers: %w", err)
	}
	if result.Meta.CurrentPage != page || result.Meta.LastPage < 0 {
		return SearchResult{}, fmt.Errorf("invalid Wallhaven pagination")
	}
	return SearchResult{Wallpapers: result.Data, CurrentPage: result.Meta.CurrentPage, LastPage: result.Meta.LastPage}, nil
}

func ReferenceImage(ctx context.Context, address string) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "th.wallhaven.cc" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || !thumbnailPath.MatchString(parsed.Path) {
		return "", fmt.Errorf("invalid Wallhaven thumbnail URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", fmt.Errorf("create reference image request: %w", err)
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download reference image: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("reference image server returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
	if err != nil {
		return "", fmt.Errorf("read reference image: %w", err)
	}
	if len(data) > 2<<20 {
		return "", fmt.Errorf("reference image exceeds 2 MiB")
	}
	contentType := http.DetectContentType(data)
	if contentType != "image/jpeg" && contentType != "image/png" && contentType != "image/webp" {
		return "", fmt.Errorf("invalid reference image format")
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
