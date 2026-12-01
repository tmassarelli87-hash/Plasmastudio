package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	assets "theme-studio"
	"theme-studio/internal/ai"
	"theme-studio/internal/generator"
	"theme-studio/internal/icons"
	"theme-studio/internal/models"
	"theme-studio/internal/wallpapers"
)

func main() {
	web, err := fs.Sub(assets.Files, "web")
	if err != nil {
		log.Fatal(err)
	}
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"aiAvailable": ai.Available(), "defaultTheme": models.DefaultTheme()})
	})
	mux.HandleFunc("POST /api/suggest", suggest)
	mux.HandleFunc("POST /api/palettes", suggestPalettes)
	mux.HandleFunc("POST /api/references", findReferences)
	mux.HandleFunc("GET /api/icon-sets", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, icons.Catalog()) })
	mux.HandleFunc("POST /api/icon-sets/recommendations", recommendIcons)
	mux.HandleFunc("POST /api/icon-sets/search", searchIconSets)
	mux.HandleFunc("GET /api/icon-sets/{id}/preview", previewIconSet)
	mux.HandleFunc("GET /api/icon-sets/{id}/icons/{name}", previewIconSVG)
	mux.HandleFunc("POST /api/icon-sets/{id}/prepare", prepareIconSet)
	mux.HandleFunc("GET /api/kde-icons", searchKDEIcons)
	mux.HandleFunc("POST /api/kde-icons/suggest", suggestKDEIconTerms)
	mux.HandleFunc("GET /api/wallpapers", searchWallpapers)
	mux.HandleFunc("POST /api/generate", generate)
	mux.Handle("/", http.FileServer(http.FS(web)))
	server := &http.Server{Addr: address, Handler: aiCredentials(mux), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("listening on %s", address)
	log.Fatal(server.ListenAndServe())
}

func aiCredentials(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provider, key := r.Header.Get("X-AI-Provider"), r.Header.Get("X-AI-Key")
		if provider != "" || key != "" {
			ctx, err := ai.WithCredentials(r.Context(), provider, key)
			if err != nil {
				fail(w, http.StatusBadRequest, err.Error())
				return
			}
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decode(w http.ResponseWriter, r *http.Request, value any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("request must contain exactly one JSON value")
	}
	return nil
}

type inspirationRequest struct {
	Prompt       string     `json:"prompt"`
	Images       []ai.Image `json:"images"`
	ReferenceURL string     `json:"referenceUrl"`
}

func inspirationImages(r *http.Request, request inspirationRequest) ([]ai.Image, error) {
	if len(strings.TrimSpace(request.Prompt)) == 0 || len(request.Prompt) > 4000 || len(request.Images) > 3 {
		return nil, fmt.Errorf("enter a prompt of up to 4000 characters and at most 3 images")
	}
	for _, image := range request.Images {
		if !strings.HasPrefix(image.DataURL, "data:image/png;base64,") && !strings.HasPrefix(image.DataURL, "data:image/jpeg;base64,") && !strings.HasPrefix(image.DataURL, "data:image/webp;base64,") {
			return nil, fmt.Errorf("images must be PNG, JPEG or WebP data URLs")
		}
	}
	images := request.Images
	if request.ReferenceURL != "" {
		if len(images) >= 3 {
			return nil, fmt.Errorf("at most 3 reference images are allowed")
		}
		image, err := wallpapers.ReferenceImage(r.Context(), request.ReferenceURL)
		if err != nil {
			return nil, fmt.Errorf("load wallpaper reference: %w", err)
		}
		images = append(images, ai.Image{DataURL: image})
	}
	return images, nil
}

func suggest(w http.ResponseWriter, r *http.Request) {
	var request inspirationRequest
	if err := decode(w, r, &request, 8<<20); err != nil {
		fail(w, http.StatusBadRequest, "Invalid request or images exceed 8 MiB")
		return
	}
	images, err := inspirationImages(r, request)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	theme, err := ai.Suggest(r.Context(), request.Prompt, images)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, theme)
}

