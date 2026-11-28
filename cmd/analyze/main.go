// Analyze a recorded /move request without an HTTP server.
package main

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/game"
	"encoding/json"
	"flag"
	"log"
	"os"
	"runtime"
	"time"
)

func main() {
	runtime.GOMAXPROCS(1)
	depth := flag.Int("depth", 64, "maximum search depth")
	budget := flag.Int("ms", 200, "wall time budget in milliseconds")
	nodes := flag.Int("nodes", 0, "optional node limit")
	weights := flag.String("weights", "", "optional weight file")
	flag.Parse()
	if *depth < 1 || *depth > 100 || *budget < 1 || flag.NArg() != 1 {
		log.Fatal("supply a request JSON file and positive limits")
	}
	data, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	var req game.Request
	if err = json.Unmarshal(data, &req); err != nil {
		log.Fatal(err)
	}
	s, err := game.FromRequest(req)
	if err != nil {
		log.Fatal(err)
	}
	cfg := bot.DefaultConfig()
	cfg.MaxDepth = *depth
	cfg.MaxNodes = *nodes
	if *weights != "" {
		b, e := os.ReadFile(*weights)
		if e != nil {
			log.Fatal(e)
		}
		var weights bot.Weights
		if json.Unmarshal(b, &weights) != nil || !weights.Valid() {
			log.Fatal("invalid weights")
		}
		cfg.Weights = weights
	}
	features := bot.FeaturesWithMode(&s, cfg.Weights.Temporal)
	cfg.Deadline = time.Now().Add(time.Duration(*budget) * time.Millisecond)
	move, stats := bot.Choose(s, cfg)
	json.NewEncoder(os.Stdout).Encode(struct {
		Turn     int          `json:"turn"`
		Move     string       `json:"move"`
		Stats    bot.Stats    `json:"stats"`
		Features bot.Features `json:"features"`
	}{req.Turn, move.String(), stats, features})
}
