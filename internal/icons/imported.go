package icons

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ulikunitz/xz"
)

const (
	MaxImportBytes = 64 << 20
	maxExpanded    = 128 << 20
	maxImportFiles = 30000
	maxIconBytes   = 4 << 20
)

type Imported struct {
	ID      string
	Name    string
	Files   map[string][]byte
	Preview map[string]string
}

var imports = struct {
	sync.RWMutex
	items map[string]Imported
	order []string
}{items: make(map[string]Imported)}

func ImportedSet(id string) (Imported, bool) {
	imports.RLock()
	defer imports.RUnlock()
	item, ok := imports.items[id]
	return item, ok
}

var forbiddenNets = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("240.0.0.0/4"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, prefix := range forbiddenNets {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func validDownloadURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && (u.Port() == "" || u.Port() == "443")
}

var downloadClient = &http.Client{
	Timeout: 75 * time.Second,
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil || port != "443" {
				return nil, fmt.Errorf("invalid download destination")
			}
			addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, fmt.Errorf("cannot resolve download host")
			}
			for _, ip := range addresses {
				if publicIP(ip) {
					conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
					if err == nil {
						return conn, nil
					}
				}
			}
			return nil, fmt.Errorf("download host is unreachable or not public")
		},
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !validDownloadURL(req.URL.String()) {
			return fmt.Errorf("invalid download redirect")
		}
		return nil
	},
}

func DownloadImport(ctx context.Context, address string) (Imported, error) {
	if len(address) > 8192 || !validDownloadURL(address) {
		return Imported{}, fmt.Errorf("use a direct public HTTPS download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Imported{}, fmt.Errorf("invalid download URL")
	}
	resp, err := downloadClient.Do(req)
	if err != nil {
		return Imported{}, fmt.Errorf("cannot download package from the supplied URL")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Imported{}, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxImportBytes+1))
	if err != nil {
		return Imported{}, fmt.Errorf("cannot read icon package")
	}
	if len(data) > MaxImportBytes {
		return Imported{}, fmt.Errorf("icon package exceeds 64 MiB")
	}
	return ImportArchive(data)
}

type importEntry struct {
	data []byte
	link string
}

type importBuilder struct {
	entries map[string]importEntry
	total   int64
}

func cleanImportPath(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("invalid archive path")
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("unsafe archive path")
		}
	}
	clean := path.Clean(name)
	if clean == "." || len(clean) > 1024 || strings.Contains(clean, ":") {
		return "", fmt.Errorf("invalid archive path")
	}
	return clean, nil
}

func newImportBuilder() *importBuilder { return &importBuilder{entries: make(map[string]importEntry)} }

func (b *importBuilder) add(name string, data []byte, link string) error {
	name, err := cleanImportPath(name)
	if err != nil {
		return err
	}
	if _, exists := b.entries[name]; exists {
		return fmt.Errorf("duplicate archive path")
	}
	if len(b.entries) >= maxImportFiles || b.total+int64(len(data)) > maxExpanded {
		return fmt.Errorf("icon theme exceeds extraction limits")
	}
	b.total += int64(len(data))
	b.entries[name] = importEntry{data: data, link: link}
	return nil
}

func ImportFiles(files map[string][]byte) (Imported, error) {
	b := newImportBuilder()
	for name, data := range files {
		if err := b.add(name, data, ""); err != nil {
			return Imported{}, err
		}
	}
	return b.finish()
}