func suggestPalettes(w http.ResponseWriter, r *http.Request) {
	var request struct {
		inspirationRequest
		Theme models.ThemeConfig `json:"theme"`
	}
	if err := decode(w, r, &request, 8<<20); err != nil {
		fail(w, http.StatusBadRequest, "Invalid request or images exceed 8 MiB")
		return
	}
	if err := request.Theme.Validate(); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	images, err := inspirationImages(r, request.inspirationRequest)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	current, err := json.Marshal(request.Theme)
	if err != nil {
		fail(w, http.StatusInternalServerError, "Cannot encode current theme")
		return
	}
	result, err := ai.Palettes(r.Context(), request.Prompt+"\nCurrent theme: "+string(current), images)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func findReferences(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Prompt string `json:"prompt"`
	}
	if err := decode(w, r, &request, 16<<10); err != nil || len(strings.TrimSpace(request.Prompt)) == 0 || len(request.Prompt) > 4000 {
		fail(w, http.StatusBadRequest, "Enter a prompt of up to 4000 characters")
		return
	}
	query, err := ai.SearchTerms(r.Context(), request.Prompt)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	results, err := wallpapers.Search(r.Context(), query, 1)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": query, "wallpapers": results.Wallpapers, "currentPage": results.CurrentPage, "lastPage": results.LastPage})
}

func recommendIcons(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Prompt string             `json:"prompt"`
		Theme  models.ThemeConfig `json:"theme"`
	}
	if err := decode(w, r, &request, 16<<10); err != nil || len(strings.TrimSpace(request.Prompt)) == 0 || len(request.Prompt) > 4000 {
		fail(w, http.StatusBadRequest, "Enter a prompt of up to 4000 characters")
		return
	}
	if err := request.Theme.Validate(); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := ai.RecommendIcons(r.Context(), request.Prompt, request.Theme)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func searchIconSets(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Prompt string             `json:"prompt"`
		Theme  models.ThemeConfig `json:"theme"`
		Query  *string            `json:"query"`
	}
	if err := decode(w, r, &request, 16<<10); err != nil || len(strings.TrimSpace(request.Prompt)) == 0 || len(request.Prompt) > 4000 {
		fail(w, http.StatusBadRequest, "Enter a prompt of up to 4000 characters")
		return
	}
	if err := request.Theme.Validate(); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 24*time.Second)
	defer cancel()
	query := ""
	if request.Query != nil {
		query = strings.TrimSpace(*request.Query)
		if len(query) == 0 || len(query) > 160 {
			fail(w, http.StatusBadRequest, "Enter search terms of up to 160 characters")
			return
		}
	}
	result, err := icons.Search(ctx, query)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": query, "sets": result})
}

func previewIconSet(w http.ResponseWriter, r *http.Request) {
	set, names, err := icons.Details(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"set": set, "icons": names})
}

func previewIconSVG(w http.ResponseWriter, r *http.Request) {
	svg, err := icons.PreviewSVG(r.Context(), r.PathValue("id"), r.PathValue("name"))
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(svg)
}

func prepareIconSet(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	result, err := icons.Prepare(ctx, r.PathValue("id"))
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"set": result.Set, "count": len(result.SVG), "icons": result.Names})
}

func searchKDEIcons(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) > 160 {
		fail(w, http.StatusBadRequest, "Search terms must be at most 160 characters")
		return
	}
	page := 1
	if value := r.URL.Query().Get("page"); value != "" {
		var err error
		page, err = strconv.Atoi(value)
		if err != nil || page < 1 || page > 100 {
			fail(w, http.StatusBadRequest, "Invalid KDE Store page")
			return
		}
	}
	result, err := icons.SearchStore(r.Context(), query, page)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func suggestKDEIconTerms(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Prompt string             `json:"prompt"`
		Theme  models.ThemeConfig `json:"theme"`
	}
	if err := decode(w, r, &request, 16<<10); err != nil || len(strings.TrimSpace(request.Prompt)) == 0 || len(request.Prompt) > 4000 {
		fail(w, http.StatusBadRequest, "Enter a prompt of up to 4000 characters")
		return
	}
	if err := request.Theme.Validate(); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	query, err := ai.StoreIconTerms(r.Context(), request.Prompt, request.Theme)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"query": query})
}

func searchWallpapers(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) == 0 || len(query) > 200 {
		fail(w, http.StatusBadRequest, "Enter a search term of up to 200 characters")
		return
	}
	page := 1
	if value := r.URL.Query().Get("page"); value != "" {
		var err error
		page, err = strconv.Atoi(value)
		if err != nil || page < 1 {
			fail(w, http.StatusBadRequest, "Invalid wallpaper page")
			return
		}
	}
	results, err := wallpapers.Search(r.Context(), query, page)
	if err != nil {
		fail(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func generate(w http.ResponseWriter, r *http.Request) {
	var theme models.ThemeConfig
	if err := decode(w, r, &theme, 16<<10); err != nil {
		fail(w, http.StatusBadRequest, "Invalid theme configuration")
		return
	}
	if err := theme.Validate(); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	archive, err := generator.Build(r.Context(), theme)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.tar.gz\"", theme.Name))
	w.Header().Set("Content-Length", fmt.Sprint(len(archive)))
	_, _ = w.Write(archive)
}
