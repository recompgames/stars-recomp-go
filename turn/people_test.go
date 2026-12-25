package turn

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// TestWritePeopleGame plays the people of the golden game "people" and writes their orders files and the host file
// that it starts from, for the original to make the turns of it (docs/GOLDEN_GAMES.md). The orders are drawn at
// random, always the same ones, from all that a person can order.
func TestWritePeopleGame(t *testing.T) {
	if os.Getenv("STARS_WRITE_PEOPLE") == "" {
		t.Skip("STARS_WRITE_PEOPLE is not set; set it to 1 to write the orders of the golden game people")
	}
	const years = 20
	root, _, tables := golden(t)
	game := filepath.Join(root, "people")
	now, err := readYear(yearFolder(game, 0), tables)
	if err != nil {
		t.Skipf("run make golden-games in the decomp first: %v", err)
	}
	states, err := readStates(game)
	if err != nil {
		t.Fatal(err)
	}
	g, x, err := files.ReadHost(now.host, now.universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	equipPeople(g)
	if err := g.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
	now.host = files.WriteHost(g, x, tables)
	write := func(name string, data []byte) {
		path := filepath.Join(game, "orders", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	write("GOLD.HST", now.host)

	random, given := states[0].random, map[uint8]int{}
	draw := rand.New(rand.NewPCG(26, 7))
	for year := range years {
		now.orders = nil
		for player := range now.universe.Header.PlayerCount {
			view, _, err := files.ReadHost(now.host, now.universe, tables)
			if err != nil {
				t.Fatal(err)
			}
			if !view.Players[player].IsComputer() { // a person who only takes gifts
				now.orders = append(now.orders, nil)
				continue
			}
			p := &person{y: newYear(view, tables, Options{}), draw: draw, player: uint16(player)}
			p.play()
			for _, order := range p.log {
				given[order.Kind]++
			}
			h := files.NewHeader(files.KindOrders, view.Header.GameID, view.Header.Turn, int(player), uint16(year+1), view.Header.Flags81>>1&7, files.FlagTurnedIn)
			file := files.WriteOrders(&files.Orders{Header: h, Log: p.log}, tables.Seeds)
			write(fmt.Sprintf("year_%d/GOLD.X%d", year, player+1), file)
			now.orders = append(now.orders, file)
		}
		g, x, err := files.ReadHost(now.host, now.universe, tables)
		if err != nil {
			t.Fatal(err)
		}
		g.Random = random
		orders, err := now.readOrders(g, tables)
		if err != nil {
			t.Fatal(err)
		}
		r, err := Generate(g, tables, orders, Options{OldTurns: now.turns, HostPassword: x.Password})
		if err != nil {
			t.Fatal(err)
		}
		now.host, now.turns, random = r.Host, r.Turns, g.Random
	}
	t.Logf("orders by kind: %v", given)
}

// The ship designs that everybody has at the start, and the first starbase design.
const (
	mineLayer = 8 + iota
	warship
	hauler
	jumper
	colonizer
	robotMiner
	gateBase = 5
	intoFile = 1 // in the flags of planets, fleets and designs: the host file has the record
)

// equipPeople gives all players all technologies, planets, starbases with stargates and fleets of many kinds.
func equipPeople(g *engine.Game) {
	for n := range g.Header.PlayerCount {
		player := uint16(n)
		p := &g.Players[player]
		for field := range p.TechLevels {
			p.TechLevels[field] = 26
		}
		for slot, hull := range map[int]uint16{mineLayer: 28, warship: 8, hauler: 3, jumper: 29, colonizer: 15, robotMiner: 24} {
			g.ShipDesigns[player][slot] = personalDesign(g, player, hull, slot)
			g.ShipDesigns[player][slot].Flags |= intoFile
			p.DesignCount++
		}
		g.StarbaseDesigns[player][gateBase] = personalDesign(g, player, engine.FirstStarbaseHull+3, engine.StarbaseDesignBase+gateBase)
		g.StarbaseDesigns[player][gateBase].Flags |= intoFile
		p.AddStarbaseDesigns(1)
		for other := range p.Relations {
			p.Relations[other] = engine.RelationFriend
		}
	}
	next := uint16(0)
	for n := range g.Planets {
		planet := &g.Planets[n]
		if planet.Owner == engine.None {
			if next++; next%4 == 3 {
				continue
			}
			planet.Owner = next % 4
			home := g.PlanetByID(g.Players[planet.Owner].HomePlanetID)
			planet.Installations, planet.Installations2 = home.Installations, home.Installations2
			g.Players[planet.Owner].PlanetCount++
		}
		owner := &g.Players[planet.Owner]
		for axis, center := range owner.EnvCenter {
			if center >= 0 {
				planet.EnvCurrent[axis], planet.EnvOriginal[axis] = uint8(center), uint8(center)
			}
		}
		planet.SurfaceCargo = [4]uint32{20000, 20000, 20000, 5000}
		planet.SetMines(400)
		planet.SetFactories(400)
		if planet.HasStarbase() {
			g.StarbaseDesigns[planet.Owner][planet.StarbaseSlot()].TotalRemaining--
		}
		planet.Flags |= engine.PlanetHasStarbase | intoFile
		planet.StarbaseLow = gateBase
		base := &g.StarbaseDesigns[planet.Owner][gateBase]
		base.TotalBuilt++
		base.TotalRemaining++
		for slot := mineLayer; slot <= robotMiner; slot++ {
			f := g.CreateFleet(planet.Owner, planet.ID)
			f.ShipCount[slot] = 4
			f.Flags |= intoFile
			f.Fuel = uint32(g.FleetFuelCapacity(f))
			g.ShipDesigns[planet.Owner][slot].TotalBuilt += 4
			g.ShipDesigns[planet.Owner][slot].TotalRemaining += 4
		}
	}
}

// personalDesign fills the slots of a hull with the best parts that the player can build.
func personalDesign(g *engine.Game, player, hull uint16, number int) engine.ShipDesign {
	d := theDesign(number, hull)
	d.Name.Set(fmt.Sprintf("Design %d", number))
	slots := g.Data.Hulls.Starbases
	if hull < engine.FirstStarbaseHull {
		slots = g.Data.Hulls.Ships
	} else {
		hull -= engine.FirstStarbaseHull
	}
	prefer := []struct {
		category uint16
		item     uint8
	}{
		{engine.PartsEngines, 9}, {engine.PartsOrbital, 6}, {engine.PartsOrbital, 3}, {engine.PartsMineLayers, 5}, {engine.PartsMineLayers, 2},
		{engine.PartsRobots, 5}, {engine.PartsRobots, 4}, {engine.PartsTorpedoes, 7}, {engine.PartsBeams, 17}, {engine.PartsShields, 8}, {engine.PartsArmor, 8},
		{engine.PartsMechanical, 3}, {engine.PartsElectrical, 6}, {engine.PartsScanners, 9},
	}
	if number == jumper {
		prefer[11].item = 9 // the jump gate
	}
	if number == colonizer {
		prefer[11].item = 0 // the colonization module
	}
	for n, slot := range slots[hull].Slots {
		for _, part := range prefer {
			if slot.Categories&part.category != 0 && g.ItemUsable(part.category, part.item, player) == 1 {
				count := slot.Max
				if number >= engine.StarbaseDesignBase {
					count = min(count, 2)
				}
				d.Slots[n] = engine.DesignSlot{Category: part.category, Item: part.item, Count: count}
				break
			}
		}
	}
	d.SlotCount, d.Picture = uint8(len(slots[hull].Slots)), slots[hull].Picture
	g.RecomputeDesignStats(&d, player)
	return d
}

// person gives the orders of one player for one year. Each order is carried out in the person's own copy of the game.
type person struct {
	y      *year
	draw   *rand.Rand
	player uint16
	log    []files.Order
}

func (p *person) give(c files.Command) bool {
	order := c.Encode()
	if r := p.y.applyOrders(p.player, []files.Order{order}); len(r) > 0 {
		return false
	}
	p.log = append(p.log, order)
	return true
}

func (p *person) other() uint16 {
	return (p.player + 1 + uint16(p.draw.IntN(int(p.y.Header.PlayerCount)-1))) % uint16(p.y.Header.PlayerCount)
}

func (p *person) play() {
	g, me := p.y.Game, &p.y.Players[p.player]
	turn := int(g.Header.Turn)
	if turn%5 == 0 {
		relations := make([]uint8, g.Header.PlayerCount)
		for n := range relations {
			relations[n] = uint8(p.draw.IntN(3))
		}
		if turn == 0 { // friends let each other through their stargates and take gifts
			for n := range relations {
				relations[n] = engine.RelationFriend
			}
		}
		p.give(files.RelationsOrder{Relations: relations})
		p.give(files.ResearchOrder{Percent: uint8(p.draw.IntN(101)), Fields: uint8(p.draw.IntN(6) | p.draw.IntN(6)<<4)})
	}
	if turn == 3 {
		d := personalDesign(g, p.player, 7, 14)
		p.give(files.DesignOrder{Player: uint8(p.player), Number: 14, Design: d})
	}
	if turn == 12 {
		p.give(files.DesignOrder{Player: uint8(p.player), Number: jumper, Delete: true})
	}
	for _, m := range g.MapObjects {
		if m.Kind() == engine.KindMinefield && m.Owner() == p.player && p.draw.IntN(2) == 0 {
			p.give(files.DetonateOrder{Object: m.IDKind, Value: uint16(p.draw.IntN(2))})
		}
	}
	for n := range g.Planets {
		if planet := &g.Planets[n]; planet.Owner == p.player && p.draw.IntN(2) == 0 {
			p.orderPlanet(planet)
		}
	}
	var own []uint16
	for _, f := range g.Fleets {
		if f.Owner == p.player {
			own = append(own, f.ID)
		}
	}
	for _, id := range own {
		if f := g.FleetByID(id); f != nil && (len(f.Waypoints) == 1 || p.draw.IntN(4) == 0) {
			p.orderFleet(f, me)
		}
	}
}

func (p *person) anyPlanet() (id uint16, at engine.Point) {
	id = uint16(p.draw.IntN(len(p.y.Positions)))
	return id, p.y.Positions[id]
}

func (p *person) orderPlanet(planet *engine.Planet) {
	switch p.draw.IntN(3) {
	case 0:
		var queue []engine.ProdItem
		for range 1 + p.draw.IntN(4) {
			if p.draw.IntN(2) == 0 {
				slot := uint16(mineLayer + p.draw.IntN(6))
				if !p.y.ShipDesigns[p.player][slot].IsFree() {
					queue = append(queue, engine.PackProdItem(slot, uint16(1+p.draw.IntN(3)), engine.ProdClassShip))
				}
				continue
			}
			items := []uint16{engine.ProdMine, engine.ProdPacketIronium, engine.ProdPacketMixed, engine.ProdAutoMines, engine.ProdAutoDefenses, engine.ProdAutoPackets}
			queue = append(queue, engine.PackProdItem(items[p.draw.IntN(len(items))], uint16(1+p.draw.IntN(9)), engine.ProdClassPlanet))
		}
		p.give(files.ProductionOrder{Planet: planet.ID, Queue: queue})
	default:
		target, _ := p.anyPlanet()
		route, _ := p.anyPlanet()
		if driver := engine.PackDriverTarget(target, uint16(5+p.draw.IntN(9))); target != planet.ID {
			p.give(files.PlanetSettingsOrder{Planet: planet.ID, Settings: p.draw.Uint32N(2) | uint32(driver)<<1 | uint32(route+1)<<15})
		}
	}
}

func (p *person) task(f *engine.Fleet, w *engine.Waypoint) {
	w.Orders = [5]uint16{}
	w.SetTask(uint16(p.draw.IntN(10)))
	if f.ShipCount[mineLayer] > 0 && p.draw.IntN(3) > 0 {
		w.SetTask(engine.TaskLayMines)
	}
	switch w.Task() {
	case engine.TaskTransport:
		for kind := range w.Orders {
			w.Orders[kind] = uint16(p.draw.IntN(10))<<engine.OrderActionShift | uint16(p.draw.IntN(500))
		}
	case engine.TaskLayMines:
		w.Orders[0] = uint16(p.draw.IntN(6))
	case engine.TaskPatrol:
		w.SetPatrolWarp(uint16(p.draw.IntN(11)))
		w.SetPatrolRange(uint16(p.draw.IntN(12)))
	case engine.TaskTransfer:
		w.Orders[0] = uint16(p.draw.IntN(int(p.y.Header.PlayerCount) - 1))
	case engine.TaskScrap:
		if p.draw.IntN(4) > 0 {
			w.SetTask(engine.TaskNone)
		}
	}
}

func (p *person) orderFleet(f *engine.Fleet, me *engine.Player) {
	g := p.y.Game
	number := uint16(len(f.Waypoints))
	switch action := p.draw.IntN(12); action {
	case 0, 1, 2, 3: // to a planet, through the stargate when there is one
		w := engine.Waypoint{Flags: engine.WaypointPlanet | engine.WaypointNotDone}
		var at engine.Point
		w.TargetID, at = p.anyPlanet()
		w.X, w.Y = at.X, at.Y
		w.SetWarp(uint16(4 + p.draw.IntN(6)))
		from, to := g.PlanetByID(f.PlanetID), g.PlanetByID(w.TargetID)
		if from != nil && from.HasStarbase() && to != nil && to.HasStarbase() && p.draw.IntN(4) > 0 {
			w.SetWarp(11)
		}
		if w.TargetID != f.PlanetID {
			p.task(f, &w)
			p.give(files.WaypointOrder{Add: true, Fleet: f.ID, Number: number, Waypoint: w})
		}
	case 4: // after a fleet, to merge or to meet it
		if to := g.Fleets[p.draw.IntN(len(g.Fleets))]; to != f {
			w := engine.Waypoint{X: to.X, Y: to.Y, TargetID: to.ID, Flags: engine.WaypointFleet | engine.WaypointNotDone}
			w.SetWarp(uint16(5 + p.draw.IntN(5)))
			p.task(f, &w)
			if to.Owner == p.player && p.draw.IntN(2) == 0 {
				w.SetTask(engine.TaskMerge)
			}
			p.give(files.WaypointOrder{Add: true, Fleet: f.ID, Number: number, Waypoint: w})
		}
	case 5: // into space or to a map object
		w := engine.Waypoint{X: f.X + uint16(p.draw.IntN(60)), Y: f.Y + uint16(p.draw.IntN(60)), TargetID: engine.None, Flags: engine.WaypointSpace | engine.WaypointNotDone}
		if len(g.MapObjects) > 0 && p.draw.IntN(2) == 0 {
			m := g.MapObjects[p.draw.IntN(len(g.MapObjects))]
			w.X, w.Y, w.TargetID, w.Flags = m.X, m.Y, m.IDKind, engine.WaypointMapObject|engine.WaypointNotDone
		}
		w.SetWarp(uint16(4 + p.draw.IntN(6)))
		p.task(f, &w)
		p.give(files.WaypointOrder{Add: true, Fleet: f.ID, Number: number, Waypoint: w})
	case 6, 7: // a task where it is
		w := f.Waypoints[0]
		p.task(f, &w)
		p.give(files.WaypointOrder{Fleet: f.ID, Number: 0, Waypoint: w})
	case 8: // some ships go into a fleet of their own, and part of the cargo with them
		before := map[uint16]bool{}
		for _, other := range g.Fleets {
			before[other.ID] = true
		}
		if !p.give(files.SplitFleetOrder{Fleet: f.ID}) {
			return
		}
		for _, made := range g.Fleets {
			if !before[made.ID] {
				p.moveShips(f, made)
				break
			}
		}
	case 9: // ships change over to another fleet here, or all come together
		for _, other := range g.Fleets {
			if other != f && other.Owner == p.player && other.X == f.X && other.Y == f.Y {
				if p.draw.IntN(2) == 0 {
					p.moveShips(f, other)
				} else {
					p.give(files.MergeFleetsOrder{Fleets: []uint16{f.ID, other.ID}})
				}
				return
			}
		}
	case 10: // cargo from or to the planet, also of somebody else
		if f.PlanetID != engine.None {
			c := files.CargoOrder{From: f.ID, To: f.PlanetID, FromKind: engine.ObjectFleet, ToKind: engine.ObjectPlanet}
			room := g.FleetCargoCapacity(f)
			for _, amount := range f.Cargo {
				room -= int32(amount)
			}
			if kind := p.draw.IntN(4); f.Cargo[kind] > 0 {
				c.Amounts[kind] = -int32(f.Cargo[kind])
			} else if planet := g.PlanetByID(f.PlanetID); planet != nil && planet.Owner == p.player && room > 0 {
				c.Amounts[kind] = min(int32(planet.SurfaceCargo[kind])/2, room, int32(1+p.draw.IntN(1000)))
			}
			if c.Amounts != ([5]int32{}) {
				p.give(c)
			}
		}
	default: // settings
		p.give(files.RepeatOrder{Fleet: f.ID, Value: uint16(p.draw.IntN(2))})
		p.give(files.FleetPlanOrder{Fleet: f.ID, Plan: uint16(p.draw.IntN(len(g.BattlePlans[p.player])))})
		p.give(files.FleetNameOrder{Fleet: f.ID, Kind: engine.ObjectFleet, Name: fmt.Sprintf("Fleet %d", p.draw.IntN(100))})
		if number > 1 {
			p.give(files.DeleteWaypointOrder{Fleet: f.ID, Number: 1})
		}
	}
}

// moveShips moves some ships, never all of a fleet.
func (p *person) moveShips(from, to *engine.Fleet) {
	c := files.MoveShipsOrder{From: from.ID, To: to.ID, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet}
	all, some := 0, 0
	for slot, count := range from.ShipCount {
		move := p.draw.IntN(int(count) + 1)
		c.Counts[slot] = -int16(move)
		all, some = all+int(count), some+move
	}
	if some == all { // keep one
		for slot := range c.Counts {
			if c.Counts[slot] < 0 {
				c.Counts[slot]++
				some--
				break
			}
		}
	}
	if some > 0 {
		p.give(c)
	}
}
