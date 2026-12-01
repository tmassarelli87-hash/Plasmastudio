package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"theme-studio/internal/icons"
	"theme-studio/internal/models"
)

type Image struct {
	DataURL string `json:"dataUrl"`
}

type config struct {
	key      string
	base     string
	model    string
	provider string
}

type credentialsKey struct{}

func WithCredentials(ctx context.Context, provider, key string) (context.Context, error) {
	key = strings.TrimSpace(key)
	if (provider != "google" && provider != "claude") || key == "" || len(key) > 4096 || strings.ContainsAny(key, "\r\n") {
		return ctx, fmt.Errorf("invalid AI provider or API key")
	}
	settings := config{key: key, provider: provider}
	if provider == "google" {
		settings.base, settings.model = "https://generativelanguage.googleapis.com/v1beta/openai", "gemini-3.1-flash-lite"
	} else {
		settings.base, settings.model = "https://api.anthropic.com/v1", "claude-sonnet-4-5"
	}
	return context.WithValue(ctx, credentialsKey{}, settings), nil
}

func AvailableFor(ctx context.Context) bool {
	if _, ok := ctx.Value(credentialsKey{}).(config); ok {
		return true
	}
	return Available()
}

func loadConfig() (config, error) {
	key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	base := "https://api.openai.com/v1"
	model := "gpt-4o-mini"
	if key == "" {
		key = strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
		if key == "" {
			contents, err := os.ReadFile("key")
			if err != nil && !os.IsNotExist(err) {
				return config{}, fmt.Errorf("read Google API key: %w", err)
			}
			key = strings.TrimSpace(string(contents))
		}
		base = "https://generativelanguage.googleapis.com/v1beta/openai"
		model = "gemini-3.1-flash-lite"
	}
	if key == "" {
		return config{}, fmt.Errorf("AI is not configured; set GOOGLE_API_KEY or OPENAI_API_KEY, or provide a local key file")
	}
	if override := strings.TrimRight(os.Getenv("OPENAI_BASE_URL"), "/"); override != "" {
		base = override
	}
	if override := os.Getenv("OPENAI_MODEL"); override != "" {
		model = override
	}
	return config{key: key, base: base, model: model}, nil
}

func Available() bool {
	_, err := loadConfig()
	return err == nil
}

func complete(ctx context.Context, instruction, prompt string, images []Image, result any) error {
	settings, ok := ctx.Value(credentialsKey{}).(config)
	if !ok {
		var err error
		settings, err = loadConfig()
		if err != nil {
			return fmt.Errorf("configure AI: %w", err)
		}
	}
	content := []map[string]any{{"type": "text", "text": prompt}}
	for _, image := range images {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{"url": image.DataURL}})
	}
	body := map[string]any{
		"model": settings.model, "response_format": map[string]string{"type": "json_object"},
		"messages": []any{
			map[string]any{"role": "system", "content": instruction},
			map[string]any{"role": "user", "content": content},
		},
	}
	endpoint := "/chat/completions"
	if settings.provider == "claude" {
		content = []map[string]any{{"type": "text", "text": prompt}}
		for _, image := range images {
			parts := strings.SplitN(image.DataURL, ";base64,", 2)
			if len(parts) != 2 || !strings.HasPrefix(parts[0], "data:image/") {
				return fmt.Errorf("invalid AI image")
			}
			content = append(content, map[string]any{"type": "image", "source": map[string]string{"type": "base64", "media_type": strings.TrimPrefix(parts[0], "data:"), "data": parts[1]}})
		}
		body = map[string]any{"model": settings.model, "max_tokens": 2048, "system": instruction + " Return only JSON, without Markdown fences.", "messages": []any{map[string]any{"role": "user", "content": content}}}
		endpoint = "/messages"
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode AI request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, settings.base+endpoint, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("create AI request: %w", err)
	}
	if settings.provider == "claude" {
		req.Header.Set("x-api-key", settings.key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+settings.key)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 45 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request AI suggestion: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("AI provider returned HTTP %d", resp.StatusCode)
	}
	var response struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&response); err != nil {
		return fmt.Errorf("decode AI response: %w", err)
	}
	answer := ""
	if settings.provider == "claude" {
		for _, block := range response.Content {
			if block.Type == "text" {
				answer += block.Text
			}
		}
	} else if len(response.Choices) > 0 {
		answer = response.Choices[0].Message.Content
	}
	if answer == "" {
		return fmt.Errorf("AI response contained no text")
	}
	decoder := json.NewDecoder(strings.NewReader(answer))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(result); err != nil {
		return fmt.Errorf("decode AI result: %w", err)
	}
	return nil
}

func Suggest(ctx context.Context, prompt string, images []Image) (models.ThemeConfig, error) {
	var theme models.ThemeConfig
	err := complete(ctx, "Design a KDE Plasma 6 theme inspired by the user's prompt and any reference images. Return only a JSON object with exactly these fields: name (ASCII letters, digits, underscore or hyphen), displayName, background, foreground, accent, surface, muted (all colors #RRGGBB), opacity (integer 40-100), radius (integer 0-32), panelPosition (top or bottom), wallpaperUrl (empty string). Ensure readable contrast.", prompt, images, &theme)
	if err != nil {
		return theme, err
	}
	if err := theme.Validate(); err != nil {
		return theme, fmt.Errorf("invalid AI theme: %w", err)
	}
	return theme, nil
}

