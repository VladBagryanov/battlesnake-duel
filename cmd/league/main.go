// League runs explicit paired experiments; no network services are used.
package main

import (
	"battlesnake-duel/internal/match"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
)

type Plan struct {
	Stage    string         `json:"stage"`
	Nodes    int            `json:"nodes"`
	MoveMS   int            `json:"move_ms"`
	MaxTurns int            `json:"max_turns"`
	Players  []match.Player `json:"players"`
	Pairs    [][2]string    `json:"pairs"`
	Seeds    []int64        `json:"seeds"`
}

func (p Plan) validate() (map[string]match.Player, error) {
	if p.Stage == "" || p.MaxTurns < 1 || p.Nodes < 0 || p.MoveMS < 0 || p.MoveMS > 350 || p.Nodes == 0 && p.MoveMS == 0 || len(p.Seeds) == 0 || len(p.Pairs) == 0 {
		return nil, fmt.Errorf("invalid experiment limits")
	}
	players := map[string]match.Player{}
	for _, v := range p.Players {
		if !v.Valid() || players[v.Name].Name != "" {
			return nil, fmt.Errorf("invalid/duplicate player %q", v.Name)
		}
		players[v.Name] = v
	}
	seeds := map[int64]bool{}
	for _, s := range p.Seeds {
		if seeds[s] {
			return nil, fmt.Errorf("duplicate seed")
		}
		seeds[s] = true
	}
	pairs := map[[2]string]bool{}
	for _, pair := range p.Pairs {
		if pair[0] == pair[1] || players[pair[0]].Name == "" || players[pair[1]].Name == "" || pairs[pair] || pairs[[2]string{pair[1], pair[0]}] {
			return nil, fmt.Errorf("invalid/duplicate pair %v", pair)
		}
		pairs[pair] = true
	}
	return players, nil
}

func run() error {
	runtime.GOMAXPROCS(1)
	planPath := flag.String("plan", "", "experiment JSON (explicit players, pairs and seeds)")
	out := flag.String("out", "", "new output directory; never overwrite an experiment")
	replays := flag.Bool("replays", false, "save compressed complete games and sampled requests")
	flag.Parse()
	data, err := os.ReadFile(*planPath)
	if err != nil {
		return err
	}
	var p Plan
	if err = json.Unmarshal(data, &p); err != nil {
		return err
	}
	players, err := p.validate()
	if err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf("--out is required")
	}
	if err = os.MkdirAll(filepath.Dir(*out), 0755); err != nil {
		return err
	}
	if err = os.Mkdir(*out, 0755); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	manifest := map[string]any{"plan": p, "binary_sha256": fmt.Sprintf("%x", sha256.Sum256(bin)), "go": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH, "gomaxprocs": 1, "engine": "BattlesnakeOfficial/rules v1.2.3", "board": "Standard 11x11; minimumFood=1; foodSpawnChance=15", "expected_games": len(p.Pairs) * len(p.Seeds) * 2}
	mb, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(*out, "manifest.json"), append(mb, '\n'), 0644); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(*out, "results.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	var requests *os.File
	if *replays {
		requests, err = os.Create(filepath.Join(*out, "requests.jsonl"))
		if err != nil {
			return err
		}
		defer requests.Close()
	}
	index := 0
	for _, pair := range p.Pairs {
		for _, seed := range p.Seeds {
			for _, swap := range []bool{false, true} {
				o := match.DuelOptions{Players: [2]match.Player{players[pair[0]], players[pair[1]]}, Seed: seed, Swap: swap, Nodes: p.Nodes, MoveMS: p.MoveMS, MaxTurns: p.MaxTurns}
				var replay *os.File
				var gz *gzip.Writer
				if *replays {
					replay, err = os.Create(filepath.Join(*out, fmt.Sprintf("game-%04d.jsonl.gz", index)))
					if err != nil {
						return err
					}
					gz = gzip.NewWriter(replay)
					o.Replay, o.Requests = gz, requests
				}
				r, playErr := match.RunDuel(o)
				if gz != nil {
					closeErr := gz.Close()
					fileErr := replay.Close()
					if playErr == nil {
						if closeErr != nil {
							playErr = closeErr
						} else {
							playErr = fileErr
						}
					}
				}
				if playErr != nil {
					return playErr
				}
				if err = json.NewEncoder(f).Encode(r); err != nil {
					return err
				}
				if err = f.Sync(); err != nil {
					return err
				}
				index++
				fmt.Printf("%d/%d %s:%s seed=%d swap=%t outcome=%d turns=%d\n", index, len(p.Pairs)*len(p.Seeds)*2, pair[0], pair[1], seed, swap, r.Outcome, r.Turns)
			}
		}
	}
	return os.WriteFile(filepath.Join(*out, "COMPLETE"), []byte("complete\n"), 0644)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
