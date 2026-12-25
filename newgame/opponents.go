package newgame

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/turn"
)

// Difficulties of the simple new game.
const (
	Easy = iota
	Standard
	Harder
	Expert
)

// Kinds of Choice.
const (
	PlaysStandardRace = iota // Number 0 to 5, RandomRace, or ExpansionPlayer
	PlaysOwnRace             // Number is an index of the own races
	PlaysComputer            // Number is the kind 0 to 5 or RandomRace; Level is 0 to 3 or RandomLevel
)

const (
	RandomRace      = 6
	ExpansionPlayer = 7 // the place of a person, for now played by the computer
	RandomLevel     = 4
)

// Choice says who plays in one place of a new game.
type Choice struct{ Plays, Number, Level int }

// DefaultConditions are the conditions of victory that the dialogs start with.
func DefaultConditions(universeSize uint16) [10]uint8 {
	const on = engine.ConditionCounts
	return [10]uint8{on | 8, on | 14, on | 2, 10, on | 8, 9, 9, 7, 1, uint8(2 * universeSize)}
}

// SimpleSettings gives the settings that a difficulty means, and draws who plays against the person, who comes first
// in the result.
func SimpleSettings(universeSize uint16, difficulty int, data *gamedata.Data, rnd *engine.Random) (Settings, []Choice) {
	const firstTitle, sizes, normal, moderate, farther = 455, 5, 1, 1, 2
	players := ChooseOpponents(universeSize, difficulty, rnd)
	s := Settings{UniverseSize: universeSize, PlanetDensity: normal, StartingDistance: moderate, VictoryConditions: DefaultConditions(universeSize)}
	if difficulty >= Harder {
		s.StartingDistance = farther
	}
	if difficulty == Expert {
		s.Options = engine.GameComputersAllied
	}
	s.Name, _ = data.Text(firstTitle + difficulty*sizes + int(universeSize))
	return s, players
}

// choosePlayerCount: the number of players goes by the size of the universe; in the harder games it varies.
func choosePlayerCount(universeSize uint16, difficulty int, rnd *engine.Random) int {
	expert, hard := difficulty == Expert, difficulty >= Harder
	happens := func(possible bool, chances int) bool { return possible && rnd.Below(int16(chances)) == 0 }
	common := 7 - difficulty
	switch universeSize {
	case 0:
		if happens(expert, 3) {
			return 3
		}
		return 2
	case 1:
		switch {
		case happens(expert, 4):
			return 5
		case happens(hard, 6-difficulty):
			return 4
		}
		return 3
	case 2:
		switch {
		case happens(expert, 10):
			return 9
		case happens(expert, 10):
			return 5
		case happens(hard, common):
			return 8
		case happens(hard, common):
			return 6
		}
		return 7
	case 3:
		switch {
		case happens(expert, 10):
			return int(rnd.Below(2)) + 14
		case happens(expert, 10):
			return 10 - int(rnd.Below(2))
		case happens(hard, common):
			return 13
		case happens(hard, common):
			return 11
		}
		return 12
	}
	switch {
	case happens(expert, 10):
		return 13 - int(rnd.Below(3))
	case happens(hard, 9-difficulty):
		return 14
	case happens(hard, common):
		return 15
	}
	return 16
}

