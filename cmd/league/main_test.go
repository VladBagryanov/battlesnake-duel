package main

import (
	"battlesnake-duel/internal/bot"
	"battlesnake-duel/internal/match"
	"testing"
)

func TestPlanRejectsContaminatedSchedule(t *testing.T) {
	w := bot.DefaultWeights()
	base := Plan{Stage: "train", Nodes: 100, MaxTurns: 20, Players: []match.Player{{Name: "a", Weights: w}, {Name: "b", Weights: w}}, Pairs: [][2]string{{"a", "b"}}, Seeds: []int64{1, 2}}
	if _, err := base.validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Plan){
		func(p *Plan) { p.Seeds = []int64{1, 1} },
		func(p *Plan) { p.Pairs = [][2]string{{"a", "b"}, {"b", "a"}} },
		func(p *Plan) { p.Pairs = [][2]string{{"a", "unknown"}} },
		func(p *Plan) { p.Nodes = 0 },
		func(p *Plan) { p.MoveMS = 501 },
	} {
		p := base
		change(&p)
		if _, err := p.validate(); err == nil {
			t.Fatal("invalid schedule accepted")
		}
	}
}
