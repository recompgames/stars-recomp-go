package host

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// randomOrders writes orders of all kinds that are nearly possible in the game of player 0.
type randomOrders struct {
	*year
	*rand.Rand
	fleets, planets []uint16
}

func (r *randomOrders) pick(all []uint16) uint16 { return all[r.IntN(len(all))] }

func (r *randomOrders) command() files.Command {
	fleet, small := r.pick(r.fleets), uint16(r.IntN(12))
	switch r.IntN(20) {
	case 0, 1:
		c := files.CargoOrder{FromKind: engine.ObjectFleet, From: fleet, ToKind: engine.ObjectFleet, To: r.pick(r.fleets)}
		switch r.IntN(4) {
		case 0:
			c.ToKind, c.To = engine.ObjectPlanet, r.pick(r.planets)
		case 1:
			c.ToKind, c.To = engine.ObjectSpace, 0
		case 2:
			if len(r.MapObjects) > 0 {
				c.ToKind, c.To = engine.ObjectMapObject, r.MapObjects[r.IntN(len(r.MapObjects))].IDKind
			}
		}
		for n := range c.Amounts {
			c.Amounts[n] = r.Int32N(2000) - 1000
		}
		return c
	case 2:
		return files.DeleteWaypointOrder{Fleet: fleet, Number: small % 3, Two: r.IntN(3) == 0}
	case 3, 4, 5:
		w := engine.Waypoint{Flags: uint16(r.Uint32()), TargetID: uint16(r.IntN(len(r.Positions)))}
		for n := range w.Orders {
			w.Orders[n] = uint16(r.Uint32())
		}
		at := r.Positions[w.TargetID]
		w.X, w.Y = at.X+uint16(r.IntN(2)), at.Y
		if w.TargetKind() == engine.WaypointFleet {
			w.TargetID = r.pick(r.fleets)
		}
		return files.WaypointOrder{Add: r.IntN(2) == 0, Fleet: fleet, Number: small % 3, Waypoint: w}
	case 6:
		return files.WaypointTaskOrder{Fleet: fleet, Waypoint: small % 3, Task: small}
	case 7, 8:
		c := files.MoveShipsOrder{From: fleet, To: r.pick(r.fleets), FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet}
		for n := range c.Counts {
			c.Counts[n] = int16(r.IntN(5) - 3)
		}
		return c
	case 9:
		return files.SplitFleetOrder{Fleet: fleet}
	case 10:
		return files.MergeFleetsOrder{Fleets: []uint16{fleet, r.pick(r.fleets), r.pick(r.fleets)}}
	case 11:
		n := r.IntN(engine.ShipDesignsPerPlayer)
		return files.DesignOrder{Number: uint8(n), Delete: r.IntN(2) == 0, Design: r.ShipDesigns[0][n]}
	case 12:
		n := r.IntN(engine.StarbaseDesignsPerPlayer)
		return files.DesignOrder{Number: uint8(engine.StarbaseDesignBase + n), Delete: r.IntN(2) == 0, Design: r.StarbaseDesigns[0][n]}
	case 13:
		var queue []engine.ProdItem
		for range r.IntN(5) {
			queue = append(queue, engine.ProdItem(r.Uint32()))
		}
		return files.ProductionOrder{Planet: r.pick(r.planets), Queue: queue}
	case 14:
		return files.BattlePlanOrder{Plan: r.BattlePlans[0][r.IntN(len(r.BattlePlans[0]))]}
	case 15:
		return files.PlanetSettingsOrder{Planet: r.pick(r.planets), Settings: r.Uint32()}
	case 16:
		return files.RelationsOrder{Relations: []uint8{0, 1, 2, 0, 1, 2}}
	case 17:
		return files.FleetPlanOrder{Fleet: fleet, Plan: small}
	case 18:
		return files.FleetNameOrder{Fleet: fleet, Kind: engine.ObjectFleet, Name: "A name"}
	}
	return files.ZipProductionOrder{Data: []byte{uint8(r.Uint32()), uint8(r.IntN(16)), uint8(r.Uint32()), uint8(r.Uint32())}}
}

