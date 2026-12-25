package newgame

import (
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// checkRaces: a person's race that spends too many points becomes the first standard race; a player without a name
// gets a random one.
func checkRaces(players []engine.Player, data *gamedata.Data, rnd *engine.Random) error {
	for n := range players {
		p := &players[n]
		if !raceCounts(p) {
			return fmt.Errorf("newgame: the race of player %d has traits that do not exist", n+1)
		}
		if !p.IsComputer() && !engine.RaceValid(p, data) {
			*p = StandardRace(0, data)
		}
		if p.Name.String() == "" {
			p.Name.Set(data.Races.RandomNames[rnd.Below(randomNames)])
		}
	}
	return nil
}

// makeNamesDifferent: the second player with a name gets the next one that nobody has; the dialogs also set the
// plural of it.
func makeNamesDifferent(players []engine.Player, withPlural bool, data *gamedata.Data, rnd *engine.Random) {
	taken := func(players []engine.Player, name string) bool {
		return slices.ContainsFunc(players, func(p engine.Player) bool { return p.Name.String() == name })
	}
	for n := range players {
		p := &players[n]
		if !taken(players[:n], p.Name.String()) {
			continue
		}
		name := int(rnd.Below(randomNames))
		for taken(players, data.Races.RandomNames[name]) {
			name = (name + 1) % randomNames
		}
		p.Name.Set(data.Races.RandomNames[name])
		if withPlural {
			p.PluralName.Set(data.Races.RandomNames[name] + "s")
		}
	}
}

// makeEmblemsDifferent: of two players with the same emblem one, at random, gets another. The dialogs give every
// computer player a new one.
func makeEmblemsDifferent(players []engine.Player, renewComputers bool, rnd *engine.Random) {
	const count, none = 32, -1
	emblems := make([]int, len(players))
	for n := range players {
		emblems[n] = int(players[n].Picture())
		if renewComputers && players[n].IsComputer() {
			emblems[n] = none
		}
	}
	for n := range emblems {
		if other := slices.Index(emblems, emblems[n]); emblems[n] != none && other < n {
			if rnd.Below(2) != 0 {
				other = n
			}
			emblems[other] = none
		}
	}
	for n := range emblems {
		if emblems[n] == none {
			e := int(rnd.Below(count))
			for slices.Contains(emblems, e) {
				e = (e + 1) % count
			}
			emblems[n] = e
		}
		players[n].RecordFlags = players[n].RecordFlags&engine.PlayerRecordLongMask | uint8(emblems[n])<<engine.PlayerPictureShift
	}
}
