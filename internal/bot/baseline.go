package bot

import (
	"battlesnake-duel/internal/game"
	"math/rand"
)

// Baseline policies are written for this project; they are not course reference snakes.
func Baseline(s game.State, policy string, rng *rand.Rand) game.Move {
	if policy == "baseline" {
		return Fallback(s, PublishedWeights())
	}
	legal := []game.Move{}
	best := -1e30
	chosen := game.Up
	for _, m := range game.Moves {
		n := s.Next(s.Snakes[0].Body[0], m)
		if n < 0 {
			continue
		}
		blocked := false
		for _, sn := range s.Snakes {
			if !sn.Alive {
				continue
			}
			for j := 0; j < sn.Length-1; j++ {
				if sn.Body[j] == n {
					blocked = true
				}
			}
		}
		if blocked {
			continue
		}
		legal = append(legal, m)
		next := s.Step([2]game.Move{m, game.Up})
		next.Snakes[0].Alive = true
		f := FeaturesOf(&next)
		d := f.FoodDistance[0]
		if d == 999 {
			d = s.Width * s.Height
		}
		value := -float64(d)
		if s.Food.Has(n) {
			value = 1
		}
		if policy == "space" {
			value = float64(f.Space[0])*10 - float64(d)
		}
		if value > best {
			best = value
			chosen = m
		}
	}
	if policy == "random" && len(legal) > 0 {
		return legal[rng.Intn(len(legal))]
	}
	return chosen
}
