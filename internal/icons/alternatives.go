package icons

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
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

func init() {
	for id, keywords := range map[string]string{
		"lucide-direct":    "outline line minimal lineare",
		"bootstrap-direct": "outline line geometric geometrico",
		"awesome-direct":   "filled solid pieno",
		"heroicons-github": "outline line rounded morbido",
	} {
		source := alternatives[id]
		source.set.Keywords = keywords
		alternatives[id] = source
	}
	bootstrap := alternatives["bootstrap-direct"]
	bootstrap.set = Set{ID: "bootstrap-filled", Name: "Bootstrap Icons Filled", Description: "Forme geometriche piene", License: "MIT", Source: "https://icons.getbootstrap.com/", Provider: "jsDelivr", Keywords: "filled solid pieno geometrico"}
	bootstrap.icons = map[string]string{"folder": "folder-fill", "home": "house-fill", "browser": "globe", "terminal": "terminal-fill", "menu": "grid-fill", "document": "file-text-fill", "image": "image-fill", "download": "download", "settings": "gear-fill", "disk": "device-hdd-fill", "trash": "trash-fill"}
	alternatives[bootstrap.set.ID] = bootstrap
	hero := alternatives["heroicons-github"]
	hero.set = Set{ID: "heroicons-solid", Name: "Heroicons Solid", Description: "Forme morbide e piene", License: "MIT", Source: "https://heroicons.com/", Provider: "GitHub", Keywords: "filled solid pieno rounded morbido"}
	hero.indexURL = "https://api.github.com/repos/tailwindlabs/heroicons/contents/optimized/24/solid?ref=v2.2.0"
	hero.rootURL = "https://raw.githubusercontent.com/tailwindlabs/heroicons/v2.2.0/optimized/24/solid/"
	alternatives[hero.set.ID] = hero
}

func Catalog() []Set {
	result := All()
	for _, id := range []string{"lucide-direct", "bootstrap-direct", "bootstrap-filled", "heroicons-github", "heroicons-solid", "awesome-direct"} {
		result = append(result, alternatives[id].set)
	}
	return result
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

func alternativeMatches(set Set, query string) bool {
	text := strings.ToLower(set.ID + " " + set.Name + " " + set.Description + " " + set.Provider + " " + set.Keywords + " " + set.License)
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}
