package server

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/game"
	"encoding/json"
	"io"
	"log"
	"math/rand"
	"net/http"
	"time"
)

type Options struct {
	Config bot.Config
	Policy string
	Logger *log.Logger
	// Optional lower cap for remote games where network latency consumes time.
	SearchBudget time.Duration
}

func Handler(opts Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"apiversion": "1", "color": "#426b85", "head": "default", "tail": "default", "version": "1.0.0"})
	})
	for _, p := range []string{"/start", "/end"} {
		mux.HandleFunc("POST "+p, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]string{}) })
	}
	mux.HandleFunc("POST /move", func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		var req game.Request
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			http.Error(w, "expected one JSON object", http.StatusBadRequest)
			return
		}
		s, err := game.FromRequest(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		cfg := opts.Config
		timeout := req.Game.Timeout
		if timeout <= 0 {
			timeout = 500
		}
		budget := moveBudget(timeout, opts.SearchBudget)
		cfg.Deadline = started.Add(budget)
		move := game.Up
		var stats bot.Stats
		if opts.Policy == "" || opts.Policy == "search" {
			move, stats = bot.Choose(s, cfg)
		} else {
			move = bot.Baseline(s, opts.Policy, rand.New(rand.NewSource(int64(s.Hash()))))
		}
		writeJSON(w, struct {
			Move string `json:"move"`
		}{move.String()})
		if opts.Logger != nil {
			opts.Logger.Printf("turn=%d depth=%d nodes=%d elapsed_ms=%.3f interrupted=%t", req.Turn, stats.Depth, stats.Nodes, float64(time.Since(started).Microseconds())/1000, stats.Interrupted)
		}
	})
	return mux
}
func moveBudget(timeout int, cap time.Duration) time.Duration {
	if cap <= 0 || cap > 350*time.Millisecond {
		cap = 350 * time.Millisecond
	}
	return min(cap, time.Duration(timeout)*time.Millisecond*7/10)
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
