// Package ai asks an OpenAI-compatible chat endpoint to continue the text.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
)

// Config is stored in ai.json.
type Config struct {
	Enabled bool   `json:"enabled"`
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
	Model   string `json:"model"`
}

// Default is written the first time the settings are opened.
var Default = Config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini"}

const prompt = "You are an autocomplete engine inside a text editor. Reply with ONLY the text that should " +
	"come directly after the user's text: at most 8 words, no quotes, no explanation, never repeat their text. " +
	"Start with a space if a new word needs one."

// Predict returns a short continuation of before.
func (c Config) Predict(ctx context.Context, before string) (string, error) {
	if c.BaseURL == "" || c.Model == "" {
		return "", errors.New("base_url and model are required")
	}
	if u := strings.ToLower(c.BaseURL); strings.HasPrefix(u, "http://") &&
		!strings.HasPrefix(u, "http://localhost") && !strings.HasPrefix(u, "http://127.0.0.1") {
		return "", errors.New("use https (plain http is only allowed for localhost)")
	}
	body, _ := json.Marshal(map[string]any{
		"model": c.Model, "max_tokens": 24, "temperature": 0.2,
		"messages": []map[string]string{{"role": "system", "content": prompt}, {"role": "user", "content": before}},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("server returned %s", res.Status)
	}
	var out struct {
		Choices []struct {
			Message struct{ Content string } `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("empty reply")
	}
	return Clean(before, out.Choices[0].Message.Content), nil
}

// Clean makes a model reply fit after the text.
func Clean(before, s string) string {
	s = strings.Trim(s, "\r\n")
	s, _, _ = strings.Cut(s, "\n")
	s = strings.TrimRight(strings.Trim(s, "\"`"), " \t")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if before != "" && strings.HasPrefix(strings.TrimLeft(s, " "), strings.TrimSpace(before)) {
		s = strings.TrimPrefix(strings.TrimLeft(s, " "), strings.TrimSpace(before))
	}
	if strings.HasSuffix(before, " ") {
		s = strings.TrimLeft(s, " ")
	}
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return s
}