func ImportArchive(data []byte) (Imported, error) {
	if len(data) > MaxImportBytes {
		return Imported{}, fmt.Errorf("icon package exceeds 64 MiB")
	}
	b := newImportBuilder()
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return Imported{}, fmt.Errorf("invalid ZIP archive")
		}
		if len(reader.File) > maxImportFiles {
			return Imported{}, fmt.Errorf("archive contains too many entries")
		}
		for _, file := range reader.File {
			if file.FileInfo().IsDir() {
				continue
			}
			if !file.Mode().IsRegular() || file.UncompressedSize64 > maxExpanded || int64(file.UncompressedSize64) > maxExpanded-b.total {
				return Imported{}, fmt.Errorf("unsupported or oversized ZIP entry")
			}
			r, err := file.Open()
			if err != nil {
				return Imported{}, fmt.Errorf("cannot open ZIP entry")
			}
			content, readErr := io.ReadAll(io.LimitReader(r, int64(file.UncompressedSize64)+1))
			closeErr := r.Close()
			if readErr != nil || closeErr != nil || uint64(len(content)) != file.UncompressedSize64 {
				return Imported{}, fmt.Errorf("invalid ZIP entry")
			}
			if err := b.add(file.Name, content, ""); err != nil {
				return Imported{}, err
			}
		}
	} else {
		var reader io.Reader
		switch {
		case bytes.HasPrefix(data, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
			r, err := (xz.ReaderConfig{DictCap: 64 << 20}).NewReader(bytes.NewReader(data))
			if err != nil {
				return Imported{}, fmt.Errorf("invalid XZ archive")
			}
			reader = r
		case bytes.HasPrefix(data, []byte{0x1f, 0x8b}):
			r, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				return Imported{}, fmt.Errorf("invalid gzip archive")
			}
			defer r.Close()
			reader = r
		default:
			return Imported{}, fmt.Errorf("expected a ZIP, tar.gz or tar.xz icon package")
		}
		limited := &io.LimitedReader{R: reader, N: maxExpanded + 32<<20}
		tr := tar.NewReader(limited)
		count := 0
		for {
			h, err := tr.Next()
			if err == io.EOF {
				if limited.N == 0 {
					return Imported{}, fmt.Errorf("archive exceeds extraction limits")
				}
				break
			}
			if err != nil {
				return Imported{}, fmt.Errorf("invalid tar archive: %w", err)
			}
			count++
			if count > maxImportFiles {
				return Imported{}, fmt.Errorf("archive contains too many entries")
			}
			switch h.Typeflag {
			case tar.TypeDir:
				if _, err := cleanImportPath(strings.TrimSuffix(h.Name, "/")); err != nil && h.Name != "./" && h.Name != "." {
					return Imported{}, err
				}
			case tar.TypeReg, tar.TypeRegA:
				if h.Size < 0 || h.Size > maxExpanded-b.total {
					return Imported{}, fmt.Errorf("icon theme exceeds extraction limits")
				}
				content, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
				if err != nil || int64(len(content)) != h.Size {
					return Imported{}, fmt.Errorf("invalid tar entry")
				}
				if err := b.add(h.Name, content, ""); err != nil {
					return Imported{}, err
				}
			case tar.TypeSymlink:
				if h.Linkname == "" || strings.ContainsAny(h.Linkname, "\\\x00") || path.IsAbs(h.Linkname) {
					return Imported{}, fmt.Errorf("unsafe symbolic link")
				}
				if err := b.add(h.Name, nil, h.Linkname); err != nil {
					return Imported{}, err
				}
			default:
				return Imported{}, fmt.Errorf("unsupported tar entry")
			}
		}
		if _, err := io.Copy(io.Discard, limited); err != nil || limited.N == 0 {
			return Imported{}, fmt.Errorf("invalid or oversized compressed archive")
		}
	}
	return b.finish()
}

