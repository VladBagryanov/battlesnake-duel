// Package match runs experiments using the official rules, independently of our search simulator.
package match

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/game"
	"encoding/json"
	"fmt"
	rules "github.com/BattlesnakeOfficial/rules"
	"github.com/BattlesnakeOfficial/rules/maps"
	"io"
	"math/rand"
	"time"
)

type Result struct {
	Seed      int64     `json:"seed"`
	Swap      bool      `json:"swap"`
	Opponent  string    `json:"opponent"`
	Outcome   string    `json:"outcome"`
	Turns     int       `json:"turns"`
	Causes    [2]string `json:"causes"`
	MaxMoveMS float64   `json:"max_move_ms"`
	Timeouts  int       `json:"timeouts"`
	Nodes     int       `json:"nodes"`
}
type Options struct {
	Seed     int64
	Swap     bool
	Opponent string
	Config   bot.Config
	MaxTurns int
	Replay   io.Writer
	WallTime bool
	Requests io.Writer
}

func Request(b *rules.BoardState, you int) game.Request {
	var r game.Request
	r.Game.ID = "local"
	r.Game.Timeout = 500
	r.Game.Ruleset.Name = "standard"
	r.Game.Ruleset.Version = "v1.2.3"
	r.Game.Ruleset.Settings = game.Settings{FoodSpawnChance: 15, MinimumFood: 1, HazardDamage: 14}
	r.Turn = b.Turn
	r.Board.Width = b.Width
	r.Board.Height = b.Height
	for _, p := range b.Food {
		r.Board.Food = append(r.Board.Food, game.Point{X: p.X, Y: p.Y})
	}
	for _, p := range b.Hazards {
		r.Board.Hazards = append(r.Board.Hazards, game.Point{X: p.X, Y: p.Y})
	}
	for i, s := range b.Snakes {
		if s.EliminatedCause != "" {
			continue
		}
		a := game.APISnake{ID: s.ID, Health: s.Health, Length: len(s.Body)}
		for _, p := range s.Body {
			a.Body = append(a.Body, game.Point{X: p.X, Y: p.Y})
		}
		a.Head = a.Body[0]
		r.Board.Snakes = append(r.Board.Snakes, a)
		if i == you {
			r.You = a
		}
	}
	return r
}
func Advance(b *rules.BoardState, moves []rules.SnakeMove, settings rules.Settings, spawn bool) error {
	for _, fn := range []rules.StageFunc{rules.MoveSnakesStandard, rules.ReduceSnakeHealthStandard, rules.DamageHazardsStandard, rules.FeedSnakesStandard, rules.EliminateSnakesStandard} {
		if _, err := fn(b, settings, moves); err != nil {
			return err
		}
	}
	if spawn {
		next, err := maps.PostUpdateBoard(maps.StandardMap{}, b, settings)
		if err != nil {
			return err
		}
		*b = *next
	}
	b.Turn++
	return nil
}
func Run(o Options) (Result, error) {
	result := Result{Seed: o.Seed, Swap: o.Swap, Opponent: o.Opponent, Outcome: "draw"}
	rng := rules.NewSeedRand(o.Seed)
	b, err := rules.CreateDefaultBoardState(rng, 11, 11, []string{"a", "b"})
	if err != nil {
		return result, err
	}
	// Same seed + swap means identical initial board, but policies exchange positions.
	own := 0
	if o.Swap {
		own = 1
	}
	settings := rules.NewSettings(map[string]string{"foodSpawnChance": "15", "minimumFood": "1", rules.ParamHazardDamagePerTurn: "14"}).WithSeed(o.Seed)
	prng := rand.New(rand.NewSource(o.Seed + 900000))
	if o.MaxTurns == 0 {
		o.MaxTurns = 500
	}
	for turn := 0; turn < o.MaxTurns; turn++ {
		req := Request(b, own)
		s, err := game.FromRequest(req)
		if err != nil {
			return result, err
		}
		if o.Requests != nil && (turn == 0 || turn%20 == 0) {
			_ = json.NewEncoder(o.Requests).Encode(req)
		}
		cfg := o.Config
		if o.WallTime {
			cfg.Deadline = time.Now().Add(350 * time.Millisecond)
		}
		start := time.Now()
		move, stats := bot.Choose(s, cfg)
		elapsed := float64(time.Since(start).Microseconds()) / 1000
		result.MaxMoveMS = max(result.MaxMoveMS, elapsed)
		result.Nodes += stats.Nodes
		if elapsed >= 500 {
			result.Timeouts++
		}
		otherState, err := game.FromRequest(Request(b, 1-own))
		if err != nil {
			return result, err
		}
		otherMove := bot.Baseline(otherState, o.Opponent, prng)
		moves := []rules.SnakeMove{{ID: b.Snakes[own].ID, Move: move.String()}, {ID: b.Snakes[1-own].ID, Move: otherMove.String()}}
		if o.Replay != nil {
			_ = json.NewEncoder(o.Replay).Encode(struct {
				Board *rules.BoardState `json:"board"`
				Moves []rules.SnakeMove `json:"moves"`
			}{b, moves})
		}
		if err := Advance(b, moves, settings, true); err != nil {
			return result, fmt.Errorf("turn %d: %w", turn, err)
		}
		result.Turns = turn + 1
		dead0, dead1 := b.Snakes[own].EliminatedCause != "", b.Snakes[1-own].EliminatedCause != ""
		if dead0 || dead1 {
			result.Causes = [2]string{b.Snakes[own].EliminatedCause, b.Snakes[1-own].EliminatedCause}
			if dead0 && !dead1 {
				result.Outcome = "loss"
			}
			if dead1 && !dead0 {
				result.Outcome = "win"
			}
			break
		}
	}
	if o.Replay != nil {
		_ = json.NewEncoder(o.Replay).Encode(struct {
			Board  *rules.BoardState `json:"board"`
			Result Result            `json:"result"`
		}{b, result})
	}
	return result, nil
}
