package match

import (
	"battlesnake-duel/internal/bot"
	"bytes"
	"testing"
)

func TestReproducibleMatches(t *testing.T) {
	c := bot.DefaultConfig()
	c.MaxNodes = 400
	var a, b bytes.Buffer
	o := Options{Seed: 374, Opponent: "baseline", Config: c, MaxTurns: 80, Replay: &a}
	x, e := Run(o)
	if e != nil {
		t.Fatal(e)
	}
	o.Replay = &b
	y, e := Run(o)
	if e != nil {
		t.Fatal(e)
	}
	x.MaxMoveMS = 0
	y.MaxMoveMS = 0
	if x != y {
		t.Fatalf("results differ: %+v %+v", x, y)
	}
	// Final replay line includes elapsed timing, so compare frames only.
	aa := bytes.Split(bytes.TrimSpace(a.Bytes()), []byte("\n"))
	bb := bytes.Split(bytes.TrimSpace(b.Bytes()), []byte("\n"))
	if len(aa) != len(bb) {
		t.Fatal("different replay length")
	}
	for i := 0; i < len(aa)-1; i++ {
		if !bytes.Equal(aa[i], bb[i]) {
			t.Fatalf("frame %d differs", i)
		}
	}
}
