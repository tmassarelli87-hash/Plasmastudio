package icons

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

type alternative struct {
	set        Set
	indexURL   string
	rootURL    string
	licenseURL string
	icons      map[string]string
	github     bool
	author     string
}

var alternatives = map[string]alternative{
	"lucide-direct":    {set: Set{ID: "lucide-direct", Name: "Lucide", Description: "Linee essenziali", License: "MIT", Source: "https://lucide.dev/icons/", Provider: "jsDelivr"}, author: "Lucide Contributors", indexURL: "https://data.jsdelivr.com/v1/package/npm/lucide-static@0.468.0/flat", rootURL: "https://cdn.jsdelivr.net/npm/lucide-static@0.468.0/icons/", licenseURL: "https://cdn.jsdelivr.net/npm/lucide-static@0.468.0/LICENSE", icons: map[string]string{"folder": "folder", "home": "house", "browser": "globe", "terminal": "terminal", "menu": "grid-2x2", "document": "file-text", "image": "image", "download": "download", "settings": "settings", "disk": "hard-drive", "trash": "trash"}},
	"bootstrap-direct": {set: Set{ID: "bootstrap-direct", Name: "Bootstrap Icons", Description: "Geometrico e nitido", License: "MIT", Source: "https://icons.getbootstrap.com/", Provider: "jsDelivr"}, author: "The Bootstrap Authors", indexURL: "https://data.jsdelivr.com/v1/package/npm/bootstrap-icons@1.11.3/flat", rootURL: "https://cdn.jsdelivr.net/npm/bootstrap-icons@1.11.3/icons/", licenseURL: "https://cdn.jsdelivr.net/npm/bootstrap-icons@1.11.3/LICENSE", icons: map[string]string{"folder": "folder", "home": "house", "browser": "globe", "terminal": "terminal", "menu": "grid", "document": "file-text", "image": "image", "download": "download", "settings": "gear", "disk": "device-hdd", "trash": "trash"}},
	"awesome-direct":   {set: Set{ID: "awesome-direct", Name: "Font Awesome Free", Description: "Forme piene", License: "CC-BY-4.0", Source: "https://fontawesome.com/search?o=r&m=free", Provider: "jsDelivr"}, author: "Fonticons, Inc.", indexURL: "https://data.jsdelivr.com/v1/package/npm/@fortawesome/fontawesome-free@6.7.2/flat", rootURL: "https://cdn.jsdelivr.net/npm/@fortawesome/fontawesome-free@6.7.2/svgs/solid/", licenseURL: "https://cdn.jsdelivr.net/npm/@fortawesome/fontawesome-free@6.7.2/LICENSE.txt", icons: map[string]string{"folder": "folder", "home": "house", "browser": "globe", "terminal": "terminal", "menu": "table-cells", "document": "file-lines", "image": "image", "download": "download", "settings": "gear", "disk": "hard-drive", "trash": "trash"}},
	"heroicons-github": {set: Set{ID: "heroicons-github", Name: "Heroicons", Description: "Contorni morbidi", License: "MIT", Source: "https://heroicons.com/", Provider: "GitHub"}, author: "Tailwind Labs", indexURL: "https://api.github.com/repos/tailwindlabs/heroicons/contents/optimized/24/outline?ref=v2.2.0", rootURL: "https://raw.githubusercontent.com/tailwindlabs/heroicons/v2.2.0/optimized/24/outline/", licenseURL: "https://raw.githubusercontent.com/tailwindlabs/heroicons/v2.2.0/LICENSE", github: true, icons: map[string]string{"folder": "folder", "home": "home", "browser": "globe-alt", "terminal": "command-line", "menu": "squares-2x2", "document": "document-text", "image": "photo", "download": "arrow-down-tray", "settings": "cog-6-tooth", "disk": "computer-desktop", "trash": "trash"}},
}

func discoverAlternative(ctx context.Context, source alternative) (Set, error) {
	body, err := fetch(ctx, source.indexURL, 4<<20)
	if err != nil {
		return Set{}, err
	}
	available := make(map[string]bool)
	if source.github {
		var entries []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(body, &entries); err != nil {
			return Set{}, fmt.Errorf("decode GitHub icon list: %w", err)
		}
		for _, entry := range entries {
			available[entry.Name] = true
		}
	} else {
		var response struct {
			Files []struct {
				Name string `json:"name"`
			} `json:"files"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return Set{}, fmt.Errorf("decode jsDelivr icon list: %w", err)
		}
		for _, entry := range response.Files {
			available[entry.Name] = true
		}
	}
	selection := make(map[string]string)
	for key, name := range source.icons {
		path := name + ".svg"
		if !source.github {
			prefix := "/icons/"
			if source.set.ID == "awesome-direct" {
				prefix = "/svgs/solid/"
			}
			path = prefix + path
		}
		if available[path] {
			selection[key] = name
		}
	}
	for _, key := range []string{"folder", "browser", "terminal", "menu"} {
		if selection[key] == "" {
			return Set{}, fmt.Errorf("collection lacks desktop icons")
		}
	}
	set := source.set
	set.PreviewIcons = selection
	detailsCache.Lock()
	if len(detailsCache.sets) >= 128 {
		for old := range detailsCache.sets {
			delete(detailsCache.sets, old)
			break
		}
	}
	detailsCache.sets[set.ID] = cachedDetails{set: set, names: selection, expires: time.Now().Add(10 * time.Minute)}
	detailsCache.Unlock()
	return set, nil
}

func searchAlternatives(ctx context.Context) []Set {
	order := []string{"lucide-direct", "bootstrap-direct", "heroicons-github", "awesome-direct"}
	results := make([]Set, len(order))
	var workers sync.WaitGroup
	for index, id := range order {
		workers.Add(1)
		go func(index int, source alternative) {
			defer workers.Done()
			results[index], _ = discoverAlternative(ctx, source)
		}(index, alternatives[id])
	}
	workers.Wait()
	var found []Set
	for _, result := range results {
		if result.ID != "" {
			found = append(found, result)
		}
	}
	return found
}

func alternativeDetails(ctx context.Context, id string) (Set, map[string]string, error) {
	source, ok := alternatives[id]
	if !ok {
		return Set{}, nil, fmt.Errorf("unknown icon source")
	}
	set, err := discoverAlternative(ctx, source)
	if err != nil {
		return Set{}, nil, err
	}
	return set, set.PreviewIcons, nil
}

func alternativeURL(id, name string) (string, bool) {
	source, ok := alternatives[id]
	if !ok || !ValidID(name) {
		return "", false
	}
	for _, allowed := range source.icons {
		if name == allowed {
			return source.rootURL + name + ".svg", true
		}
	}
	return "", false
}

func isAlternative(id string) bool { _, ok := alternatives[id]; return ok }

func alternativeMatches(set Set, query string) bool {
	text := strings.ToLower(set.Name + " " + set.Description + " " + set.Provider)
	for _, word := range strings.Fields(DesktopSearchWords(query)) {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}
