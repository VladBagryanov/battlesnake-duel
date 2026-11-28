package bot

import (
	"battlesnake-duel/internal/game"
	"math"
)

const Win = 1000000.0

type Weights struct {
	Temporal  bool    `json:"temporal,omitempty"`
	Space     float64 `json:"space"`
	Territory float64 `json:"territory"`
	Length    float64 `json:"length"`
	Food      float64 `json:"food"`
	Mobility  float64 `json:"mobility"`
	Trap      float64 `json:"trap"`
}

func DefaultWeights() Weights {
	return Weights{Temporal: true, Space: 2, Territory: 3, Length: 54, Food: 12, Mobility: 12, Trap: 90}
}

// PublishedWeights freezes the v2 evaluator for baseline comparisons.
func PublishedWeights() Weights {
	return Weights{Space: 2, Territory: 3, Length: 18, Food: 5, Mobility: 12, Trap: 90}
}
func (w Weights) Valid() bool {
	for _, v := range []float64{w.Space, w.Territory, w.Length, w.Food, w.Mobility, w.Trap} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1000 {
			return false
		}
	}
	return true
}

type Features struct {
	Space        [2]int
	Territory    [2]int
	FoodDistance [2]int
	Mobility     [2]int
}

func FeaturesOf(s *game.State) Features {
	return FeaturesWithMode(s, false)
}

// FeaturesWithMode optionally admits existing body cells at their earliest
// release time without growth. It does not prove that a snake can survive:
// future heads, growth, and paths that revisit a cell are not modelled here.
func FeaturesWithMode(s *game.State, temporal bool) Features {
	f := Features{FoodDistance: [2]int{999, 999}}
	// Earliest release assuming no future growth; max handles stacked segments.
	var release [game.MaxCells]int16
	for i := range s.Snakes {
		sn := &s.Snakes[i]
		if !sn.Alive {
			continue
		}
		for j := 0; j < sn.Length; j++ {
			if sn.Body[j] >= 0 {
				if temporal {
					release[sn.Body[j]] = max(release[sn.Body[j]], int16(sn.Length-j))
				} else if j < sn.Length-1 {
					release[sn.Body[j]] = game.MaxCells + 1
				}
			}
		}
	}
	var dist [2][game.MaxCells]int16
	for i := 0; i < 2; i++ {
		for j := 0; j < s.Width*s.Height; j++ {
			dist[i][j] = -1
		}
		if !s.Snakes[i].Alive {
			continue
		}
		head := s.Snakes[i].Body[0]
		var q [game.MaxCells]int16
		q[0] = head
		dist[i][head] = 0
		end := 1
		for pos := 0; pos < end; pos++ {
			c := q[pos]
			f.Space[i]++
			if s.Food.Has(c) && int(dist[i][c]) < f.FoodDistance[i] {
				f.FoodDistance[i] = int(dist[i][c])
			}
			for _, m := range game.Moves {
				n := s.Next(c, m)
				if n < 0 || dist[i][n] >= 0 || dist[i][c]+1 < release[n] {
					continue
				}
				dist[i][n] = dist[i][c] + 1
				q[end] = n
				end++
			}
		}
		for _, m := range game.Moves {
			n := s.Next(head, m)
			if n >= 0 && release[n] <= 1 {
				f.Mobility[i]++
			}
		}
	}
	for c := 0; c < s.Width*s.Height; c++ {
		a, b := dist[0][c], dist[1][c]
		if a >= 0 && (b < 0 || a < b || a == b && s.Snakes[0].Length > s.Snakes[1].Length) {
			f.Territory[0]++
		}
		if b >= 0 && (a < 0 || b < a || a == b && s.Snakes[1].Length > s.Snakes[0].Length) {
			f.Territory[1]++
		}
	}
	return f
}
func Terminal(s *game.State) (float64, bool) {
	if !s.Snakes[0].Alive && !s.Snakes[1].Alive {
		return -Win / 4, true
	}
	if !s.Snakes[0].Alive {
		return -Win, true
	}
	if !s.Snakes[1].Alive {
		return Win, true
	}
	return 0, false
}
func Evaluate(s *game.State, w Weights) float64 {
	if v, ok := Terminal(s); ok {
		return v
	}
	f := FeaturesWithMode(s, w.Temporal)
	var score [2]float64
	for i := range s.Snakes {
		sn := &s.Snakes[i]
		// Reachability allows a body cell once its current segment could have
		// vacated it. Future growth and newly occupied cells are still handled
		// only by search, so this is a heuristic rather than a survival proof.
		deficit := max(0, sn.Length-f.Space[i])
		d := f.FoodDistance[i]
		food := 0.0
		if d < 999 {
			urgency := 1.0 + float64(max(0, 45-sn.Health))/10
			food = -w.Food * urgency * float64(d)
			if d >= sn.Health {
				food -= 1500
			}
		}
		if d == 999 && sn.Health < 35 {
			food -= float64(35-sn.Health) * 30
		}
		score[i] = w.Space*float64(min(f.Space[i], sn.Length*2)) + w.Territory*float64(f.Territory[i]) + w.Length*float64(sn.Length) + food + w.Mobility*float64(f.Mobility[i]) - w.Trap*float64(deficit)
	}
	return max(-Win/10, min(Win/10, score[0]-score[1]))
}