type Palette struct {
	Name       string `json:"name"`
	Background string `json:"background"`
	Surface    string `json:"surface"`
	Foreground string `json:"foreground"`
	Accent     string `json:"accent"`
	Muted      string `json:"muted"`
}

func Palettes(ctx context.Context, prompt string, images []Image) ([]Palette, error) {
	var result struct {
		Palettes []Palette `json:"palettes"`
	}
	err := complete(ctx, "Create three distinct, usable KDE desktop color palettes inspired by the user's prompt and reference images. Return a JSON object with exactly one field palettes, an array of exactly three objects. Each object has name (short Italian label), background, surface, foreground, accent, muted (all colors #RRGGBB). Ensure text contrast and visually distinct alternatives.", prompt, images, &result)
	if err != nil {
		return nil, err
	}
	if len(result.Palettes) != 3 {
		return nil, fmt.Errorf("AI must return three palettes")
	}
	for _, palette := range result.Palettes {
		if len(strings.TrimSpace(palette.Name)) == 0 || len(palette.Name) > 80 {
			return nil, fmt.Errorf("invalid palette name")
		}
		theme := models.DefaultTheme()
		theme.Background, theme.Surface, theme.Foreground, theme.Accent, theme.Muted = palette.Background, palette.Surface, palette.Foreground, palette.Accent, palette.Muted
		if err := theme.Validate(); err != nil {
			return nil, fmt.Errorf("invalid AI palette: %w", err)
		}
	}
	return result.Palettes, nil
}

func SearchTerms(ctx context.Context, prompt string) (string, error) {
	var result struct {
		Query string `json:"query"`
	}
	if err := complete(ctx, "Translate the user's desktop theme idea into a short Wallhaven wallpaper search query of one to three English words. Return only a JSON object with exactly the field query. Do not include operators or punctuation.", prompt, nil, &result); err != nil {
		return "", err
	}
	query := strings.TrimSpace(result.Query)
	if len(query) == 0 || len(query) > 200 {
		return "", fmt.Errorf("invalid wallpaper search query")
	}
	return query, nil
}

func IconSearchTerms(ctx context.Context, prompt string, theme models.ThemeConfig) (string, error) {
	var result struct {
		Query string `json:"query"`
	}
	colors := fmt.Sprintf("background %s, surface %s, foreground %s, accent %s, muted %s; panel %s, opacity %d, radius %d", theme.Background, theme.Surface, theme.Foreground, theme.Accent, theme.Muted, theme.PanelPosition, theme.Opacity, theme.Radius)
	err := complete(ctx, "Choose one or two English style terms for a desktop icon collection from: outline, rounded, filled, sharp, thin, bold, duotone. Interpret glass or glassmorphism as an interface style, never as drinking glasses or other objects. Return only a JSON object with the field query.", prompt+"\nSettings: "+colors, nil, &result)
	if err != nil {
		return "", err
	}
	query := strings.TrimSpace(result.Query)
	if len(query) == 0 || len(query) > 160 {
		return "", fmt.Errorf("invalid icon search query")
	}
	return query, nil
}

type IconRecommendation struct {
	icons.Set
	Reason string `json:"reason"`
}

func RecommendIcons(ctx context.Context, prompt string, theme models.ThemeConfig) ([]IconRecommendation, error) {
	var result struct {
		Recommendations []struct {
			ID     string `json:"id"`
			Reason string `json:"reason"`
		} `json:"recommendations"`
	}
	colors := fmt.Sprintf("background %s, surface %s, foreground %s, accent %s, muted %s", theme.Background, theme.Surface, theme.Foreground, theme.Accent, theme.Muted)
	instruction := "Recommend and rank exactly these three free icon sets for the requested KDE theme: mdi (Material Design, solid and recognizable), tabler (geometric, mostly outlined), ph (Phosphor, rounded and expressive). Use only those exact IDs, each once. Return JSON with exactly one field recommendations, an array of three objects with fields id and reason. Each reason must be a short Italian sentence explaining how the style suits the idea and colors."
	if err := complete(ctx, instruction, prompt+"\nSelected colors: "+colors, nil, &result); err != nil {
		return nil, err
	}
	if len(result.Recommendations) != len(icons.All()) {
		return nil, fmt.Errorf("AI must recommend all three icon sets")
	}
	seen := make(map[string]bool)
	recommendations := make([]IconRecommendation, 0, len(result.Recommendations))
	for _, recommendation := range result.Recommendations {
		set, ok := icons.Lookup(recommendation.ID)
		if !ok || seen[recommendation.ID] || len(strings.TrimSpace(recommendation.Reason)) == 0 || len(recommendation.Reason) > 240 {
			return nil, fmt.Errorf("invalid AI icon recommendation")
		}
		seen[recommendation.ID] = true
		recommendations = append(recommendations, IconRecommendation{Set: set, Reason: recommendation.Reason})
	}
	return recommendations, nil
}
