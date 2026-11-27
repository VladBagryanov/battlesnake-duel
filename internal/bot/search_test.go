package bot

import (
	"battlesnake-duel/internal/game"
	"testing"
	"time"
)

func fixture() game.State {
	s := game.State{Width: 7, Height: 7}
	s.Snakes[0] = game.Snake{Alive: true, Health: 70, Length: 3}
	s.Snakes[1] = game.Snake{Alive: true, Health: 70, Length: 3}
	copy(s.Snakes[0].Body[:], []int16{9, 8, 7})
	copy(s.Snakes[1].Body[:], []int16{39, 40, 41})
	s.Food.Set(24)
	return s
}
func brute(s game.State, d int, w Weights) float64 {
	if v, ok := Terminal(&s); ok {
		return v
	}
	if d == 0 {
		return Evaluate(&s, w)
	}
	v := -Win * 2
	for _, a := range game.Moves {
		worst := Win * 2
		for _, b := range game.Moves {
			worst = min(worst, brute(s.Step([2]game.Move{a, b}), d-1, w))
		}
		v = max(v, worst)
	}
	return v
}
func TestSearchMatchesExhaustive(t *testing.T) {
	for d := 1; d <= 3; d++ {
		s := fixture()
		c := DefaultConfig()
		c.MaxDepth = d
		m, stats := Choose(s, c)
		want := brute(s, d, c.Weights)
		if stats.Score != want {
			t.Fatalf("depth %d: %v != %v", d, stats.Score, want)
		}
		value := Win * 2
		for _, b := range game.Moves {
			value = min(value, brute(s.Step([2]game.Move{m, b}), d-1, c.Weights))
		}
		if value != want {
			t.Fatalf("selected suboptimal move %v", m)
		}
	}
}
func TestDeadlineAndNodeFallback(t *testing.T) {
	s := fixture()
	for _, mode := range []string{"deadline", "nodes"} {
		cfg := DefaultConfig()
		if mode == "deadline" {
			cfg.Deadline = time.Now().Add(-time.Second)
		} else {
			cfg.MaxNodes = 1
		}
		move, stats := Choose(s, cfg)
		if move != Fallback(s, cfg.Weights) || !stats.Interrupted || stats.Depth != 0 {
			t.Fatalf("bad fallback %+v", stats)
		}
	}
}
func TestDeterministicNodeBudget(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxNodes = 2000
	a, x := Choose(fixture(), cfg)
	b, y := Choose(fixture(), cfg)
	if a != b || x.Nodes != y.Nodes || x.Depth != y.Depth {
		t.Fatal("nondeterministic node-budget search")
	}
}
func TestNoEscapeStillReturnsMove(t *testing.T) {
	s := fixture()
	s.Snakes[0].Health = 1
	s.Food = game.Bits{}
	m, _ := Choose(s, DefaultConfig())
	if m > game.Right {
		t.Fatal("invalid move")
	}
}
func TestTerminalPriority(t *testing.T) {
	s := fixture()
	s.Snakes[1].Alive = false
	if Evaluate(&s, DefaultWeights()) != Win {
		t.Fatal("win")
	}
	s.Snakes[0].Alive = false
	if Evaluate(&s, DefaultWeights()) != -Win/4 {
		t.Fatal("draw")
	}
	s.Snakes[1].Alive = true
	if Evaluate(&s, DefaultWeights()) != -Win {
		t.Fatal("loss")
	}
}

func TestSearchAcrossPositions(t *testing.T) {
 s:=fixture()
 for i:=0;i<20;i++ {
  s.Snakes[0].Health=20+i*3;s.Snakes[1].Health=80-i*2
  s.Food=game.Bits{};s.Food.Set(int16(14+i))
  cfg:=DefaultConfig();cfg.MaxDepth=3
  m,stats:=Choose(s,cfg);want:=brute(s,3,cfg.Weights)
  if stats.Score!=want {t.Fatalf("case %d got %v want %v",i,stats.Score,want)}
  value:=Win*2;for _,n:=range game.Moves{value=min(value,brute(s.Step([2]game.Move{m,n}),2,cfg.Weights))};if value!=want{t.Fatalf("case %d wrong move",i)}
 }
}
