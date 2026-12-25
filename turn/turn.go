package turn

import (
	"errors"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// year is the state of a turn that is made: the game, and what the original keeps in globals for the time of
// the turn. The methods named after functions of the original are its steps.
type year struct {
	*engine.Game
	tables *files.Tables
	opt    Options

	messages     []Message
	messageBytes int
	comments     []files.Comment // of players to others
	battles      []files.Battle
	scrap        []uint16 // resources from ships that were scrapped, by planet id
	gameOver     bool
	unrated      bool // a new game: the designs do not have their ratings yet
}

const planetWasOwned = 32 // of Planet.Flags: it had an owner when this pass over the orders began

// Result is what Generate makes besides the changed game.
type Result struct {
	Messages []Message
	Battles  []files.Battle
	GameOver bool       // somebody has won
	Rejected []Rejected // with Options.StrictOrders: the orders that were dropped
	Host     []byte     // the new host file
	Turns    [][]byte   // the new turn files by player
	Universe []byte     // FirstFiles: the universe file
}

var errPlayers = errors.New("turn: more orders than players")

// Generate makes the next year of g, which files.ReadHost gave. orders has the orders file of each player, or
// nil. The random generator is that of g; the caller seeds it.
func Generate(g *engine.Game, t *files.Tables, orders []*files.Orders, opt Options) (*Result, error) {
	if len(orders) > int(g.Header.PlayerCount) {
		return nil, errPlayers
	}
	y := newYear(g, t, opt)
	var rejected []Rejected
	for player, o := range orders {
		if o == nil {
			continue
		}
		bad := y.applyOrders(uint16(player), o.Log)
		if len(bad) != 0 && !opt.StrictOrders {
			return nil, bad[0]
		}
		rejected = append(rejected, bad...)
		y.comments = append(y.comments, o.Comments...)
	}
	y.repairFirstSlots()
	followers := y.markFollowers()
	y.retargetAllWaypoints()
	y.trace("retarget_all_waypoints")
	if followers {
		y.resolveFollowers()
	}
	y.runPhases()
	y.updateScores()
	for player := range y.Header.PlayerCount {
		y.rateDesigns(player)
	}
	r := y.writeFiles(orders)
	r.Messages, r.Battles, r.GameOver, r.Rejected = y.messages, y.battles, y.gameOver, rejected
	return r, nil
}

func newYear(g *engine.Game, t *files.Tables, opt Options) *year {
	g.Landings, g.ForeignTransfers = nil, nil
	return &year{Game: g, tables: t, opt: opt, scrap: make([]uint16, g.Header.PlanetCount)}
}

// runPhases is the year between the orders and the scores: the 21 steps in the order of the original. Step 17,
// a penalty for false serial numbers, is left out; step 20 only makes a folder.
func (y *year) runPhases() {
	step := func(name string, do func()) {
		do()
		y.trace(name)
	}
	step("run_fleet_order_phases", func() { y.runFleetOrderPhases(false) }) // 1
	for player := range y.Header.PlayerCount {                              // 2
		y.repairRace(player)
	}
	step("hide_minefields", y.hideMinefields)                              // 3
	step("move_map_objects", func() { y.moveMapObjects(false) })           // 4
	step("move_fleets", y.moveFleets)                                      // 5
	y.flagHomePlanets()                                                    // 6
	step("wear_down_map_objects", y.wearDownMapObjects)                    // 7
	step("grow_colonists_in_fleets", y.growColonistsInFleets)              // 8
	step("run_planet_production", y.runPlanetProduction)                   // 9
	step("move_map_objects", func() { y.moveMapObjects(true) })            // 10
	step("regenerate_fleet_fuel", y.regenerateFleetFuel)                   // 11
	step("run_fleet_order_phases", func() { y.runFleetOrderPhases(true) }) // 12
	step("sweep_mines", y.sweepMines)                                      // 13
	step("repair_ships_and_starbases", y.repairShipsAndStarbases)          // 14
	step("terraform_for_claim_adjusters", y.terraformForClaimAdjusters)    // 15
	step("terraform_from_orbit", y.terraformFromOrbit)                     // 16
	step("retarget_all_waypoints", y.retargetAllWaypoints)                 // 18
	step("update_estimates", y.updateEstimates)                            // 19
	y.Header.Turn++                                                        // 21
}

// runFleetOrderPhases carries out the orders at the waypoints, before or after the fleets move.
func (y *year) runFleetOrderPhases(after bool) {
	for n := range y.Planets {
		p := &y.Planets[n]
		p.Flags &^= planetWasOwned
		if p.Owner != engine.None {
			p.Flags |= planetWasOwned
		}
	}
	unload, load := 1, 2
	if after {
		y.battles = fightAllBattles(y.Game, (y.Header.Turn&15)<<8|1, y.send)
		y.meetMysteryTraders()
		for n := range y.Planets {
			y.Planets[n].Turn = 0
		}
		unload, load = 3, 4
	}
	y.executeWaypointOrders(unload)
	y.resolveLandings()
	y.doResearch(false)
	y.executeWaypointOrders(load)
	if !after {
		y.deliverGifts()
	}
}

// repairFirstSlots: the first slot of a ship design must hold an engine.
func (y *year) repairFirstSlots() {
	for player := range y.Header.PlayerCount {
		for n := range y.ShipDesigns[player] {
			d := &y.ShipDesigns[player][n]
			if s := &d.Slots[0]; !d.IsFree() && s.Category != engine.PartsEngines {
				s.Category, s.Item, s.Count = engine.PartsEngines, 1, max(s.Count, 1)
			}
		}
	}
}

// repairRace brings the race of a player back inside the rules.
func (y *year) repairRace(player uint16) {
	const raceChanged = 279
	if engine.RepairRace(&y.Players[player], y.Data) {
		y.send(player, raceChanged, aboutNothing)
	}
}

func (y *year) flagHomePlanets() {
	for n := range y.Planets {
		y.Planets[n].Flags &^= engine.PlanetHomeWorld
	}
	for player := range y.Header.PlayerCount {
		y.Planets[y.Players[player].HomePlanetID].Flags |= engine.PlanetHomeWorld
	}
}
