package icons

import "regexp"

var validID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func ValidID(id string) bool { return len(id) <= 64 && validID.MatchString(id) }

type Set struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	License      string            `json:"license"`
	Source       string            `json:"source"`
	Provider     string            `json:"provider,omitempty"`
	PreviewIcons map[string]string `json:"previewIcons,omitempty"`
	Keywords     string            `json:"keywords,omitempty"`
	Bundled      bool              `json:"bundled,omitempty"`
}

var sets = []Set{
	{ID: "mdi", Name: "Material Design", Description: "Forme piene e riconoscibili", License: "Apache-2.0", Source: "https://pictogrammers.com/library/mdi/", Provider: "Incluso", Keywords: "filled solid pieno material", Bundled: true},
	{ID: "tabler", Name: "Tabler", Description: "Linee pulite e geometriche", License: "MIT", Source: "https://tabler.io/icons", Provider: "Incluso", Keywords: "outline line lineare minimal geometrico", Bundled: true},
	{ID: "ph", Name: "Phosphor", Description: "Forme morbide e versatili", License: "MIT", Source: "https://phosphoricons.com/", Provider: "Incluso", Keywords: "outline line rounded morbido", Bundled: true},
}

func All() []Set { return append([]Set(nil), sets...) }

func Lookup(id string) (Set, bool) {
	for _, set := range sets {
		if set.ID == id {
			return set, true
		}
	}
	return Set{}, false
}

var Files = map[string]string{
	"scalable/places/folder.svg":             "folder",
	"scalable/places/user-home.svg":          "home",
	"scalable/places/folder-documents.svg":   "folder",
	"scalable/places/folder-download.svg":    "download",
	"scalable/places/folder-pictures.svg":    "image",
	"scalable/places/folder-music.svg":       "folder",
	"scalable/places/folder-videos.svg":      "folder",
	"scalable/places/user-trash.svg":         "trash",
	"scalable/mimetypes/text-x-generic.svg":  "document",
	"scalable/mimetypes/image-x-generic.svg": "image",
	"scalable/apps/system-file-manager.svg":  "folder",
	"scalable/apps/org.kde.dolphin.svg":      "folder",
	"scalable/apps/utilities-terminal.svg":   "terminal",
	"scalable/apps/org.kde.konsole.svg":      "terminal",
	"scalable/apps/internet-web-browser.svg": "browser",
	"scalable/apps/preferences-system.svg":   "settings",
	"scalable/apps/systemsettings.svg":       "settings",
	"scalable/apps/view-applications.svg":    "menu",
	"scalable/devices/computer.svg":          "disk",
	"scalable/devices/drive-harddisk.svg":    "disk",
}
