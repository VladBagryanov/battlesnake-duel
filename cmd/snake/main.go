package main

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/server"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"
)

func main() {
	runtime.GOMAXPROCS(1)
	cfg := bot.DefaultConfig()
	if path := os.Getenv("WEIGHTS_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		var weights bot.Weights
		if err = json.Unmarshal(data, &weights); err != nil || !weights.Valid() {
			log.Fatal("invalid weights file")
		}
		cfg.Weights = weights
	}
	policy := os.Getenv("POLICY")
	var searchBudget time.Duration
	if raw := os.Getenv("SEARCH_BUDGET_MS"); raw != "" {
		ms, err := strconv.Atoi(raw)
		if err != nil || ms < 1 || ms > 350 {
			log.Fatal("SEARCH_BUDGET_MS must be an integer from 1 to 350")
		}
		searchBudget = time.Duration(ms) * time.Millisecond
	}
	switch policy {
	case "", "search", "baseline", "random", "greedy", "space":
	default:
		log.Fatal("invalid POLICY")
	}
	var logger *log.Logger
	if os.Getenv("LOG_MOVES") == "1" {
		logger = log.New(os.Stderr, "", log.LstdFlags)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	address := net.JoinHostPort(os.Getenv("HOST"), port)
	srv := http.Server{Addr: address, Handler: server.Handler(server.Options{Config: cfg, Policy: policy, Logger: logger, SearchBudget: searchBudget}), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Printf("Battlesnake listening on %s, policy=%s, GOMAXPROCS=1", address, policy)
	log.Fatal(srv.ListenAndServe())
}
