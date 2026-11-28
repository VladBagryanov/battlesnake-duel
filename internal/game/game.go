// Package game implements Standard two-snake transitions, without random food spawning.
package game

import (
	"fmt"
)

const MaxCells = 625
const MaxBody = MaxCells + 1

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}
type APISnake struct {
	ID     string  `json:"id"`
	Name   string  `json:"name,omitempty"`
	Health int     `json:"health"`
	Body   []Point `json:"body"`
	Head   Point   `json:"head"`
	Length int     `json:"length"`
}
type Settings struct {
	FoodSpawnChance int `json:"foodSpawnChance"`
	MinimumFood     int `json:"minimumFood"`
	HazardDamage    int `json:"hazardDamagePerTurn"`
}
type Request struct {
	Game struct {
		ID      string `json:"id"`
		Timeout int    `json:"timeout"`
		Ruleset struct {
			Name     string   `json:"name"`
			Version  string   `json:"version"`
			Settings Settings `json:"settings"`
		} `json:"ruleset"`
	} `json:"game"`
	Turn  int `json:"turn"`
	Board struct {
		Width   int        `json:"width"`
		Height  int        `json:"height"`
		Food    []Point    `json:"food"`
		Hazards []Point    `json:"hazards"`
		Snakes  []APISnake `json:"snakes"`
	} `json:"board"`
	You APISnake `json:"you"`
}
type Move uint8

const (
	Up Move = iota
	Down
	Left
	Right
)

var Moves = [4]Move{Up, Down, Left, Right}

func (m Move) String() string { return [4]string{"up", "down", "left", "right"}[m] }
func ParseMove(s string) (Move, error) {
	for _, m := range Moves {
		if m.String() == s {
			return m, nil
		}
	}
	return Up, fmt.Errorf("invalid move %q", s)
}

type Bits [10]uint64

func (b Bits) Has(c int16) bool { return c >= 0 && int(c) < MaxCells && b[c/64]&(1<<uint(c%64)) != 0 }
func (b *Bits) Set(c int16)     { b[c/64] |= 1 << uint(c%64) }
func (b *Bits) Clear(c int16)   { b[c/64] &^= 1 << uint(c%64) }

type Snake struct {
	Body   [MaxBody]int16
	Length int
	Health int
	Alive  bool
	Cause  string
}
type State struct {
	Width, Height int
	Snakes        [2]Snake
	Food          Bits
	Hazards       [MaxCells]uint8
	HazardDamage  int
}

func (s *State) Cell(p Point) int16  { return int16(p.Y*s.Width + p.X) }
func (s *State) Point(c int16) Point { return Point{int(c) % s.Width, int(c) / s.Width} }
func (s *State) Next(c int16, m Move) int16 {
	if c < 0 {
		return -1
	}
	switch m {
	case Up:
		if int(c)+s.Width < s.Width*s.Height {
			return c + int16(s.Width)
		}
	case Down:
		if int(c) >= s.Width {
			return c - int16(s.Width)
		}
	case Left:
		if int(c)%s.Width != 0 {
			return c - 1
		}
	case Right:
		if int(c)%s.Width != s.Width-1 {
			return c + 1
		}
	}
	return -1
}
func FromRequest(r Request) (State, error) {
	s := State{Width: r.Board.Width, Height: r.Board.Height, HazardDamage: r.Game.Ruleset.Settings.HazardDamage}
	if s.Width < 2 || s.Height < 2 || s.Width > 25 || s.Height > 25 {
		return s, fmt.Errorf("board dimensions must be 2..25")
	}
	if r.Game.Ruleset.Name != "" && r.Game.Ruleset.Name != "standard" && r.Game.Ruleset.Name != "solo" {
		return s, fmt.Errorf("only Standard/solo supported")
	}
	if len(r.Board.Snakes) < 1 || len(r.Board.Snakes) > 2 {
		return s, fmt.Errorf("expected one or two snakes")
	}
	valid := func(p Point) bool { return p.X >= 0 && p.Y >= 0 && p.X < s.Width && p.Y < s.Height }
	if s.HazardDamage < 0 || s.HazardDamage > 1000 {
		return s, fmt.Errorf("invalid hazard damage")
	}
	found := false
	seenIDs := map[string]bool{}
	for _, a := range r.Board.Snakes {
		if a.ID == "" || seenIDs[a.ID] {
			return s, fmt.Errorf("empty or duplicate snake id")
		}
		seenIDs[a.ID] = true
		i := 1
		if a.ID == r.You.ID {
			i = 0
			if found {
				return s, fmt.Errorf("duplicate you id")
			}
			found = true
		}
		if len(a.Body) == 0 || len(a.Body) > MaxBody || a.Health < 1 || a.Health > 100 {
			return s, fmt.Errorf("invalid live snake")
		}
		sn := &s.Snakes[i]
		sn.Length = len(a.Body)
		sn.Health = a.Health
		sn.Alive = true
		for j, p := range a.Body {
			if !valid(p) {
				return s, fmt.Errorf("body outside board")
			}
			sn.Body[j] = s.Cell(p)
		}
	}
	if !found {
		return s, fmt.Errorf("you is absent from board")
	}
	for _, p := range r.Board.Food {
		if !valid(p) {
			return s, fmt.Errorf("food outside board")
		}
		s.Food.Set(s.Cell(p))
	}
	for _, p := range r.Board.Hazards {
		if !valid(p) {
			return s, fmt.Errorf("hazard outside board")
		}
		if s.Hazards[s.Cell(p)] < 255 {
			s.Hazards[s.Cell(p)]++
		}
	}
	return s, nil
}

