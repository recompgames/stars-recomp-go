// Package newgame makes new games: the universe with its planets, the home worlds, the players with their first
// designs and fleets, and the wormholes. Every random number is drawn in the order of the original.
package newgame

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// Settings are what a game is made from, besides the races.
type Settings struct {
	Name              string
	FileName          string // of the game's files without extension; Create does not look at it
	UniverseSize      uint16 // 0 tiny to 4 huge
	PlanetDensity     uint16 // 0 sparse to 3 packed
	StartingDistance  uint16 // 0 close to 3 distant
	Options           uint16 // engine.GameMaximumMinerals to engine.GameHighClumps; Create finds GameOnePerson out itself
	VictoryConditions [10]uint8
	TutorialRuns      bool // the program shows the tutorial, see engine.Game
}

// game is a game that is being made.
type game struct {
	*engine.Game
}

func (g *game) option(o uint16) bool { return g.Header.Options()&o != 0 }

func (g *game) roll(limit int16) int16 { return int16(g.Random.Below(limit)) }

// size is the width of the universe.
func (g *game) size() int16 { return int16((g.Header.UniverseSize + 1) * engine.UniverseSizeUnit) }

// Create makes a new game with one player for each race. rnd is seeded by the caller; the generator of the game
// goes on from it. clock, in milliseconds, becomes the number of the game. turn.FirstFiles writes its files.
func Create(s Settings, races []engine.Player, data *gamedata.Data, rnd *engine.Random, clock uint32) (*engine.Game, error) {
	const largest, densest, farthest, tutorialID = 4, 3, 3, 9236297
	if len(races) == 0 || len(races) > engine.MaxPlayers {
		return nil, fmt.Errorf("newgame: a game with %d players", len(races))
	}
	if s.UniverseSize > largest || s.PlanetDensity > densest || s.StartingDistance > farthest {
		return nil, fmt.Errorf("newgame: a universe of size %d, density %d and distance %d", s.UniverseSize, s.PlanetDensity, s.StartingDistance)
	}
	options := s.Options &^ engine.GameOnePerson
	g := &game{&engine.Game{Data: data, Random: *rnd, TutorialRuns: s.TutorialRuns, Header: engine.GameHeader{
		GameID: clock, UniverseSize: s.UniverseSize, PlanetDensity: s.PlanetDensity, PlayerCount: uint16(len(races)), StartingDistance: s.StartingDistance,
		Flags80: uint8(options), Flags81: uint8(options >> 8), VictoryConditions: s.VictoryConditions,
	}}}
	g.Header.GameName.Set(s.Name)
	if g.option(engine.GameTutorial) {
		g.Header.GameID = tutorialID
	}
	for n, race := range races {
		if !RaceCounts(&race) {
			return nil, fmt.Errorf("newgame: the race of player %d is damaged", n+1)
		}
		race.DesignCount = 0
		g.Players[n] = race
	}

	g.scatterPlanets()
	if g.option(engine.GameHighClumps) {
		g.drawPlanetsTogether()
	}
	g.namePlanets()
	g.makePlanets()
	g.makeStartingMinerals()
	homes, err := g.chooseHomeWorlds()
	if err != nil {
		return nil, err
	}
	g.preparePlayers(homes)
	g.makeHomeWorlds(homes)
	g.makeStartingFleets()
	if p := &g.Planets[0]; p.Owner == engine.None {
		p.SurfaceCargo = [4]uint32{}
	}
	g.makeBattlePlans()
	g.makeWormholes()
	if g.findOnlyPerson() {
		g.Header.Flags80 |= engine.GameOnePerson
		g.makeAllEnemies()
	}
	return g.Game, nil
}

func (g *game) makeBattlePlans() {
	const numberShift = 4
	for player := range g.Header.PlayerCount {
		for n, d := range g.Data.Rules.DefaultBattlePlans {
			plan := engine.BattlePlan{OwnerAndNumber: uint8(n<<numberShift) | uint8(player), Flags: d.Flags, Targets: d.Targets, AttackWho: d.AttackWho}
			plan.Name.Set(d.Name)
			g.BattlePlans[player] = append(g.BattlePlans[player], plan)
		}
	}
}

// findOnlyPerson says whether there is just one person in the game. The computer players get a password on the way.
// QUIRK: it stops at the second person, so the computer players after that one have none.
func (g *game) findOnlyPerson() bool {
	const personAway, computerPassword = 7, 156085230
	persons := 0
	for n := range g.Header.PlayerCount {
		if p := &g.Players[n]; p.IsComputer() && p.AIKind() != personAway {
			p.Password = computerPassword
		} else if persons++; persons > 1 {
			return false
		}
	}
	return persons == 1
}

func (g *game) makeAllEnemies() {
	for player := range g.Header.PlayerCount {
		for other := range g.Header.PlayerCount {
			if other != player {
				g.Players[player].Relations[other] = engine.RelationEnemy
			}
		}
	}
}

// raceOf makes a player of a race of the program.
func raceOf(r *gamedata.Race) (p engine.Player) {
	binary.Decode(r.Raw[:], binary.LittleEndian, &p) // the sizes are the same
	return p
}

// StandardRace is one of the seven races that a person can choose; the last one is made up when the game is made.
func StandardRace(n int, data *gamedata.Data) engine.Player { return raceOf(&data.Races.Standard[n]) }

// ComputerRace is the race of a computer player of a kind, 0 to 5, and a level, 0 to 3, with its status.
func ComputerRace(kind, level int, data *gamedata.Data) engine.Player {
	p := raceOf(&data.Races.Computer[kind][level])
	p.StatusFlags = p.StatusFlags&^(engine.PlayerAIKindMask|engine.PlayerAILevelMask) |
		engine.PlayerStatusComputer | uint8(kind)<<engine.PlayerAIKindShift | uint8(level)<<engine.PlayerAILevelShift
	return p
}

// RaceCounts says whether the points of a race can be counted; a damaged race file can hold anything. The original
// divides by zero for the last two cases: PlanetValue on a planet at the ideal that is also the upper limit, and the
// resources of a planet.
func RaceCounts(p *engine.Player) bool {
	for _, cost := range p.Attrs[engine.RaceAttrResearchCosts:][:engine.TechFields] {
		if cost < 0 || cost > 2 {
			return false
		}
	}
	for axis, high := range p.EnvHigh {
		if high >= 0 && p.EnvCenter[axis] == high && p.EnvLow[axis] <= high {
			return false
		}
	}
	return p.PrimaryTrait() >= 0 && p.PrimaryTrait() <= engine.TraitJackOfAllTrades &&
		p.Attrs[engine.RaceAttrColonistsPerResource] != 0
}

var errHomeWorlds = errors.New("newgame: no places for the home worlds")
