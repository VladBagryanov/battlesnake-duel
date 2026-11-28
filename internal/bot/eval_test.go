package bot

import (
	"battlesnake-duel/internal/game"
	"testing"
)

func TestTemporalSpaceSeesOpeningTail(t *testing.T) {
	s := game.State{Width: 5, Height: 5}
	s.Snakes[0] = game.Snake{Alive: true, Health: 90, Length: 8}
	copy(s.Snakes[0].Body[:], []int16{6, 5, 10, 11, 12, 7, 2, 3})
	s.Snakes[1] = game.Snake{Alive: true, Health: 90, Length: 3}
	copy(s.Snakes[1].Body[:], []int16{24, 24, 24})
	a, b := FeaturesWithMode(&s, false), FeaturesWithMode(&s, true)
	if a.Space[0] != 3 || b.Space[0] <= a.Space[0] || a.Mobility != b.Mobility {
		t.Fatalf("static=%+v temporal=%+v", a, b)
	}
	// An actual escape exists via cells 1,2,3,8 as the old body vacates them.
	for _, moves := range [][2]game.Move{{game.Down, game.Left}, {game.Right, game.Down}, {game.Right, game.Left}, {game.Up, game.Down}} {
		s = s.Step(moves)
		if !s.Snakes[0].Alive {
			t.Fatal("escape is not legal")
		}
	}
}

func TestTemporalDoesNotReleaseDuplicatedTailEarly(t *testing.T) {
	s := game.State{Width: 5, Height: 5}
	s.Snakes[0] = game.Snake{Alive: true, Health: 90, Length: 7}
	copy(s.Snakes[0].Body[:], []int16{1, 0, 5, 6, 7, 2, 2})
	f := FeaturesWithMode(&s, true)
	if f.Mobility[0] != 0 {
		t.Fatalf("duplicated tail incorrectly accessible: %+v", f)
	}
	if next := s.Step([2]game.Move{game.Right, game.Up}); next.Snakes[0].Alive {
		t.Fatal("expected body collision")
	}
}

func TestTemporalSearchMatchesExhaustive(t *testing.T) {
	s := fixture()
	c := DefaultConfig()
	c.Weights.Temporal = true
	c.MaxDepth = 3
	m, stats := Choose(s, c)
	want := brute(s, 3, c.Weights)
	value := Win * 2
	for _, n := range game.Moves {
		value = min(value, brute(s.Step([2]game.Move{m, n}), 2, c.Weights))
	}
	if stats.Score != want || value != want {
		t.Fatalf("got %v/%v, want %v", stats.Score, value, want)
	}
}
