package bot

import (
	"battlesnake-duel/internal/game"
	"time"
)

type Config struct {
	Weights  Weights
	MaxDepth int
	MaxNodes int
	Deadline time.Time
	Now      func() time.Time
}
type Stats struct {
	Nodes       int     `json:"nodes"`
	Depth       int     `json:"depth"`
	Score       float64 `json:"score"`
	DurationMS  float64 `json:"duration_ms"`
	Interrupted bool    `json:"interrupted"`
}
type key struct {
	Hash  uint64
	Depth int
}
type entry struct {
	Score float64
	Move  game.Move
	Bound uint8
}
type moveOrder struct {
	Own   game.Move
	Reply [4]game.Move
}
type search struct {
	cfg   Config
	stats Stats
	cache map[key]entry
	best  map[uint64]moveOrder
}

func DefaultConfig() Config { return Config{Weights: DefaultWeights(), MaxDepth: 64} }
func Choose(s game.State, cfg Config) (game.Move, Stats) {
	started := time.Now()
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.MaxDepth <= 0 {
		cfg.MaxDepth = 64
	}
	x := search{cfg: cfg, cache: make(map[key]entry), best: make(map[uint64]moveOrder)}
	move := Fallback(s, cfg.Weights)
	bestScore := 0.0
	// Solo is useful for smoke tests; do not treat the missing opponent as a win.
	if !s.Snakes[1].Alive {
		return move, Stats{DurationMS: float64(time.Since(started).Microseconds()) / 1000}
	}
	for depth := 1; depth <= cfg.MaxDepth; depth++ {
		score, m, ok := x.solve(s, depth, -Win*2, Win*2)
		if !ok {
			x.stats.Interrupted = true
			break
		}
		move = m
		bestScore = score
		x.stats.Depth = depth
		if score >= Win || score <= -Win {
			break
		}
	}
	x.stats.Score = bestScore
	x.stats.DurationMS = float64(time.Since(started).Microseconds()) / 1000
	return move, x.stats
}
func (x *search) exhausted() bool {
	return x.cfg.MaxNodes > 0 && x.stats.Nodes >= x.cfg.MaxNodes || !x.cfg.Deadline.IsZero() && !x.cfg.Now().Before(x.cfg.Deadline)
}
func order(s *game.State, i int, preferred game.Move) [4]game.Move {
	out := game.Moves
	values := [4]int{}
	for j, m := range out {
		n := s.Next(s.Snakes[i].Body[0], m)
		v := 0
		if n < 0 {
			v = -10000
		} else {
			if s.Food.Has(n) {
				v += 100
			}
			for k := 1; k < s.Snakes[i].Length-1; k++ {
				if s.Snakes[i].Body[k] == n {
					v -= 5000
				}
			}
		}
		if m == preferred {
			v += 1000
		}
		values[j] = v
	}
	for j := 1; j < 4; j++ {
		for k := j; k > 0 && values[k] > values[k-1]; k-- {
			out[k], out[k-1] = out[k-1], out[k]
			values[k], values[k-1] = values[k-1], values[k]
		}
	}
	return out
}
func (x *search) solve(s game.State, depth int, alpha, beta float64) (float64, game.Move, bool) {
	if x.exhausted() {
		return 0, game.Up, false
	}
	x.stats.Nodes++
	if v, ok := Terminal(&s); ok {
		return v, game.Up, true
	}
	if depth == 0 {
		return Evaluate(&s, x.cfg.Weights), game.Up, true
	}
	h := s.Hash()
	k := key{h, depth}
	a0, b0 := alpha, beta
	if e, ok := x.cache[k]; ok {
		switch e.Bound {
		case 0:
			return e.Score, e.Move, true
		case 1:
			alpha = max(alpha, e.Score)
		case 2:
			beta = min(beta, e.Score)
		}
		if alpha >= beta {
			return e.Score, e.Move, true
		}
	}
	ordering := x.best[h]
	own := order(&s, 0, ordering.Own)
	value := -Win * 2
	chosen := own[0]
	for _, m := range own {
		worst := Win * 2
		opp := order(&s, 1, ordering.Reply[m])
		for _, n := range opp {
			next := s.Step([2]game.Move{m, n})
			v, _, ok := x.solve(next, depth-1, alpha, min(beta, worst))
			if !ok {
				return 0, chosen, false
			}
			if v < worst {
				worst = v
				ordering.Reply[m] = n
			}
			if worst <= alpha {
				break
			}
		}
		if worst > value {
			value = worst
			chosen = m
		}
		alpha = max(alpha, value)
		if alpha >= beta {
			break
		}
	}
	bound := uint8(0)
	if value <= a0 {
		bound = 2
	} else if value >= b0 {
		bound = 1
	}
	if len(x.cache) < 50000 {
		x.cache[k] = entry{value, chosen, bound}
		ordering.Own = chosen
		x.best[h] = ordering
	}
	return value, chosen, true
}

// Fallback is computed before timed search and always returns a protocol-valid move.
func Fallback(s game.State, w Weights) game.Move {
	best := -Win * 3
	chosen := game.Up
	for _, m := range game.Moves {
		worst := Win * 2
		for _, n := range game.Moves {
			next := s.Step([2]game.Move{m, n})
			v := Evaluate(&next, w)
			if !s.Snakes[1].Alive && next.Snakes[0].Alive {
				f := FeaturesOf(&next)
				d := f.FoodDistance[0]
				if d == 999 {
					d = 0
				}
				v = float64(f.Space[0]*4 - d*3)
			}
			worst = min(worst, v)
		}
		if worst > best {
			best = worst
			chosen = m
		}
	}
	return chosen
}
