package icons

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Prepared struct {
	Set     Set
	Author  string
	License []byte
	SVG     map[string][]byte
	Names   map[string]string
}

var prepared = struct {
	sync.RWMutex
	sets map[string]Prepared
}{sets: make(map[string]Prepared)}

type cachedDetails struct {
	set     Set
	names   map[string]string
	expires time.Time
}

var detailsCache = struct {
	sync.RWMutex
	sets map[string]cachedDetails
}{sets: make(map[string]cachedDetails)}

var client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func fetch(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("create icon request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch icons: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("icon service returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read icon response: %w", err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("icon response exceeds limit")
	}
	return body, nil
}

func Search(_ context.Context, query string) ([]Set, error) {
	if len(query) > 160 {
		return nil, fmt.Errorf("icon search query too long")
	}
	result := []Set{}
	for _, set := range Catalog() {
		if alternativeMatches(set, query) {
			result = append(result, set)
		}
	}
	return result, nil
}

func Details(ctx context.Context, id string) (Set, map[string]string, error) {
	if !ValidID(id) {
		return Set{}, nil, fmt.Errorf("invalid icon set")
	}
	detailsCache.RLock()
	cached, found := detailsCache.sets[id]
	detailsCache.RUnlock()
	if found && time.Now().Before(cached.expires) {
		return cached.set, cached.names, nil
	}
	return alternativeDetails(ctx, id)
}

func validSVG(data []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	root := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return root
		}
		if err != nil {
			return false
		}
		switch element := token.(type) {
		case xml.StartElement:
			name := strings.ToLower(element.Name.Local)
			if !root {
				if name != "svg" {
					return false
				}
				root = true
			}
			switch name {
			case "svg", "g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "title":
			default:
				return false
			}
			for _, attr := range element.Attr {
				name, value := strings.ToLower(attr.Name.Local), strings.ToLower(attr.Value)
				if strings.HasPrefix(name, "on") || name == "href" || name == "style" || strings.Contains(value, "url(") || strings.Contains(value, "javascript:") {
					return false
				}
			}
		case xml.Directive, xml.ProcInst:
			return false
		}
	}
}

func Prepare(ctx context.Context, id string) (Prepared, error) {
	set, names, err := Details(ctx, id)
	if err != nil {
		return Prepared{}, err
	}
	source := alternatives[id]
	license, err := fetch(ctx, source.licenseURL, 256<<10)
	if err != nil {
		return Prepared{}, fmt.Errorf("fetch icon license: %w", err)
	}
	if len(bytes.TrimSpace(license)) == 0 {
		return Prepared{}, fmt.Errorf("icon license is empty")
	}
	data := Prepared{Set: set, Author: source.author, License: license, SVG: make(map[string][]byte), Names: make(map[string]string)}
	var mutex sync.Mutex
	var workers sync.WaitGroup
	for key, name := range names {
		workers.Add(1)
		go func(key, name string) {
			defer workers.Done()
			address, _ := alternativeURL(id, name)
			svg, err := fetch(ctx, address, 128<<10)
			if err == nil && validSVG(svg) {
				mutex.Lock()
				data.SVG[key] = svg
				data.Names[key] = name
				mutex.Unlock()
			}
		}(key, name)
	}
	workers.Wait()
	for _, key := range []string{"folder", "browser", "terminal", "menu"} {
		if len(data.SVG[key]) == 0 {
			return Prepared{}, fmt.Errorf("could not download four safe desktop icons")
		}
	}
	prepared.Lock()
	if len(prepared.sets) >= 16 {
		for old := range prepared.sets {
			delete(prepared.sets, old)
			break
		}
	}
	prepared.sets[id] = data
	prepared.Unlock()
	return data, nil
}

func PreviewSVG(ctx context.Context, id, name string) ([]byte, error) {
	if !ValidID(id) || !ValidID(name) {
		return nil, fmt.Errorf("invalid icon")
	}
	_, names, err := Details(ctx, id)
	if err != nil {
		return nil, err
	}
	allowed := false
	for _, value := range names {
		if value == name {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("icon not in collection preview")
	}
	address, _ := alternativeURL(id, name)
	svg, err := fetch(ctx, address, 128<<10)
	if err != nil {
		return nil, err
	}
	if !validSVG(svg) {
		return nil, fmt.Errorf("invalid SVG")
	}
	return svg, nil
}

func Cached(id string) (Prepared, bool) {
	prepared.RLock()
	defer prepared.RUnlock()
	data, ok := prepared.sets[id]
	return data, ok
}