func (b *importBuilder) finish() (Imported, error) {
	var indexes []string
	for name, entry := range b.entries {
		if path.Base(name) == "index.theme" && entry.link == "" {
			indexes = append(indexes, name)
		}
	}
	if len(indexes) != 1 {
		return Imported{}, fmt.Errorf("choose a package or folder with exactly one index.theme")
	}
	root := path.Dir(indexes[0])
	if root == "." {
		root = ""
	}
	prefix := ""
	if root != "" {
		prefix = root + "/"
	}
	index := b.entries[indexes[0]].data
	directories, err := themeDirectories(index)
	if err != nil {
		return Imported{}, err
	}
	expanded := make(map[string]importEntry, len(b.entries))
	entryNames := make([]string, 0, len(b.entries))
	for name, entry := range b.entries {
		expanded[name] = entry
		entryNames = append(entryNames, name)
	}
	sort.Strings(entryNames)
	for name, entry := range b.entries {
		if entry.link == "" || !strings.HasPrefix(name, prefix) {
			continue
		}
		target := path.Clean(path.Join(path.Dir(name), entry.link))
		if !strings.HasPrefix(target, prefix) || target == root || target == ".." || strings.HasPrefix(target, "../") {
			return Imported{}, fmt.Errorf("symbolic link escapes the icon theme")
		}
		if _, exists := b.entries[target]; exists {
			continue
		}
		found := false
		childPrefix := target + "/"
		for i := sort.SearchStrings(entryNames, childPrefix); i < len(entryNames) && strings.HasPrefix(entryNames[i], childPrefix); i++ {
			child := entryNames[i]
			childEntry := b.entries[child]
			found = true
			if childEntry.link != "" {
				return Imported{}, fmt.Errorf("nested symbolic directory links are unsupported")
			}
			alias := name + strings.TrimPrefix(child, target)
			if _, exists := expanded[alias]; exists {
				return Imported{}, fmt.Errorf("conflicting symbolic directory link")
			}
			b.total += int64(len(childEntry.data))
			if b.total > maxExpanded || len(expanded) >= maxImportFiles*2 {
				return Imported{}, fmt.Errorf("expanded icon links exceed size limit")
			}
			expanded[alias] = childEntry
		}
		if !found {
			return Imported{}, fmt.Errorf("icon theme contains an unresolved symbolic link")
		}
		delete(expanded, name)
	}
	files := make(map[string][]byte)
	resolved := make(map[string]importEntry)
	for name, entry := range expanded {
		if !strings.HasPrefix(name, prefix) {
			base := strings.ToLower(path.Base(name))
			if entry.link == "" && path.Dir(name) == path.Dir(root) && (strings.HasPrefix(base, "license") || strings.HasPrefix(base, "copying") || strings.HasPrefix(base, "notice")) {
				if _, exists := b.entries[prefix+path.Base(name)]; !exists {
					files[path.Base(name)] = entry.data
				}
			}
			continue
		}
		relative := strings.TrimPrefix(name, prefix)
		if entry.link != "" {
			target := path.Clean(path.Join(path.Dir(name), entry.link))
			seen := map[string]bool{name: true}
			chain := []string{name}
			for {
				if !strings.HasPrefix(target, prefix) || target == root || seen[target] {
					return Imported{}, fmt.Errorf("symbolic link escapes the icon theme or contains a cycle")
				}
				if cached, ok := resolved[target]; ok {
					entry = cached
					break
				}
				seen[target] = true
				next, ok := b.entries[target]
				if !ok {
					return Imported{}, fmt.Errorf("icon theme contains an unresolved symbolic link")
				}
				if next.link == "" {
					entry = next
					break
				}
				chain = append(chain, target)
				target = path.Clean(path.Join(path.Dir(target), next.link))
			}
			for _, link := range chain {
				resolved[link] = entry
			}
			b.total += int64(len(entry.data))
			if b.total > maxExpanded {
				return Imported{}, fmt.Errorf("expanded icon links exceed size limit")
			}
		}
		ext := strings.ToLower(path.Ext(relative))
		base := strings.ToLower(path.Base(relative))
		if ext != ".svg" && ext != ".png" && ext != ".xpm" && ext != ".theme" && ext != ".icon" && ext != ".txt" && ext != ".md" && !strings.HasPrefix(base, "license") && !strings.HasPrefix(base, "copying") && !strings.HasPrefix(base, "notice") {
			continue
		}
		if ext == ".svg" && !safeImportedSVG(entry.data) {
			return Imported{}, fmt.Errorf("unsafe or unsupported SVG: %s", relative)
		}
		if ext == ".png" {
			if len(entry.data) > maxIconBytes {
				return Imported{}, fmt.Errorf("icon image exceeds size limit")
			}
			config, err := png.DecodeConfig(bytes.NewReader(entry.data))
			if err != nil || config.Width > 4096 || config.Height > 4096 {
				return Imported{}, fmt.Errorf("icon theme contains an invalid PNG")
			}
		}
		files[relative] = entry.data
	}
	candidates := map[string][]string{
		"folder": {"folder"}, "home": {"user-home", "folder-home"},
		"browser":  {"internet-web-browser", "firefox", "web-browser"},
		"terminal": {"utilities-terminal", "org.kde.konsole", "terminal"},
		"menu":     {"view-applications", "start-here", "applications-system"},
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	preview := make(map[string]string)
	for key, options := range candidates {
		best := int(^uint(0) >> 1)
		for _, name := range names {
			if !directories[path.Dir(name)] {
				continue
			}
			for priority, option := range options {
				base := path.Base(name)
				if base != option+".svg" && base != option+".png" {
					continue
				}
				score := priority * 100
				if !strings.Contains(name, "/scalable/") && !strings.HasPrefix(name, "scalable/") {
					score += 10
				}
				if strings.HasSuffix(name, ".png") {
					score++
				}
				if score < best {
					best, preview[key] = score, name
				}
			}
		}
	}
	if len(preview) == 0 {
		return Imported{}, fmt.Errorf("no compatible desktop icons found")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Imported{}, fmt.Errorf("cannot create icon theme identifier")
	}
	name := path.Base(root)
	if root == "" {
		name = "Icone importate"
	}
	result := Imported{ID: "imported-" + hex.EncodeToString(random[:]), Name: name, Files: files, Preview: preview}
	imports.Lock()
	if len(imports.order) >= 2 {
		delete(imports.items, imports.order[0])
		imports.order = imports.order[1:]
	}
	imports.items[result.ID] = result
	imports.order = append(imports.order, result.ID)
	imports.Unlock()
	return result, nil
}

func themeDirectories(index []byte) (map[string]bool, error) {
	if len(index) > 256<<10 || !utf8.Valid(index) || bytes.ContainsRune(index, 0) {
		return nil, fmt.Errorf("invalid icon theme index")
	}
	scanner := bufio.NewScanner(bytes.NewReader(index))
	scanner.Buffer(make([]byte, 4096), 256<<10)
	section := ""
	name := ""
	directories := make(map[string]bool)
	sections := make(map[string]bool)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			sections[section] = true
			continue
		}
		if section != "Icon Theme" {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Name":
			name = strings.TrimSpace(value)
		case "Directories", "ScaledDirectories":
			for _, dir := range strings.Split(value, ",") {
				dir = strings.TrimSpace(dir)
				if dir == "" {
					continue
				}
				clean, err := cleanImportPath(dir)
				if err != nil || clean != dir {
					return nil, fmt.Errorf("invalid icon theme directory")
				}
				directories[dir] = true
			}
		}
	}
	if err := scanner.Err(); err != nil || !sections["Icon Theme"] || name == "" || len(directories) == 0 {
		return nil, fmt.Errorf("invalid icon theme index")
	}
	for dir := range directories {
		if !sections[dir] {
			return nil, fmt.Errorf("icon theme directory is missing its index section")
		}
	}
	return directories, nil
}

