package icons

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type collectionInfo struct {
	Name    string `json:"name"`
	License struct {
		SPDX string `json:"spdx"`
		URL  string `json:"url"`
	} `json:"license"`
	Author struct {
		Name string `json:"name"`
	} `json:"author"`
}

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

type cachedMetadata struct {
	info    collectionInfo
	expires time.Time
}

var metadataCache = struct {
	sync.RWMutex
	sets map[string]cachedMetadata
}{sets: make(map[string]cachedMetadata)}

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

func licenseURL(address string) (string, bool) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "github.com" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	parts := strings.Split(strings.TrimPrefix(parsed.Path, "/"), "/")
	if len(parts) < 5 || parts[2] != "blob" {
		return "", false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return "https://raw.githubusercontent.com/" + parts[0] + "/" + parts[1] + "/" + strings.Join(parts[3:], "/"), true
}

func validCollection(id string, info collectionInfo) bool {
	_, ok := licenseURL(info.License.URL)
	return ValidID(id) && ok && (info.License.SPDX == "MIT" || info.License.SPDX == "Apache-2.0") && info.Name != "" && len(info.Name) <= 120
}

func storeMetadata(id string, info collectionInfo) {
	metadataCache.Lock()
	if len(metadataCache.sets) >= 128 {
		for old := range metadataCache.sets {
			delete(metadataCache.sets, old)
			break
		}
	}
	metadataCache.sets[id] = cachedMetadata{info: info, expires: time.Now().Add(10 * time.Minute)}
	metadataCache.Unlock()
}

func collectionMetadata(ctx context.Context, id string) (collectionInfo, error) {
	metadataCache.RLock()
	cached, found := metadataCache.sets[id]
	metadataCache.RUnlock()
	if found && time.Now().Before(cached.expires) {
		return cached.info, nil
	}
	data, err := fetch(ctx, "https://api.iconify.design/collections?"+url.Values{"prefixes": {id}}.Encode(), 1<<20)
	if err != nil {
		return collectionInfo{}, err
	}
	var response map[string]collectionInfo
	if err := json.Unmarshal(data, &response); err != nil || !validCollection(id, response[id]) {
		return collectionInfo{}, fmt.Errorf("icon collection or license is unsupported")
	}
	storeMetadata(id, response[id])
	return response[id], nil
}

func DesktopSearchWords(query string) string {
	styles := map[string]string{
		"glass": "outline", "glassmorphism": "outline", "minimal": "outline", "minimalist": "outline", "minimalista": "outline",
		"neon": "outline", "lineart": "line", "linear": "line", "flat": "filled",
	}
	seen := make(map[string]bool)
	var words []string
	for _, word := range strings.Fields(strings.ToLower(query)) {
		word = strings.Trim(word, ",.;:!?()[]{}\"'")
		if style, ok := styles[word]; ok {
			word = style
		}
		if word != "" && !seen[word] {
			words = append(words, word)
			seen[word] = true
		}
		if len(words) == 3 {
			break
		}
	}
	return strings.Join(words, " ")
}

func Search(ctx context.Context, query string) ([]Set, error) {
	if len(query) > 160 {
		return nil, fmt.Errorf("icon search query too long")
	}
	var alternativesFound []Set
	var worker sync.WaitGroup
	worker.Add(1)
	go func() { defer worker.Done(); alternativesFound = searchAlternatives(ctx) }()
	iconify, err := searchIconify(ctx, query)
	worker.Wait()
	if err != nil && len(alternativesFound) == 0 {
		return nil, err
	}
	var result []Set
	for _, set := range alternativesFound {
		if alternativeMatches(set, query) {
			result = append(result, set)
		}
	}
	for _, set := range alternativesFound {
		if !alternativeMatches(set, query) {
			result = append(result, set)
		}
	}
	result = append(result, iconify...)
	if len(result) > 18 {
		result = result[:18]
	}
	return result, nil
}

func searchIconify(ctx context.Context, query string) ([]Set, error) {
	if len(query) > 160 {
		return nil, fmt.Errorf("icon search query too long")
	}
	words := strings.Fields(DesktopSearchWords(query))
	searches := []string{}
	if len(words) > 0 {
		searches = append(searches, "folder "+strings.Join(words, " "))
	}
	for _, word := range words {
		searches = append(searches, "folder "+word)
	}
	searches = append(searches, "folder")
	seen := make(map[string]bool)
	var result []Set
	for _, word := range searches {
		if word == "" {
			continue
		}
		address := "https://api.iconify.design/search?" + url.Values{"query": {word}, "limit": {"96"}}.Encode()
		data, err := fetch(ctx, address, 2<<20)
		if err != nil {
			return nil, err
		}
		var response struct {
			Icons       []string                  `json:"icons"`
			Collections map[string]collectionInfo `json:"collections"`
		}
		if err := json.Unmarshal(data, &response); err != nil {
			return nil, fmt.Errorf("decode icon search: %w", err)
		}
		for _, icon := range response.Icons {
			parts := strings.Split(icon, ":")
			if len(parts) != 2 || !ValidID(parts[1]) || !strings.Contains(parts[1], "folder") || seen[parts[0]] {
				continue
			}
			info, ok := response.Collections[parts[0]]
			if !ok || !validCollection(parts[0], info) {
				continue
			}
			storeMetadata(parts[0], info)
			seen[parts[0]] = true
			result = append(result, Set{ID: parts[0], Name: info.Name, Description: info.Author.Name, License: info.License.SPDX, Source: "https://icon-sets.iconify.design/" + parts[0] + "/", Preview: parts[1]})
			if len(result) == 18 {
				return result, nil
			}
		}
	}
	return result, nil
}

