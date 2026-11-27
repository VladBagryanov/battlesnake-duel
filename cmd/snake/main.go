package main

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/server"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"runtime"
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
		if err = json.Unmarshal(data, &cfg.Weights); err != nil || !cfg.Weights.Valid() {
			log.Fatal("invalid weights file")
		}
	}
	policy := os.Getenv("POLICY")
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
	srv := http.Server{Addr: ":" + port, Handler: server.Handler(server.Options{Config: cfg, Policy: policy, Logger: logger}), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Printf("Battlesnake listening on :%s, policy=%s, GOMAXPROCS=1", port, policy)
	log.Fatal(srv.ListenAndServe())
}
