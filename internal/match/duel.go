package match

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/game"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"time"

	rules "github.com/BattlesnakeOfficial/rules"
)

// Player describes a frozen search configuration or a simple baseline policy.
type Player struct {
	Name    string      `json:"name"`
	Policy  string      `json:"policy,omitempty"`
	Weights bot.Weights `json:"weights"`
}

func (p Player) Valid() bool {
	if p.Name == "" || !p.Weights.Valid() {
		return false
	}
	switch p.Policy {
	case "", "search", "random", "greedy", "space", "baseline":
		return true
	}
	return false
}

type DuelOptions struct {
	Players  [2]Player
	Seed     int64
	Swap     bool
	Nodes    int
	MoveMS   int
	MaxTurns int
	Replay   io.Writer
	Requests io.Writer
}

type DuelResult struct {
	Seed      int64      `json:"seed"`
	Swap      bool       `json:"swap"`
	Players   [2]string  `json:"players"`
	Outcome   int        `json:"outcome"` // +1: first player wins; -1: second; 0: draw.
	Turns     int        `json:"turns"`
	Causes    [2]string  `json:"causes"`
	TurnLimit bool       `json:"turn_limit"`
	Nodes     [2]int64   `json:"nodes"`
	MaxMoveMS [2]float64 `json:"max_move_ms"`
	Over500MS [2]int     `json:"over_500ms"`
	Seconds   float64    `json:"seconds"`
}

func RunDuel(o DuelOptions) (DuelResult, error) {
	r := DuelResult{Seed: o.Seed, Swap: o.Swap, Players: [2]string{o.Players[0].Name, o.Players[1].Name}}
	if o.Nodes < 0 || o.MoveMS < 0 || o.MoveMS > 350 || o.Nodes == 0 && o.MoveMS == 0 || o.MaxTurns < 1 {
		return r, fmt.Errorf("invalid duel limits")
	}
	for _, p := range o.Players {
		if !p.Valid() {
			return r, fmt.Errorf("invalid player %q", p.Name)
		}
	}
	board, err := rules.CreateDefaultBoardState(rules.NewSeedRand(o.Seed), 11, 11, []string{"a", "b"})
	if err != nil {
		return r, err
	}
	settings := rules.NewSettings(map[string]string{"foodSpawnChance": "15", "minimumFood": "1", rules.ParamHazardDamagePerTurn: "14"}).WithSeed(o.Seed)
	indices := [2]int{0, 1}
	if o.Swap {
		indices = [2]int{1, 0}
	}
	rng := [2]*rand.Rand{rand.New(rand.NewSource(o.Seed + 900000)), rand.New(rand.NewSource(o.Seed + 900001))}
	started := time.Now()
	for turn := 0; turn < o.MaxTurns; turn++ {
		// Both requests come from the same board. Neither player sees the other's move.
		states := [2]game.State{}
		for i, index := range indices {
			req := Request(board, index)
			states[i], err = game.FromRequest(req)
			if err != nil {
				return r, err
			}
			if o.Requests != nil && turn%20 == 0 {
				if err = json.NewEncoder(o.Requests).Encode(req); err != nil {
					return r, err
				}
			}
		}
		moves := make([]rules.SnakeMove, 2)
		for i, p := range o.Players {
			start := time.Now()
			var move game.Move
			if p.Policy == "" || p.Policy == "search" {
				cfg := bot.Config{Weights: p.Weights, MaxDepth: 64, MaxNodes: o.Nodes}
				if o.MoveMS > 0 {
					cfg.Deadline = start.Add(time.Duration(o.MoveMS) * time.Millisecond)
				}
				var stats bot.Stats
				move, stats = bot.Choose(states[i], cfg)
				r.Nodes[i] += int64(stats.Nodes)
			} else {
				move = bot.Baseline(states[i], p.Policy, rng[i])
			}
			elapsed := float64(time.Since(start).Microseconds()) / 1000
			r.MaxMoveMS[i] = max(r.MaxMoveMS[i], elapsed)
			if elapsed >= 500 {
				r.Over500MS[i]++
			}
			moves[i] = rules.SnakeMove{ID: board.Snakes[indices[i]].ID, Move: move.String()}
		}
		if o.Replay != nil {
			if err = json.NewEncoder(o.Replay).Encode(struct {
				Board *rules.BoardState `json:"board"`
				Moves []rules.SnakeMove `json:"moves"`
			}{board, moves}); err != nil {
				return r, err
			}
		}
		if err = Advance(board, moves, settings, true); err != nil {
			return r, err
		}
		r.Turns = turn + 1
		for i, index := range indices {
			r.Causes[i] = board.Snakes[index].EliminatedCause
		}
		if r.Causes[0] != "" || r.Causes[1] != "" {
			if r.Causes[0] == "" {
				r.Outcome = 1
			} else if r.Causes[1] == "" {
				r.Outcome = -1
			}
			break
		}
	}
	r.TurnLimit = r.Causes == [2]string{}
	r.Seconds = time.Since(started).Seconds()
	if o.Replay != nil {
		err = json.NewEncoder(o.Replay).Encode(struct {
			Board  *rules.BoardState `json:"board"`
			Result DuelResult        `json:"result"`
		}{board, r})
	}
	return r, err
}
