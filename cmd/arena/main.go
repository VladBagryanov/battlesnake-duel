package main

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/match"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Summary struct {
	Games     int     `json:"games"`
	Wins      int     `json:"wins"`
	Losses    int     `json:"losses"`
	Draws     int     `json:"draws"`
	Timeouts  int     `json:"timeouts"`
	MaxMoveMS float64 `json:"max_move_ms"`
}
type Report struct {
	Engine      string             `json:"engine"`
	Go          string             `json:"go"`
	Platform    string             `json:"platform"`
	Nodes       int                `json:"node_budget"`
	MaxDepth    int                `json:"max_depth"`
	WallTime    bool               `json:"wall_time"`
	Weights     bot.Weights        `json:"weights"`
	SeedStart   int64              `json:"seed_start"`
	SeedCount   int                `json:"seed_count"`
	MaxTurns    int                `json:"max_turns"`
	SeriesGames int                `json:"series_games,omitempty"`
	Summary     map[string]Summary `json:"summary"`
	Results     []match.Result     `json:"results"`
}

func main() {
	runtime.GOMAXPROCS(1)
	mode := flag.String("mode", "eval", "eval or tune")
	seed := flag.Int64("seed", 10001, "first seed")
	pairs := flag.Int("pairs", 32, "paired seeds per opponent")
	series := flag.Int("games", 0, "exact games per opponent; overrides pairs")
	nodes := flag.Int("nodes", 3000, "nodes per move, zero for time limit")
	wall := flag.Bool("wall-time", false, "350ms wall time per move")
	maxTurns := flag.Int("max-turns", 500, "draw after this many turns")
	opps := flag.String("opponents", "random,greedy,space,baseline", "opponents")
	out := flag.String("out", "artifacts/eval", "output directory")
	weights := flag.String("weights", "", "weights JSON")
	candidates := flag.Int("candidates", 20, "tuning candidates, max 20")
	flag.Parse()
	if *series < 0 || *candidates < 0 || *seed == 0 || *pairs < 1 || *nodes < 0 || *maxTurns < 1 || (*nodes == 0 && !*wall) {
		log.Fatal("invalid limits")
	}
	if *series > 0 {
		*pairs = (*series + 1) / 2
	}
	for _, o := range strings.Split(*opps, ",") {
		switch o {
		case "random", "greedy", "space", "baseline":
		default:
			log.Fatal("unknown opponent")
		}
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		log.Fatal(err)
	}
	cfg := bot.DefaultConfig()
	cfg.MaxNodes = *nodes
	if *weights != "" {
		b, err := os.ReadFile(*weights)
		if err != nil {
			log.Fatal(err)
		}
		var weights bot.Weights
		if json.Unmarshal(b, &weights) != nil || !weights.Valid() {
			log.Fatal("invalid weights")
		}
		cfg.Weights = weights
	}
	if *mode == "tune" {
		if *nodes == 0 || *series > 0 {
			log.Fatal("tune requires node budget and paired seeds")
		}
		tune(*out, *seed, min(20, *candidates), *pairs, *maxTurns, cfg, strings.Split(*opps, ","))
		return
	}
	if *mode != "eval" {
		log.Fatal("invalid mode")
	}
	report := Report{Engine: "BattlesnakeOfficial/rules v1.2.3", Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH, Nodes: *nodes, MaxDepth: cfg.MaxDepth, WallTime: *wall, SeriesGames: *series, Weights: cfg.Weights, SeedStart: *seed, SeedCount: *pairs, MaxTurns: *maxTurns, Summary: map[string]Summary{}}
	requests, err := os.Create(filepath.Join(*out, "requests.jsonl"))
	if err != nil {
		log.Fatal(err)
	}
	defer requests.Close()
	for _, opp := range strings.Split(*opps, ",") {
		for n := 0; n < *pairs; n++ {
			for _, swap := range []bool{false, true} {
				if *series > 0 && n*2+1 == *series && swap {
					continue
				}
				name := fmt.Sprintf("%s-%d-%t.jsonl", opp, *seed+int64(n), swap)
				replay, err := os.Create(filepath.Join(*out, name))
				if err != nil {
					log.Fatal(err)
				}
				r, err := match.Run(match.Options{Seed: *seed + int64(n), Swap: swap, Opponent: opp, Config: cfg, MaxTurns: *maxTurns, Replay: replay, WallTime: *wall, Requests: requests})
				replay.Close()
				if err != nil {
					log.Fatal(err)
				}
				report.Results = append(report.Results, r)
				s := report.Summary[opp]
				s.Games++
				switch r.Outcome {
				case "win":
					s.Wins++
				case "loss":
					s.Losses++
				default:
					s.Draws++
				}
				s.Timeouts += r.Timeouts
				s.MaxMoveMS = max(s.MaxMoveMS, r.MaxMoveMS)
				report.Summary[opp] = s
				save(filepath.Join(*out, "report.json"), report)
				fmt.Printf("%s seed=%d swap=%t %s turns=%d max=%.1fms\n", opp, r.Seed, swap, r.Outcome, r.Turns, r.MaxMoveMS)
			}
		}
	}
}
func save(path string, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(path, append(b, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}
func tune(out string, seed int64, count, pairs, maxTurns int, cfg bot.Config, opps []string) {
	type Trial struct {
		Index    int         `json:"index"`
		Weights  bot.Weights `json:"weights"`
		Score    float64     `json:"score"`
		Promoted bool        `json:"promoted"`
	}
	trials := []Trial{}
	rng := rand.New(rand.NewSource(20261128))
	deadline := time.Now().Add(45 * time.Minute)
	bestScore := -1.0
	best := cfg.Weights
	for i := 0; i <= count; i++ {
		if time.Now().After(deadline) {
			break
		}
		w := best
		if i > 0 {
			values := []*float64{&w.Space, &w.Territory, &w.Length, &w.Food, &w.Mobility, &w.Trap}
			v := values[rng.Intn(len(values))]
			*v *= []float64{0.65, 0.85, 1.2, 1.5}[rng.Intn(4)]
		}
		cfg.Weights = w
		score := 0.0
		games := 0
		for _, opp := range opps {
			for n := 0; n < pairs; n++ {
				for _, swap := range []bool{false, true} {
					if time.Now().After(deadline) {
						save(filepath.Join(out, "trials.json"), trials)
						save(filepath.Join(out, "weights.json"), best)
						return
					}
					r, err := match.Run(match.Options{Seed: seed + int64(n), Swap: swap, Opponent: opp, Config: cfg, MaxTurns: maxTurns})
					if err != nil {
						log.Fatal(err)
					}
					games++
					if r.Outcome == "win" {
						score++
					} else if r.Outcome == "draw" {
						score += 0.5
					}
				}
			}
		}
		score /= float64(games)
		promoted := score > bestScore
		if promoted {
			best = w
			bestScore = score
		}
		trials = append(trials, Trial{i, w, score, promoted})
		save(filepath.Join(out, "trials.json"), trials)
		save(filepath.Join(out, "weights.json"), best)
		fmt.Printf("trial=%d score=%.4f promoted=%t\n", i, score, promoted)
	}
}