// Step applies movement, health/hazards, feeding, immediate eliminations, then
// simultaneous collision eliminations. A snake dying of starvation/walls is
// removed before collision checks, as in the official Standard rules.
func (s State) Step(m [2]Move) State {
	eaten := [2]int16{-1, -1}
	for i := range s.Snakes {
		sn := &s.Snakes[i]
		if !sn.Alive {
			continue
		}
		next := s.Next(sn.Body[0], m[i])
		copy(sn.Body[1:sn.Length], sn.Body[:sn.Length-1])
		sn.Body[0] = next
		sn.Health--
		if s.Food.Has(next) {
			if sn.Length < MaxBody {
				sn.Body[sn.Length] = sn.Body[sn.Length-1]
				sn.Length++
			}
			sn.Health = 100
			eaten[i] = next
		} else if next >= 0 {
			sn.Health -= int(s.Hazards[next]) * s.HazardDamage
			if s.Hazards[next] > 0 {
				sn.Health = max(0, min(100, sn.Health))
			}
			if sn.Health <= 0 && s.Hazards[next] > 0 {
				sn.Alive = false
				sn.Cause = "hazard"
			}
		}
	}
	for _, c := range eaten {
		if c >= 0 {
			s.Food.Clear(c)
		}
	}
	for i := range s.Snakes {
		sn := &s.Snakes[i]
		if !sn.Alive {
			continue
		}
		if sn.Health <= 0 {
			sn.Alive = false
			sn.Cause = "out-of-health"
		} else if sn.Body[0] < 0 {
			sn.Alive = false
			sn.Cause = "wall-collision"
		}
	}
	causes := [2]string{}
	for i := range s.Snakes {
		sn := &s.Snakes[i]
		if !sn.Alive {
			continue
		}
		head := sn.Body[0]
		for j := 1; j < sn.Length; j++ {
			if sn.Body[j] == head {
				causes[i] = "snake-self-collision"
				break
			}
		}
		if causes[i] != "" {
			continue
		}
		other := &s.Snakes[1-i]
		if !other.Alive {
			continue
		}
		for j := 1; j < other.Length; j++ {
			if other.Body[j] == head {
				causes[i] = "snake-collision"
				break
			}
		}
		if causes[i] == "" && other.Body[0] == head && sn.Length <= other.Length {
			causes[i] = "head-collision"
		}
	}
	for i, c := range causes {
		if c != "" {
			s.Snakes[i].Alive = false
			s.Snakes[i].Cause = c
		}
	}
	return s
}
func (s *State) Hash() uint64 {
	h := uint64(14695981039346656037)
	mix := func(x uint64) { h ^= x; h *= 1099511628211 }
	mix(uint64(s.Width))
	mix(uint64(s.Height))
	for i := range s.Snakes {
		sn := &s.Snakes[i]
		if !sn.Alive {
			mix(0)
			continue
		}
		mix(1)
		mix(uint64(sn.Health))
		mix(uint64(sn.Length))
		for _, c := range sn.Body[:sn.Length] {
			mix(uint64(c + 1))
		}
	}
	for _, x := range s.Food {
		mix(x)
	}
	// Hazards and their damage are immutable during a Standard request/search.
	return h
}