// TestHostileOrders: whatever is in the log of a file that was accepted, the turn is made and leaves a game that
// can be read. The orders come from outside in a network game.
func TestHostileOrders(t *testing.T) {
	tables := testTables(t)
	for _, folder := range [][]string{{"ai_all", "year_50"}, {"trait_ar", "year_30"}, {"trait_he", "year_10"}} {
		t.Run(folder[0], func(t *testing.T) {
			t.Parallel()
			start := golden(t, folder...)
			change(t, start, tables, func(g *engine.Game, _ *files.FileExtras) { g.Players[0].StatusFlags &^= engine.PlayerStatusComputer })
			delete(start.files, "GOLD.X1")
			y, err := open(t, start, tables).load()
			if err != nil {
				t.Fatal(err)
			}
			r := &randomOrders{year: y, Rand: rand.New(rand.NewPCG(1, 2))}
			for _, f := range y.Fleets {
				if f.Owner == 0 {
					r.fleets = append(r.fleets, f.ID)
				}
			}
			for n := range y.Planets {
				if y.Planets[n].Owner == 0 {
					r.planets = append(r.planets, y.Planets[n].ID)
				}
			}
			const tries = 300
			accepted, dropped, carriedOut := 0, 0, 0
			for try := range tries {
				g := open(t, start.copy(), tables)
				g.StrictOrders = true
				var log []files.Order
				for range 1 + r.IntN(12) {
					o := r.command().Encode()
					o.Data = slices.Clone(o.Data)
					for range (try % 2) * r.IntN(3) {
						if len(o.Data) > 0 {
							o.Data[r.IntN(len(o.Data))] = uint8(r.Uint32())
						}
					}
					if _, err := o.Decode(tables); err == nil { // else the whole file would be refused
						log = append(log, o)
					}
				}
				if err := g.SubmitOrders(0, orders(t, g, 0, files.FlagTurnedIn, log...)); err != nil {
					continue
				}
				accepted++
				if err := g.Generate(testTime); err != nil {
					t.Fatalf("%v, orders %v", err, log)
				}
				dropped += len(g.Warnings)
				carriedOut += len(log) - len(g.Warnings)
				if err := g.Verify(); err != nil {
					t.Fatalf("%v, orders %v", err, log)
				}
			}
			if accepted < tries*9/10 || dropped < tries/10 || carriedOut < tries {
				t.Errorf("%d files accepted, %d orders dropped and %d carried out", accepted, dropped, carriedOut)
			}
		})
	}
}

// A turn that cannot be made ends with an error and not with the program, and the folder stays as it was.
func TestTurnThatPanics(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "trait_ar", "year_30")
	g := open(t, m, tables)
	y, err := g.load()
	if err != nil {
		t.Fatal(err)
	}
	var log []files.Order
	for slot := range engine.StarbaseDesignsPerPlayer { // people live in some of them
		log = append(log, files.DesignOrder{Number: uint8(engine.StarbaseDesignBase + slot), Delete: true}.Encode())
	}
	if !y.Players[0].LivesInStarbases() {
		t.Fatal("not the race of the test")
	}
	m.files["GOLD.X1"] = orders(t, g, 0, files.FlagTurnedIn, log...)
	before := m.copy()
	if err := g.Generate(testTime); message(t, err) != files.MsgBadOrders || !sameFiles(before, m) {
		t.Errorf("%v", err)
	}
	g.StrictOrders = true
	if err := g.Generate(testTime); err != nil || len(g.Warnings) == 0 {
		t.Errorf("%v, warnings %v", err, g.Warnings)
	}
}

// A fleet that arrives beside the planet it is bound for leaves a host file that no one can open. The turn is given up
// before anything is written.
func TestTurnThatCannotBeOpened(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "trait_he", "year_10")
	g := open(t, m, tables)
	y, err := g.load()
	if err != nil {
		t.Fatal(err)
	}
	var log []files.Order
	for _, f := range y.Fleets {
		if f.Owner == 0 && f.PlanetID != engine.None && len(log) < 30 {
			w := engine.Waypoint{X: f.X + 1, Y: f.Y, TargetID: f.PlanetID, Flags: engine.WaypointPlanet | 5<<engine.WaypointWarpShift}
			log = append(log, files.WaypointOrder{Add: true, Fleet: f.ID, Number: 1, Waypoint: w}.Encode())
		}
	}
	m.files["GOLD.X1"] = orders(t, g, 0, files.FlagTurnedIn, log...)
	before := m.copy()
	if err := g.Generate(testTime); message(t, err) != files.MsgBadOrders || !sameFiles(before, m) {
		t.Errorf("%d orders: %v", len(log), err)
	}
}