var wanted = map[string][]string{
	"folder":   {"folder", "folder-fill", "folder-filled", "folder-bold"},
	"home":     {"home", "house", "home-fill", "house-fill"},
	"document": {"file-document", "file-text", "document", "file"},
	"image":    {"image", "photo", "picture"},
	"download": {"download", "download-simple", "folder-download"},
	"browser":  {"globe", "world", "web", "language"},
	"terminal": {"terminal", "console", "terminal-window"},
	"settings": {"settings", "cog", "gear"},
	"disk":     {"hard-drive", "harddisk", "device-desktop", "computer"},
	"trash":    {"trash", "delete", "trash-can"},
	"menu":     {"apps", "layout-grid", "grid", "squares-four", "view-applications", "menu"},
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
	if isAlternative(id) {
		return alternativeDetails(ctx, id)
	}
	info, err := collectionMetadata(ctx, id)
	if err != nil {
		return Set{}, nil, err
	}
	data, err := fetch(ctx, "https://api.iconify.design/collection?"+url.Values{"prefix": {id}}.Encode(), 8<<20)
	if err != nil {
		return Set{}, nil, err
	}
	var response struct {
		Categories    map[string][]string `json:"categories"`
		Uncategorized []string            `json:"uncategorized"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return Set{}, nil, fmt.Errorf("decode icon collection: %w", err)
	}
	available := append([]string(nil), response.Uncategorized...)
	for _, names := range response.Categories {
		available = append(available, names...)
	}
	sort.Strings(available)
	selected := make(map[string]string)
	for key, candidates := range wanted {
		bestScore := -1
		for _, name := range available {
			if !ValidID(name) {
				continue
			}
			for priority, candidate := range candidates {
				score := -1
				if name == candidate {
					score = 1000 - priority*20
				} else if strings.HasPrefix(name, candidate+"-") {
					score = 700 - priority*20 - len(name)
				} else if strings.HasSuffix(name, "-"+candidate) {
					score = 500 - priority*20 - len(name)
				}
				if score > bestScore {
					bestScore = score
					selected[key] = name
				}
			}
		}
	}
	seenIcons := make(map[string]bool)
	for _, key := range []string{"folder", "browser", "terminal", "menu"} {
		if selected[key] == "" {
			return Set{}, nil, fmt.Errorf("collection lacks four basic desktop icons")
		}
		if seenIcons[selected[key]] {
			return Set{}, nil, fmt.Errorf("collection lacks distinct desktop icons")
		}
		seenIcons[selected[key]] = true
	}
	item := info
	set := Set{ID: id, Name: item.Name, Description: item.Author.Name, License: item.License.SPDX, Source: "https://icon-sets.iconify.design/" + id + "/"}
	detailsCache.Lock()
	if len(detailsCache.sets) >= 128 {
		for old := range detailsCache.sets {
			delete(detailsCache.sets, old)
			break
		}
	}
	detailsCache.sets[id] = cachedDetails{set: set, names: selected, expires: time.Now().Add(10 * time.Minute)}
	detailsCache.Unlock()
	return set, selected, nil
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
	var licenseAddress, author string
	if source, ok := alternatives[id]; ok {
		licenseAddress, author = source.licenseURL, source.author
	} else {
		info, err := collectionMetadata(ctx, id)
		if err != nil {
			return Prepared{}, fmt.Errorf("fetch icon license metadata: %w", err)
		}
		licenseAddress, _ = licenseURL(info.License.URL)
		author = info.Author.Name
	}
	license, err := fetch(ctx, licenseAddress, 256<<10)
	if err != nil {
		return Prepared{}, fmt.Errorf("fetch icon license: %w", err)
	}
	if len(bytes.TrimSpace(license)) == 0 {
		return Prepared{}, fmt.Errorf("icon license is empty")
	}
	data := Prepared{Set: set, Author: author, License: license, SVG: make(map[string][]byte), Names: make(map[string]string)}
	var mutex sync.Mutex
	var workers sync.WaitGroup
	for key, name := range names {
		workers.Add(1)
		go func(key, name string) {
			defer workers.Done()
			address := "https://api.iconify.design/" + id + "/" + name + ".svg"
			if isAlternative(id) {
				address, _ = alternativeURL(id, name)
			}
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
	address := "https://api.iconify.design/" + id + "/" + name + ".svg"
	if isAlternative(id) {
		address, _ = alternativeURL(id, name)
	}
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
