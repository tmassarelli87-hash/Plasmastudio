package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"theme-studio/internal/models"
)

func TestSuggest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("incorrect AI request")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		theme, _ := json.Marshal(models.DefaultTheme())
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(theme)}}}})
	}))
	defer server.Close()
	t.Setenv("OPENAI_API_KEY", "test-key")
	t.Setenv("OPENAI_BASE_URL", server.URL)
	theme, err := Suggest(context.Background(), "a calm desktop", []Image{{DataURL: "data:image/png;base64,abc"}})
	if err != nil {
		t.Fatal(err)
	}
	if theme.Name != "solstice" {
		t.Errorf("unexpected theme: %s", theme.Name)
	}
}

func TestPersonalCredentialsAndClaude(t *testing.T) {
	for _, provider := range []string{"google", "claude"} {
		ctx, err := WithCredentials(context.Background(), provider, "personal-key")
		if err != nil || !AvailableFor(ctx) {
			t.Fatalf("provider %s: %v", provider, err)
		}
		settings := ctx.Value(credentialsKey{}).(config)
		if settings.provider != provider || settings.key != "personal-key" {
			t.Fatalf("unexpected credentials for %s", provider)
		}
	}
	if _, err := WithCredentials(context.Background(), "other", "key"); err == nil {
		t.Fatal("accepted unsupported provider")
	}
	if _, err := WithCredentials(context.Background(), "google", " "); err == nil {
		t.Fatal("accepted empty key")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" || r.Header.Get("x-api-key") != "personal-key" || r.Header.Get("anthropic-version") != "2023-06-01" || r.Header.Get("Authorization") != "" {
			t.Error("incorrect Claude request headers or endpoint")
		}
		var body struct {
			System   string `json:"system"`
			Messages []struct {
				Content []map[string]any `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.System == "" || len(body.Messages) != 1 || len(body.Messages[0].Content) != 2 || body.Messages[0].Content[1]["type"] != "image" {
			t.Error("incorrect Claude messages or image")
		}
		theme, _ := json.Marshal(models.DefaultTheme())
		_ = json.NewEncoder(w).Encode(map[string]any{"content": []any{map[string]any{"type": "text", "text": string(theme)}}})
	}))
	defer server.Close()
	ctx := context.WithValue(context.Background(), credentialsKey{}, config{key: "personal-key", provider: "claude", base: server.URL, model: "test"})
	theme, err := Suggest(ctx, "desktop", []Image{{DataURL: "data:image/png;base64,abc"}})
	if err != nil || theme.Name != "solstice" {
		t.Fatalf("Claude suggestion: %v, %v", theme, err)
	}
}

func TestGoogleKeyFile(t *testing.T) {
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "key"), []byte("test-google-key\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(directory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(original) })
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_MODEL", "")
	settings, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if settings.key != "test-google-key" || settings.base != "https://generativelanguage.googleapis.com/v1beta/openai" || settings.model != "gemini-3.1-flash-lite" {
		t.Error("Google key file did not configure the expected provider and model")
	}
	t.Setenv("GOOGLE_API_KEY", "environment-key")
	settings, err = loadConfig()
	if err != nil || settings.key != "environment-key" {
		t.Error("Google environment key should override the key file")
	}
	t.Setenv("OPENAI_API_KEY", "openai-key")
	settings, err = loadConfig()
	if err != nil || settings.key != "openai-key" || settings.base != "https://api.openai.com/v1" {
		t.Error("OpenAI configuration should take precedence when explicitly set")
	}
}

func TestPalettesAndSearchTerms(t *testing.T) {
	invalid := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content any `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Messages) != 2 {
			t.Error("missing AI messages")
		}
		response := `{"query":"cyberpunk city"}`
		if len(body.Messages) > 0 && strings.Contains(body.Messages[0].Content.(string), "three distinct") {
			color := "#123456"
			if invalid {
				color = "red"
			}
			response = fmt.Sprintf(`{"palettes":[{"name":"Prima","background":%q,"surface":"#222222","foreground":"#ffffff","accent":"#abcdef","muted":"#aaaaaa"},{"name":"Seconda","background":"#111111","surface":"#222222","foreground":"#ffffff","accent":"#abcdef","muted":"#aaaaaa"},{"name":"Terza","background":"#111111","surface":"#222222","foreground":"#ffffff","accent":"#abcdef","muted":"#aaaaaa"}]}`, color)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": response}}}})
	}))
	defer server.Close()
	t.Setenv("OPENAI_API_KEY", "test-key")
	t.Setenv("OPENAI_BASE_URL", server.URL)
	query, err := SearchTerms(context.Background(), "città cyberpunk")
	if err != nil || query != "cyberpunk city" {
		t.Fatalf("unexpected search terms %q: %v", query, err)
	}
	palettes, err := Palettes(context.Background(), "tema blu", []Image{{DataURL: "data:image/png;base64,abc"}})
	if err != nil || len(palettes) != 3 || palettes[0].Background != "#123456" {
		t.Fatalf("unexpected palettes: %v, %v", palettes, err)
	}
	invalid = true
	if _, err := Palettes(context.Background(), "tema blu", nil); err == nil {
		t.Fatal("accepted an invalid palette color")
	}
}

func TestRecommendIcons(t *testing.T) {
	duplicate := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content any `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		userContent, err := json.Marshal(body.Messages[1].Content)
		if err != nil || !strings.Contains(string(userContent), "#d8f36a") || !strings.Contains(string(userContent), "tema naturale") {
			t.Error("prompt and colors not included in AI request")
		}
		lastID := "tabler"
		if duplicate {
			lastID = "mdi"
		}
		answer := fmt.Sprintf(`{"recommendations":[{"id":"ph","reason":"Morbido"},{"id":"mdi","reason":"Pulito"},{"id":%q,"reason":"Geometrico"}]}`, lastID)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": answer}}}})
	}))
	defer server.Close()
	t.Setenv("OPENAI_API_KEY", "test-key")
	t.Setenv("OPENAI_BASE_URL", server.URL)
	recommendations, err := RecommendIcons(context.Background(), "tema naturale", models.DefaultTheme())
	if err != nil || len(recommendations) != 3 || recommendations[0].ID != "ph" {
		t.Fatalf("unexpected recommendations: %v, %v", recommendations, err)
	}
	duplicate = true
	if _, err := RecommendIcons(context.Background(), "tema naturale", models.DefaultTheme()); err == nil {
		t.Fatal("accepted duplicate icon set")
	}
}
