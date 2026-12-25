package ai

import (
	"os"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// gameData reads the tables of the original, or skips the test.
func gameData(t *testing.T) *gamedata.Data {
	t.Helper()
	program := os.Getenv("STARS_EXE")
	if program == "" {
		t.Skip("STARS_EXE is not set")
	}
	exe, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	data, err := gamedata.Load(exe)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// world is player 0, a computer player of a kind at the highest level, on planet 0 of six in a row 50 light years
// apart. Player 1 has planet 5. All races live anywhere. The tables hold only zeros.
func world(kind uint8) *commander {
	const homePlanet, others, planets = 0, 5, 6
	data := &gamedata.Data{}
	data.Hulls.Ships, data.Hulls.Starbases = make([]gamedata.Hull, 32), make([]gamedata.Hull, 5)
	data.Parts[gamedata.PartEngines] = make([]gamedata.Part, 16)
	g := &engine.Game{Data: data, Random: engine.Random{A: 12345, B: 67890}}
	g.Header.PlayerCount, g.Header.PlanetCount, g.Header.Turn = 2, planets, 50
	for n := range uint16(planets) {
		g.Planets = append(g.Planets, engine.Planet{ID: n, Owner: none, Turn: 50, Installations2: engine.PlanetNoScanner << 12})
		g.Positions = append(g.Positions, engine.Point{X: 1000 + 50*n, Y: 1000})
	}
	immune := [3]int8{-1, -1, -1}
	for n := range uint16(2) {
		p := &g.Players[n]
		p.EnvCenter, p.EnvLow, p.EnvHigh = immune, immune, immune
		p.Attrs = [engine.RaceAttrs]int8{10, 10, 10, 10, 10, 5, 10}
		p.GrowthRate, p.ResearchPercent = 15, 15
		p.StatusFlags = engine.PlayerStatusComputer | 3<<engine.PlayerAILevelShift
		for slot := range g.ShipDesigns[n] {
			g.ShipDesigns[n][slot].Flags = engine.DesignFree
		}
		for slot := range g.StarbaseDesigns[n] {
			g.StarbaseDesigns[n][slot].Flags = engine.DesignFree
		}
	}
	g.Players[0].StatusFlags |= kind << engine.PlayerAIKindShift
	g.Players[1].HomePlanetID = others
	for n, at := range []int{homePlanet, others} {
		g.Planets[at].Owner = uint16(n)
		g.Planets[at].SurfaceCargo = [4]uint32{1000, 1000, 1000, 2000}
		g.Planets[at].SetMines(100)
		g.Planets[at].SetFactories(100)
	}
	c := &commander{Game: g, Session: new(Session), info: make([]planetInfo, planets), memory: make([]byte, memorySize)}
	c.fleet.ID, c.cursor.ID = none, none
	c.own = []*engine.Planet{&g.Planets[homePlanet]}
	return c
}

// rich is world with the tables of the original, all technology and a starbase at home.
func rich(t *testing.T, kind uint8) *commander {
	c := world(kind)
	c.Data = gameData(t)
	c.player().TechLevels = [engine.TechFields]int8{20, 20, 20, 20, 20, 20}
	c.updateStarbaseDesigns()
	c.Planets[0].Flags |= engine.PlanetHasStarbase
	c.Planets[0].StarbaseLow = 2
	c.orders = nil
	return c
}

// addDesign puts a design with one full slot into the table.
func (c *commander) addDesign(player, slot int, hull uint16, category uint16, rating uint32) *engine.ShipDesign {
	d := &c.ShipDesigns[player][slot]
	*d = engine.ShipDesign{Hull: hull, SlotCount: 1, Rating: rating, Strength: 100, Version: engine.CurrentRecordVersion}
	d.Slots[0] = engine.DesignSlot{Category: category, Count: 1}
	return d
}

// addFleet adds a fleet at a planet; the table stays sorted when the numbers go up.
func (c *commander) addFleet(player, number uint16, planet uint16, ships ...uint16) *engine.Fleet {
	at := c.Positions[planet]
	f := &engine.Fleet{ID: engine.FleetID(player, number), Owner: player, Version: engine.CurrentRecordVersion, PlanetID: planet, X: at.X, Y: at.Y}
	copy(f.ShipCount[:], ships)
	f.Waypoints = []engine.Waypoint{{X: at.X, Y: at.Y, TargetID: planet, Flags: engine.WaypointPlanet}}
	c.Fleets = append(c.Fleets, f)
	c.Players[player].AddFleets(1)
	return f
}

type gamedataGoal = gamedata.ResearchGoal
