package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPredict(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" || !strings.Contains(string(b), "The sky ") {
			w.WriteHeader(400)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":" is blue today\nmore"}}]}`)
	}))
	defer srv.Close()
	c := Config{BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}
	got, err := c.Predict(context.Background(), "The sky ")
	if err != nil || got != "is blue today" {
		t.Fatalf("%q %v", got, err)
	}
	c.APIKey = "wrong"
	if _, err := c.Predict(context.Background(), "x"); err == nil {
		t.Fatal("want error")
	}
	c.BaseURL = "http://example.com/v1"
	if _, err := c.Predict(context.Background(), "x"); err == nil {
		t.Fatal("plain http allowed")
	}
}