// ChooseOpponents draws the number of players and the computer players of a simple new game. Place 0 is for the
// person, with the first standard race.
func ChooseOpponents(universeSize uint16, difficulty int, rnd *engine.Random) []Choice {
	computer := func(kind, level int) Choice { return Choice{PlaysComputer, kind, level} }
	// The players before (count * times + plus) / parts + 1 get this one; the last of a row is for the rest.
	type share struct {
		times, plus, parts int
		choice             Choice
	}
	shares := [...][]share{
		Easy: {{1, 1, 3, computer(2, 0)}, {2, 2, 3, computer(3, 0)}, {5, 5, 6, computer(1, 0)}, {0, 0, 0, computer(RandomRace, 0)}},
		Standard: {{2, 10, 7, computer(1, 1)}, {3, 3, 7, computer(0, 1)}, {4, 2, 7, computer(2, 1)}, {5, 1, 7, computer(3, 1)}, {6, 0, 7, computer(4, 1)},
			{0, 0, 0, computer(RandomRace, RandomLevel)}},
		Harder: {{2, 10, 7, computer(4, 2)}, {3, 3, 7, computer(1, 2)}, {4, 2, 7, computer(0, 2)}, {5, 1, 7, computer(5, 2)}, {6, 0, 7, computer(6, 2)},
			{0, 0, 0, computer(RandomRace, RandomLevel)}},
		Expert: {{1, 1, 3, computer(0, 3)}, {6, 5, 12, computer(5, 3)}, {5, 0, 6, computer(4, 3)}, {0, 0, 0, computer(RandomRace, 3)}},
	}[difficulty]
	count := choosePlayerCount(universeSize, difficulty, rnd)
	players := make([]Choice, count)
	for player := 1; player < count; player++ {
		n := slices.IndexFunc(shares, func(s share) bool { return s.parts == 0 || (count*s.times+s.plus)/s.parts+1 > player })
		players[player] = shares[n].choice
	}
	for player := 1; player < count-1; player++ { // QUIRK: nobody keeps the place of the first deal
		other := int(rnd.Below(int16(count-player-1))) + player + 1
		players[player], players[other] = players[other], players[player]
	}
	return players
}

// MakePlayers gives the players for what was chosen in the dialogs. own are the races that Choice.Number of
// PlaysOwnRace means.
func MakePlayers(choices []Choice, own []engine.Player, data *gamedata.Data, rnd *engine.Random) ([]engine.Player, error) {
	const nobodyKnows = 0xffffffff
	players := make([]engine.Player, len(choices))
	for n, c := range choices {
		p := &players[n]
		switch {
		case c.Plays == PlaysOwnRace:
			*p = own[c.Number]
		case c.Plays == PlaysComputer:
			kind, level := c.Number, c.Level
			if level >= RandomLevel {
				level = int(rnd.Below(RandomLevel))
			}
			if kind >= RandomRace {
				kind = int(rnd.Below(RandomRace))
			}
			*p = ComputerRace(kind, level, data)
		case c.Number >= ExpansionPlayer:
			*p = StandardRace(int(rnd.Below(int16(len(data.Races.Standard)))), data)
			p.StatusFlags = p.StatusFlags&^engine.PlayerAILevelMask | engine.PlayerStatusComputer | engine.PlayerAIKindMask
			p.Password = nobodyKnows
		default:
			*p = StandardRace(c.Number, data)
		}
	}
	if err := checkRaces(players, data, rnd); err != nil {
		return nil, err
	}
	makeNamesDifferent(players, true, data, rnd)
	makeEmblemsDifferent(players, true, rnd)
	return players, nil
}

// SetVictory sets the value of a condition of victory in steps, within its limits, and gives the value it got. The
// number of conditions needed is limited by those that are switched on.
func (s *Settings) SetVictory(condition int, value int16) int16 {
	most := [...]int16{16, 18, 4, 19, 28, 49, 29, 87, 7, 47}
	b := &s.VictoryConditions[condition]
	value = min(max(value, 0), most[condition])
	*b = *b&engine.ConditionCounts | uint8(value)
	if condition == engine.ConditionsNeeded {
		value = turn.ConditionValue(&engine.GameHeader{VictoryConditions: s.VictoryConditions}, condition)
		*b = *b&engine.ConditionCounts | uint8(value)
	}
	return value
}

// EnableVictory lets a condition of victory count, or not.
func (s *Settings) EnableVictory(condition int, on bool) {
	s.VictoryConditions[condition] &= engine.ConditionValueMask
	if on {
		s.VictoryConditions[condition] |= engine.ConditionCounts
	}
}
