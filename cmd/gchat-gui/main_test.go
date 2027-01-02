package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/justn-hyeok/gchat/internal/app"
)

func TestInterface(t *testing.T) {
	const host = "127.0.0.1:12345"
	const origin = "http://" + host
	s := service{host: host}
	run := func(path, from, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", origin+path, strings.NewReader(body))
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w.Body.String()
	}
	run("/mode", origin, "{}", 200)
	run("/send", origin, "{}", 403)
	run("/rooms", "https://example.com", "{}", 403)
	run("/read", "", "{}", 403)
	run("/mode", origin, "{", 400)
	for _, name := range []string{"/", "/ui.js", "/style.css"} {
		r := httptest.NewRequest("GET", origin+name, nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.Len() == 0 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal(name)
		}
		r.Host = "example.com"
		w = httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("unexpected host accepted")
		}
	}
	dir := t.TempDir()
	t.Setenv("GCHAT_CONFIG_DIR", filepath.Join(dir, "profile"))
	a := app.New(dir, "gchat-gui")
	s.profile = a
	if err := os.WriteFile(filepath.Join(a.Dir, "targets.json"), []byte(`{"team":"spaces/A"}`), 0600); err != nil {
		t.Fatal(err)
	}
	run("/draft", origin, `{"alias":"team","space":"spaces/B","text":"hello"}`, 409)
	var d app.Preview
	if err := json.Unmarshal([]byte(run("/draft", origin, `{"alias":"team","space":"spaces/A","text":"hello"}`, 200)), &d); err != nil || d.ID == "" {
		t.Fatal(err)
	}
	if !strings.Contains(run("/drafts", origin, "{}", 200), d.ID) {
		t.Fatal("draft missing")
	}
	run("/send", origin, `{"id":"`+d.ID+`","space":"spaces/A","hash":"changed"}`, 409)
	run("/send", origin, `{"id":"`+d.ID+`","space":"spaces/B","hash":"`+d.Hash+`"}`, 409)
}
