package server

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/match"
	"bytes"
	"encoding/json"
	rules "github.com/BattlesnakeOfficial/rules"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProtocol(t *testing.T) {
	cfg := bot.DefaultConfig()
	cfg.MaxNodes = 1000
	h := Handler(Options{Config: cfg})
	b, _ := rules.CreateDefaultBoardState(rules.NewSeedRand(42), 11, 11, []string{"a", "b"})
	req := match.Request(b, 0)
	data, _ := json.Marshal(req)
	for _, path := range []string{"/start", "/move", "/end"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, bytes.NewReader(data)))
		if w.Code != 200 {
			t.Fatalf("%s: %s", path, w.Body.String())
		}
		var body map[string]string
		if json.Unmarshal(w.Body.Bytes(), &body) != nil {
			t.Fatal("bad JSON")
		}
		if path == "/move" {
			switch body["move"] {
			case "up", "down", "left", "right":
			default:
				t.Fatal(body)
			}
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Body.String(), `"apiversion":"1"`) {
		t.Fatal(w.Body.String())
	}
}
func TestMalformedRequests(t *testing.T) {
	h := Handler(Options{Config: bot.DefaultConfig()})
	for _, body := range []string{"{", `{}`, `{} {}`, `{"board":{"width":1000000,"height":1000000}}`} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/move", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatalf("got %d", w.Code)
		}
	}
}
