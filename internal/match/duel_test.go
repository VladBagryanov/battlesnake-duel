package match

import (
	"battlesnake-duel/internal/bot"
	"bytes"
	"testing"
)

func TestDuelReproducibleAndSwapsPlayers(t *testing.T) {
	w := bot.DefaultWeights()
	x := w
	x.Temporal = true
	o := DuelOptions{Players: [2]Player{{Name: "static", Weights: w}, {Name: "temporal", Weights: x}}, Seed: 82001, Nodes: 400, MaxTurns: 40}
	var a, b bytes.Buffer
	o.Replay = &a
	r, err := RunDuel(o)
	if err != nil {
		t.Fatal(err)
	}
	o.Replay = &b
	s, err := RunDuel(o)
	if err != nil {
		t.Fatal(err)
	}
	r.MaxMoveMS, s.MaxMoveMS = [2]float64{}, [2]float64{}
	r.Seconds, s.Seconds = 0, 0
	if r != s {
		t.Fatal("non-deterministic results")
	}
	aa, bb := bytes.Split(a.Bytes(), []byte("\n")), bytes.Split(b.Bytes(), []byte("\n"))
	if len(aa) != len(bb) {
		t.Fatal("replay length changed")
	}
	for i := 0; i < len(aa)-2; i++ {
		if !bytes.Equal(aa[i], bb[i]) {
			t.Fatalf("frame %d changed", i)
		}
	}
	// Swapping both policy order and positions reproduces the physical game.
	o.Players[0], o.Players[1] = o.Players[1], o.Players[0]
	o.Swap, o.Replay = true, nil
	u, err := RunDuel(o)
	if err != nil {
		t.Fatal(err)
	}
	if u.Outcome != -r.Outcome || u.Turns != r.Turns || u.Causes != [2]string{r.Causes[1], r.Causes[0]} || u.Nodes != [2]int64{r.Nodes[1], r.Nodes[0]} {
		t.Fatalf("swap changed physical game: %+v / %+v", r, u)
	}
}

func TestDuelRejectsUnboundedSearch(t *testing.T) {
	_, err := RunDuel(DuelOptions{MaxTurns: 10})
	if err == nil {
		t.Fatal("unbounded search accepted")
	}
}
