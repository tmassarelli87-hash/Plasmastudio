package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"theme-studio/internal/ai"
)

func TestImportIconFolder(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, content := range map[string]string{
		"Theme/index.theme":                "[Icon Theme]\nName=Test\nDirectories=scalable/places\n[scalable/places]\nSize=48\n",
		"Theme/scalable/places/folder.svg": `<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`,
	} {
		part, err := writer.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/import-icons/folder", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	importIconFolder(response, req)
	var result struct {
		Set struct {
			ID string `json:"id"`
		} `json:"set"`
		Icons map[string]string `json:"icons"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Set.ID == "" || result.Icons["folder"] != "folder" {
		t.Fatalf("unexpected import: %d %s", response.Code, response.Body.String())
	}
}

func TestAICredentialsMiddleware(t *testing.T) {
	handler := aiCredentials(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ai.AvailableFor(r.Context()) {
			t.Error("personal credentials not available")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, test := range []struct {
		provider, key string
		status        int
	}{
		{"google", "key", http.StatusNoContent},
		{"claude", "key", http.StatusNoContent},
		{"other", "key", http.StatusBadRequest},
		{"google", "", http.StatusBadRequest},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/suggest", nil)
		request.Header.Set("X-AI-Provider", test.provider)
		request.Header.Set("X-AI-Key", test.key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Errorf("provider %q: status %d, want %d", test.provider, response.Code, test.status)
		}
	}
}

func TestGenerateRejectsInvalidInput(t *testing.T) {
	for _, body := range []string{`{"name":"../unsafe"}`, `{"name":"x","unknown":true}`, `not json`} {
		request := httptest.NewRequest(http.MethodPost, "/api/generate", strings.NewReader(body))
		response := httptest.NewRecorder()
		generate(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("status = %d for %s", response.Code, body)
		}
		var result map[string]string
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result["error"] == "" {
			t.Errorf("not a JSON error: %s", response.Body.String())
		}
	}
}

func TestInspirationRejectsUnsafeReference(t *testing.T) {
	for _, address := range []string{"http://th.wallhaven.cc/small/ab/abc123.jpg", "https://localhost/small/ab/abc123.jpg", "https://th.wallhaven.cc@localhost/small/ab/abc123.jpg", "https://th.wallhaven.cc/small/ab/abc123.jpg?redirect=localhost"} {
		body, err := json.Marshal(inspirationRequest{Prompt: "tema", ReferenceURL: address})
		if err != nil {
			t.Fatal(err)
		}

		response := httptest.NewRecorder()
		suggest(response, httptest.NewRequest(http.MethodPost, "/api/suggest", strings.NewReader(string(body))))
		if response.Code != http.StatusBadRequest {
			t.Errorf("status = %d for unsafe reference %q", response.Code, address)
		}
	}

}

func TestWallpaperSearchRejectsInvalidPage(t *testing.T) {
	for _, page := range []string{"0", "-1", "abc", "999999999999999999999999"} {
		response := httptest.NewRecorder()
		searchWallpapers(response, httptest.NewRequest(http.MethodGet, "/api/wallpapers?q=mountains&page="+page, nil))
		if response.Code != http.StatusBadRequest {
			t.Errorf("page %q: status %d", page, response.Code)
		}
	}
}
