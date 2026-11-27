package game_test

import (
	"battlesnake-duel/internal/game"
	"battlesnake-duel/internal/match"
	rules "github.com/BattlesnakeOfficial/rules"
	"math/rand"
	"testing"
)

func snake(id string, health int, coords ...int) rules.Snake {
	s := rules.Snake{ID: id, Health: health}
	for i := 0; i < len(coords); i += 2 {
		s.Body = append(s.Body, rules.Point{X: coords[i], Y: coords[i+1]})
	}
	return s
}
func compare(t *testing.T, b *rules.BoardState, m [2]game.Move) {
	t.Helper()
	req := match.Request(b, 0)
	s, err := game.FromRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Step(m)
	want := b.Clone()
	settings := rules.NewSettings(map[string]string{"foodSpawnChance": "0", "minimumFood": "0", rules.ParamHazardDamagePerTurn: "14"})
	if err := match.Advance(want, []rules.SnakeMove{{ID: b.Snakes[0].ID, Move: m[0].String()}, {ID: b.Snakes[1].ID, Move: m[1].String()}}, settings, false); err != nil {
		t.Fatal(err)
	}
	for i, w := range want.Snakes {
		g := got.Snakes[i]
		if g.Alive != (w.EliminatedCause == "") {
			t.Fatalf("moves %v snake %d alive=%t want cause %s; board=%+v", m, i, g.Alive, w.EliminatedCause, b)
		}
		if g.Health != w.Health && !(g.Health < 0 && w.Health == 0) {
			t.Fatalf("health %d != %d", g.Health, w.Health)
		}
		if g.Length != len(w.Body) {
			t.Fatalf("length %d != %d", g.Length, len(w.Body))
		}
		for j, p := range w.Body {
			if p.X < 0 || p.Y < 0 || p.X >= b.Width || p.Y >= b.Height {
				if g.Body[j] != -1 {
					t.Fatal("wall sentinel")
				}
				continue
			}
			if g.Body[j] != int16(p.Y*b.Width+p.X) {
				t.Fatalf("body mismatch snake %d part %d", i, j)
			}
		}
	}
	for c := 0; c < b.Width*b.Height; c++ {
		found := false
		for _, p := range want.Food {
			if p.Y*b.Width+p.X == c {
				found = true
			}
		}
		if got.Food.Has(int16(c)) != found {
			t.Fatal("food mismatch")
		}
	}
}
func TestEdgeTransitions(t *testing.T) {
	cases := []struct {
		name          string
		a, b          rules.Snake
		food, hazards []rules.Point
	}{
		{"wall", snake("a", 90, 0, 0, 1, 0, 2, 0), snake("b", 90, 5, 5, 5, 4, 5, 3), nil, nil},
		{"own-tail", snake("a", 90, 2, 2, 2, 3, 1, 3, 1, 2), snake("b", 90, 5, 5, 5, 4, 5, 3), nil, nil},
		{"duplicate-tail", snake("a", 90, 2, 2, 2, 3, 1, 3, 1, 2, 1, 2), snake("b", 90, 5, 5, 5, 4, 5, 3), nil, nil},
		{"coiled", snake("a", 100, 1, 1, 1, 1, 1, 1), snake("b", 100, 5, 5, 5, 5, 5, 5), nil, nil},
		{"eat-last-health", snake("a", 1, 2, 2, 2, 1, 2, 0), snake("b", 90, 5, 5, 5, 4, 5, 3), []rules.Point{{X: 2, Y: 3}}, nil},
		{"equal-heads", snake("a", 90, 2, 3, 1, 3, 1, 2), snake("b", 90, 4, 3, 5, 3, 5, 2), nil, nil},
		{"unequal-heads", snake("a", 90, 2, 3, 1, 3, 1, 2, 1, 1), snake("b", 90, 4, 3, 5, 3, 5, 2), nil, nil},
		{"both-eat", snake("a", 90, 2, 3, 1, 3, 1, 2), snake("b", 90, 4, 3, 5, 3, 5, 2), []rules.Point{{X: 3, Y: 3}}, nil},
		{"starved-body-disappears", snake("a", 90, 3, 3, 3, 2, 3, 1), snake("b", 1, 4, 4, 4, 3, 4, 2), nil, nil},
		{"hazard-food", snake("a", 1, 2, 2, 2, 1, 2, 0), snake("b", 90, 5, 5, 5, 4, 5, 3), []rules.Point{{X: 2, Y: 3}}, []rules.Point{{X: 2, Y: 3}}},
		{"hazard-stacks", snake("a", 20, 2, 2, 2, 1, 2, 0), snake("b", 90, 5, 5, 5, 4, 5, 3), nil, []rules.Point{{X: 2, Y: 3}, {X: 2, Y: 3}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := rules.NewBoardState(7, 7).WithSnakes([]rules.Snake{tc.a, tc.b}).WithFood(tc.food).WithHazards(tc.hazards)
			for _, a := range game.Moves {
				for _, v := range game.Moves {
					compare(t, b, [2]game.Move{a, v})
				}
			}
		})
	}
}
func TestRandomReachableTransitions(t *testing.T) {
	rng := rand.New(rand.NewSource(725))
	count := 0
	for seed := int64(0); seed < 100; seed++ {
		b, err := rules.CreateDefaultBoardState(rules.NewSeedRand(seed), 11, 11, []string{"a", "b"})
		if err != nil {
			t.Fatal(err)
		}
		settings := rules.NewSettings(map[string]string{"foodSpawnChance": "15", "minimumFood": "1", rules.ParamHazardDamagePerTurn: "14"}).WithSeed(seed + 1)
		for turn := 0; turn < 60; turn++ {
			for _, a := range game.Moves {
				for _, v := range game.Moves {
					compare(t, b, [2]game.Move{a, v})
					count++
				}
			}
			moves := []rules.SnakeMove{}
			for i := 0; i < 2; i++ {
				s, _ := game.FromRequest(match.Request(b, i))
				candidates := []game.Move{}
				for _, m := range game.Moves {
					n := s.Next(s.Snakes[0].Body[0], m)
					if n < 0 {
						continue
					}
					blocked := false
					for _, sn := range s.Snakes {
						for _, c := range sn.Body[:sn.Length-1] {
							if c == n {
								blocked = true
							}
						}
					}
					if !blocked {
						candidates = append(candidates, m)
					}
				}
				m := game.Up
				if len(candidates) > 0 {
					m = candidates[rng.Intn(len(candidates))]
				}
				moves = append(moves, rules.SnakeMove{ID: b.Snakes[i].ID, Move: m.String()})
			}
			if err := match.Advance(b, moves, settings, true); err != nil {
				t.Fatal(err)
			}
			if b.Snakes[0].EliminatedCause != "" || b.Snakes[1].EliminatedCause != "" {
				break
			}
		}
	}
	t.Logf("Compared %d joint transitions", count)
}