func safeImportedSVG(data []byte) bool {
	if len(data) > maxIconBytes {
		return false
	}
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
			case "script", "foreignobject", "iframe", "object", "embed":
				return false
			}
			for _, attr := range element.Attr {
				name, value := strings.ToLower(attr.Name.Local), strings.TrimSpace(attr.Value)
				if strings.HasPrefix(name, "on") || (name == "href" && !safeSVGReference(value)) || unsafeCSS(strings.ToLower(value)) {
					return false
				}
			}
		case xml.CharData:
			if unsafeCSS(strings.ToLower(string(element))) {
				return false
			}
		case xml.Directive:
			return false
		case xml.ProcInst:
			if strings.ToLower(element.Target) != "xml" {
				return false
			}
		}
	}
}

func safeSVGReference(value string) bool {
	if strings.HasPrefix(value, "#") {
		return true
	}
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(value[len(prefix):])
	if err != nil || len(data) > maxIconBytes {
		return false
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	return err == nil && config.Width <= 4096 && config.Height <= 4096
}

func unsafeCSS(value string) bool {
	if strings.Contains(value, "@import") || strings.Contains(value, "javascript:") || strings.Contains(value, "\\") {
		return true
	}
	for {
		start := strings.Index(value, "url(")
		if start < 0 {
			return false
		}
		value = strings.TrimLeft(value[start+4:], " \t\r\n\"'")
		if !strings.HasPrefix(value, "#") {
			return true
		}
	}
}
