package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
