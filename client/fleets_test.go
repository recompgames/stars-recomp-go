package client

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const colonyShip = 2 // the Santa Maria of the tutorial, at the home world

// replay opens the turn again with the orders of a client, as the host and the next start of the program do.
func replay(t *testing.T, c *Client) *Client {
	t.Helper()
	folder := filepath.Join(decomp(t), "tests", "golden", "turn_1")
	history, _ := os.ReadFile(filepath.Join(folder, "GOLD.H1"))
	again, message, err := Open(Files{
		Universe: read(t, filepath.Join(folder, "GOLD.XY")), Turn: read(t, filepath.Join(folder, "GOLD.M1")), History: history,
		Orders: c.Save(ownZip(c), false, 1),
	}, gameTables(t))
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	return again
}

// TestReplayDialogs: what the window does to the player's copy is what the orders say.
func TestReplayDialogs(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	p := c.EditProduction(c.ID)
	p.Add(planetItem(engine.ProdFactory, 0), 10)
	p.Accept()
	c.Command(engine.ObjectFleet, colonyShip)
	load := c.OpenJettison()
	load.Move(0, engine.CargoColonists, 1000)
	load.Accept()
	c.SetTask(engine.TaskColonize)
	split := c.OpenSplit(teamster)
	split.MoveShips(1, 3, 1)
	split.Accept()
	c.Command(engine.ObjectFleet, colonyShip)
	fuel := c.OpenTransferWith(Thing{NearFleets, 5})
	fuel.Move(1, engine.CargoFuel, 50)
	fuel.Accept()
	c.SetRepeat(true)
	if err := c.Rename("Mayflower"); err != nil {
		t.Fatal(err)
	}
	if err := c.Merge([]uint16{5, colonyShip}); err != nil {
		t.Fatal(err)
	}
	if err := c.SplitAll(); err != nil {
		t.Fatal(err)
	}
	again := replay(t, c)
	if len(again.Game.Fleets) != len(c.Game.Fleets) {
		t.Fatal("fleets", len(again.Game.Fleets), len(c.Game.Fleets))
	}
	for n, f := range c.Game.Fleets {
		if got := again.Game.Fleets[n]; !reflect.DeepEqual(got, f) {
			t.Errorf("fleet %d\n%+v\n%+v", f.ID, *got, *f)
		}
	}
	if home := c.Me().HomePlanetID; !reflect.DeepEqual(again.Game.PlanetByID(home), c.Game.PlanetByID(home)) {
		t.Errorf("the home world is different")
	}
}

func TestTaskParameters(t *testing.T) {
	c, _ := freighter(t)
	w := c.waypoint()
	names := c.TaskNames()
	if len(names) != 10 || names[engine.TaskColonize] != "Colonize" || names[engine.TaskTransfer] != "Transfer Fleet" {
		t.Error("tasks", names)
	}
	if lines, _ := c.TaskOptions(); lines != nil {
		t.Error("no task has options", lines)
	}
	options := func(task uint16, count, chosen int, last string) {
		t.Helper()
		c.SetTask(task)
		lines, got := c.TaskOptions()
		if len(lines) != count || got != chosen || lines[count-1] != last {
			t.Errorf("task %d: %q, line %d", task, lines, got)
		}
	}
	options(engine.TaskPatrol, 12, 0, " any enemy")
	c.SetTaskOption(11)
	c.SetPatrolWarp(7)
	if w.PatrolRange() != 11 || w.PatrolWarp() != 7 {
		t.Error("patrol", w.Orders)
	}
	options(engine.TaskLayMines, 6, 5, "iindefinitely")
	lines, _ := c.TaskOptions()
	same(t, "one year", lines[0], " for 1 year ")
	same(t, "two years", lines[1], " for 2 years")
	c.SetTaskOption(2)
	if w.Orders != [5]uint16{2, 2} { // the original writes the line twice
		t.Error("mines", w.Orders)
	}
	other := c.PlayerName(1, NameForm{Start: true, Plural: true, Article: true})
	options(engine.TaskTransfer, int(c.Game.Header.PlayerCount)-1, 0, other)
	c.SetTaskOption(0)
	log := len(c.Log())
	c.SetTask(engine.TaskTransfer) // it is that already
	if len(c.Log()) != log || log != 1 {
		t.Error("orders of one waypoint are not one record:", log)
	}
	c.SetWarp(4)
	same(t, "warp", c.Game.FleetByID(teamster).Waypoints[0].Warp(), 4)
	c.SetBattlePlan(1)
	same(t, "battle plan", c.Game.FleetByID(teamster).BattlePlan, 1)
}

func TestTransportOrders(t *testing.T) {
	c, _ := freighter(t)
	c.SetTask(engine.TaskTransport)
	w := c.waypoint()
	if c.CargoLines() != 5 || CargoOfLine(0) != engine.CargoFuel || CargoOfLine(4) != engine.CargoColonists || c.FirstOrdered() != 0 {
		t.Error("lines", c.CargoLines(), c.FirstOrdered())
	}
	same(t, "an action", c.ActionNames(0)[engine.OrderLoadDunnage], "Load Dunnage")
	same(t, "an action for fuel", c.ActionNames(engine.CargoFuel)[engine.OrderLoadDunnage], "Load Optimal")
	for action, want := range [...][2]bool{{}, {}, {}, {true}, {true}, {true, true}, {true, true}, {}, {true}, {true}} {
		if amount, percent := NeedsAmount(uint16(action)); amount != want[0] || percent != want[1] {
			t.Error("action", action, amount, percent)
		}
	}
	c.SetCargoAction(1, engine.OrderLoadExact)
	for typed, want := range map[int]int{-3: 0, 4000: 4000, 9999: MostAmount, 250: 250} {
		if got := c.SetCargoAmount(1, typed); got != want {
			t.Errorf("amount %d: %d", typed, got)
		}
	}
	c.SetCargoAmount(1, 250)
	c.SetCargoAction(1, engine.OrderWaitForPercent)
	if action, amount := c.CargoOrder(1); action != engine.OrderWaitForPercent || amount != 250 { // the amount stays
		t.Error("order", action, amount)
	}
	same(t, "percent", c.SetCargoAmount(1, 101), 100)
	same(t, "first order", c.FirstOrdered(), 2)

	const act = engine.OrderActionShift
	same(t, "ready-made orders", len(FixedOrderNames()), 4)
	for n, want := range [][5]uint16{
		{1 << act, 1<<act | 100, 1 << act, 0, 7 << act},
		{2 << act, 2<<act | 100, 2 << act, 2 << act, 7 << act},
		{6<<act | 100, 6<<act | 100, 6<<act | 100, 0, 7 << act},
		{},
	} {
		c.SetFixedOrders(n)
		if w.Orders != want {
			t.Errorf("%s: %x, not %x", FixedOrderNames()[n], w.Orders, want)
		}
	}
	c.SetOrders([5]uint16{4: 5})
	same(t, "own orders", w.Orders[4], 5)
	c.Command(engine.ObjectFleet, 5) // it carries nothing
	same(t, "lines without cargo", c.CargoLines(), 1)
}

func TestMergeTask(t *testing.T) {
	c, at := crowd(t)
	c.Command(engine.ObjectFleet, 0)
	w := c.waypoint()
	c.SetTask(engine.TaskMerge)
	if w.TargetKind() != engine.WaypointFleet || w.TargetID != 1 || len(c.Log()) != 1 {
		t.Error("the merge aims at", w.TargetKind(), w.TargetID)
	}
	c.SetTask(engine.TaskNone)
	c.SetTask(engine.TaskMerge)
	same(t, "a target that is a fleet stays", w.TargetID, 1)

	// one that waits takes the place of one with the same design and further orders
	add := func(number uint16, same bool, waypoints int) {
		f := *c.Game.Fleets[1]
		f.ID, f.ShipCount = engine.FleetID(0, number), [16]uint16{}
		f.ShipCount[9] = 1
		if same {
			f.ShipCount = c.Fleet.ShipCount
		}
		f.Waypoints = make([]engine.Waypoint, waypoints)
		c.Game.Fleets = append(c.Game.Fleets, &f)
	}
	c.Game.Fleets = c.Game.Fleets[:1]
	if c.fleetToMergeWith(at) != nil {
		t.Error("a fleet merges with itself")
	}
	c.Game.Fleets = append(c.Game.Fleets, c.Game.Fleets[0])
	c.Game.Fleets[1] = &engine.Fleet{ID: 1, X: at.X, Y: at.Y, Waypoints: make([]engine.Waypoint, 1)}
	for n, x := range []struct {
		same      bool
		waypoints int
		best      uint16
	}{{false, 2, 1}, {true, 2, 11}, {true, 3, 12}, {false, 1, 13}, {true, 1, 14}, {true, 1, 14}} {
		add(uint16(10+n), x.same, x.waypoints)
		if got := c.fleetToMergeWith(at); got.ID != x.best {
			t.Errorf("step %d: %d, not %d", n, got.ID, x.best)
		}
	}
	c.Game.Fleets[1].Waypoints = make([]engine.Waypoint, 2)
	c.Game.Fleets = append(c.Game.Fleets[:2], c.Game.Fleets[5]) // one with orders, one that waits
	same(t, "one that waits", c.fleetToMergeWith(at).ID, 13)
}

func TestTargets(t *testing.T) {
	c, at := crowd(t)
	c.Command(engine.ObjectFleet, 0)
	things, checked := c.Targets()
	if len(things) != 4 || things[0] != (Thing{NearPlanets, c.Me().HomePlanetID}) || checked != 0 || things[2].ID != engine.FleetID(1, 4) || things[3].Kind != NearMapObjects {
		t.Fatal("targets", things, checked)
	}
	for n, kind := range []uint16{engine.WaypointPlanet, engine.WaypointFleet, engine.WaypointFleet, engine.WaypointMapObject} {
		c.SetTarget(things[n])
		w := c.Game.FleetByID(0).Waypoints[0]
		_, checked := c.Targets()
		if n == 3 {
			n = -1 // the menu marks no map object
		}
		if w.TargetKind() != kind || checked != n || place(&w) != at {
			t.Errorf("target %d: kind %x, line %d", n, w.TargetKind(), checked)
		}
	}
	c.Command(engine.ObjectFleet, 2)
	things, _ = c.Targets()
	c.SetTarget(things[0])
	if len(things) != 1 || c.waypoint().TargetKind() != engine.WaypointSpace || c.waypoint().TargetID != None {
		t.Error("space", things, c.Fleet.Waypoints)
	}
}

func TestRename(t *testing.T) {
	c, f := freighter(t)
	c.Rename(c.FleetName(teamster))
	same(t, "records for the same name", len(c.Log()), 0)
	if err := c.Rename("Ox"); err != nil || f.Name != "Ox" || c.Fleet.Name != "Ox" || c.FleetName(teamster) != "Ox" {
		t.Error("name", err, f.Name, c.Fleet.Name)
	}
	same(t, "record", c.Log()[0].Kind, uint8(files.OrderFleetName))
}

func TestSplitAndMergeAllowed(t *testing.T) {
	c, f := freighter(t)
	if c.CanSplit() || c.CanSplitAll() || !c.CanMerge() {
		t.Error("one ship, other fleets at the place")
	}
	c.Fleet.ShipCount[3] = 507
	if !c.CanSplit() || !c.CanSplitAll() {
		t.Error("507 ships and 6 fleets are 512 fleets")
	}
	c.Fleet.ShipCount[3]++
	if !c.CanSplit() || c.CanSplitAll() {
		t.Error("508 ships and 6 fleets are 513 fleets")
	}
	c.Me().AddFleets(506)
	if c.CanSplit() {
		t.Error("a 513th fleet")
	}
	f.ShipCount[3] = 32766
	if c.CanMerge() {
		t.Error("more ships than a fleet can have")
	}
	f.ShipCount[3] = 1
	c.Fleet.X++
	if c.MergeChoice() != nil {
		t.Error("fleets where there are none")
	}
}

func TestSplitAllAndMerge(t *testing.T) {
	c, f := freighter(t)
	f.ShipCount[0], f.ShipCount[3], f.Fuel = 2, 2, 1000
	c.Command(engine.ObjectFleet, teamster)
	if err := c.SplitAll(); err != nil {
		t.Fatal(err)
	}
	if len(c.Game.Fleets) != 9 || shipCount(&c.Fleet) != 1 || c.Fleet.ShipCount[0] != 1 || len(c.Log()) != 6 {
		t.Error("split into", len(c.Game.Fleets), c.Fleet.ShipCount, len(c.Log()))
	}
	created := c.Game.Fleets[len(c.Game.Fleets)-1].ID
	c.Merge([]uint16{teamster})
	same(t, "one fleet is not merged", len(c.Log()), 6)
	if err := c.Merge([]uint16{colonyShip, teamster, created}); err != nil {
		t.Fatal(err)
	}
	if len(c.Game.Fleets) != 7 || c.ID != teamster || c.Fleet.ShipCount[2] != 1 || shipCount(&c.Fleet) != 3 {
		t.Error("merged", len(c.Game.Fleets), c.ID, c.Fleet.ShipCount)
	}
	left := c.MergeChoice()
	left = slices.DeleteFunc(left, func(id uint16) bool { return id == teamster })
	if err := c.Merge(left); err != nil || c.ID != left[0] {
		t.Error("the first chosen fleet gets the ships", err, c.ID, left)
	}
}

func TestThingsHere(t *testing.T) {
	c, _ := crowd(t)
	c.ShowHome()
	things := c.ThingsHere()
	if len(things) != 4 || things[2].ID != engine.FleetID(1, 4) || things[3].Kind != NearMapObjects {
		t.Error("at the planet", things)
	}
	if tr := c.OpenTransferWith(things[0]); tr == nil || tr.Sides[0].Planet == nil || tr.Sides[1].Fleet == nil {
		t.Error("no transfer of the planet with a fleet")
	}
	c.Command(engine.ObjectFleet, 0)
	if got := c.ThingsHere(); len(got) != 3 || got[0].ID != 1 {
		t.Error("at the fleet", got)
	}
}

func TestDamagePercent(t *testing.T) {
	f := &engine.Fleet{Damage: [16]uint16{0, 500<<engine.FleetDamageShift | 100, 250<<engine.FleetDamageShift | 50, 1<<engine.FleetDamageShift | 1}}
	for slot, want := range []int{0, 100, 25, 0} {
		same(t, "damage", DamagePercent(f, slot), want)
	}
}

func TestTravelTime(t *testing.T) {
	c, _ := freighter(t)
	w := c.Fleet.Waypoints[0]
	leg := func(dx uint16, warp uint16) {
		to := w
		to.X += dx
		to.SetWarp(warp)
		c.Fleet.Waypoints = []engine.Waypoint{w, to}
	}
	check := func(want string, trouble Trouble) {
		t.Helper()
		if got, is := c.TravelTime(1); got != want || is != trouble {
			t.Errorf("%q %d, not %q", got, is, want)
		}
	}
	leg(25, 5)
	check("1 year", NoTrouble)
	leg(26, 5)
	check("2 years", NoTrouble)
	same(t, "distance", c.DistanceText(place(&c.Fleet.Waypoints[0]), place(&c.Fleet.Waypoints[1])), "26.00 Light Years")
	same(t, "distance", c.DistanceText(engine.Point{}, engine.Point{X: 1, Y: 1}), "1.41 Light Years")
	leg(26, 0)
	check("Never", NeverThere)
	leg(26, engine.WarpStargate)
	check("Never", NeverThere)

	// stargates at both ends
	const gate = 9
	base := &c.Game.StarbaseDesigns[c.Player][gate]
	*base = engine.ShipDesign{Hull: engine.FirstStarbaseHull + 3, SlotCount: 1, Slots: [16]engine.DesignSlot{{Category: engine.PartsOrbital, Item: 0, Count: 1}}}
	home := c.Game.PlanetByID(c.Fleet.PlanetID)
	home.StarbaseLow = home.StarbaseLow&^engine.StarbaseDesignMask | gate
	target := (home.ID + 1) % c.Game.Header.PlanetCount
	other := c.Game.PlanetByID(target)
	if other == nil {
		c.Game.Planets = append(c.Game.Planets, engine.Planet{ID: target})
		slices.SortFunc(c.Game.Planets, func(a, b engine.Planet) int { return int(a.ID) - int(b.ID) })
		other = c.Game.PlanetByID(target)
	}
	at := c.Game.Positions[target]
	leg(0, engine.WarpStargate)
	c.Fleet.Waypoints[1].X, c.Fleet.Waypoints[1].Y = at.X, at.Y
	other.Owner = 1
	check("Uncertain", MaybeTrouble)
	home = c.Game.PlanetByID(c.Fleet.PlanetID)
	*other = engine.Planet{ID: target, Owner: home.Owner, Flags: home.Flags, StarbaseLow: home.StarbaseLow, InfoLevel: home.InfoLevel}
	d := &c.Game.ShipDesigns[c.Player][3]
	d.Mass = 10
	c.Game.Positions[target] = engine.Point{X: w.X + 50, Y: w.Y}
	leg(50, engine.WarpStargate)
	c.Fleet.Cargo = [4]uint32{}
	check("1 year", NoTrouble)
	c.Fleet.Cargo[0] = 5
	check("Unload", MaybeTrouble)
	d.Mass = 150
	check("Danger", MaybeTrouble)
}

func TestTaskNotes(t *testing.T) {
	c, _ := freighter(t)
	check := func(start string, warning bool) {
		t.Helper()
		note, bad := c.TaskNote()
		if len(note) < len(start) || note[:len(start)] != start || start == "" && note != "" || bad != warning {
			t.Errorf("%q %v, not %q", note, bad, start)
		}
	}
	check("", false)
	c.SetTask(engine.TaskScrap)
	check("Note: All ships in the fleet will be dismantled. Some", true)
	c.SetTask(engine.TaskLayMines)
	check("Warning: This fleet has no mine laying pods.", true)
	c.SetTask(engine.TaskColonize)
	check("Warning: The colonize mission", true)
	c.SetTask(engine.TaskRemoteMining)
	check("Warning: This fleet contains no ships with remote", true)
	c.SetTask(engine.TaskMerge)
	check("", false)
	c.SetTarget(Thing{NearPlanets, c.Fleet.PlanetID})
	check("Warning: The destination waypoint is not a fleet", true)

	c.Command(engine.ObjectFleet, colonyShip)
	c.SetTask(engine.TaskColonize)
	check("Remember to load colonists", true)
	c.Fleet.Cargo[engine.CargoColonists] = 1
	check("Note: All ships in the fleet will be dismantled to provide", false)

	c.Command(engine.ObjectFleet, 5) // with mining robots
	if _, ok := c.RemoteOutput(); ok {
		t.Error("it mines without being told to")
	}
	c.SetTask(engine.TaskRemoteMining)
	check("Note: You can only mine uninhabited planets.", false)
	home := c.Game.PlanetByID(c.Fleet.PlanetID)
	home.Owner, home.InfoLevel = None, 1
	check("Planetary data not available", true)
	home.InfoLevel = engine.InfoLevelEverything
	check("", false)
	if mined, ok := c.RemoteOutput(); !ok || mined[0]+mined[1]+mined[2] <= 0 {
		t.Error("mined", mined, ok)
	}
	c.SetTarget(Thing{NearFleets, colonyShip})
	check("Note: You can only mine uninhabited planets.", false)
	c.Fleet.ShipCount, c.Game.ShipDesigns[c.Player][5].Slots[1] = [16]uint16{5: 1}, engine.DesignSlot{Category: engine.PartsMineLayers, Item: 0, Count: 2}
	c.SetTask(engine.TaskLayMines)
	check("This fleet can lay ", true)
}

func TestGravityText(t *testing.T) {
	for value, want := range map[int16]string{50: "1.00g", 0: "0.12g", 25: "0.50g", 75: "2.00g", 100: "8.00g"} {
		same(t, "gravity", EnvironmentText(0, value), want)
	}
	same(t, "temperature", EnvironmentText(1, 0), "-200ºC")
	same(t, "temperature", EnvironmentText(1, 100), "200ºC")
	same(t, "radiation", EnvironmentText(2, 77), "77mR")
}

// TestAddWaypointTo: near a planet it is empty space that the waypoint leads to, and at the planet a chosen fleet.
func TestAddWaypointTo(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.Command(engine.ObjectFleet, colonyShip)
	home := engine.Point{X: c.Fleet.X, Y: c.Fleet.Y}
	near := engine.Point{X: home.X + 1, Y: home.Y}
	if c.AddWaypointTo(home, Thing{0, None}) || !c.AddWaypointTo(near, Thing{0, None}) {
		t.Fatal("the waypoints", c.Fleet.Waypoints)
	}
	if w := c.Fleet.Waypoints[1]; place(&w) != near || w.TargetKind() != engine.WaypointSpace || c.Waypoint != 1 {
		t.Errorf("%+v", w)
	}
	other := c.MergeChoice()[0]
	if other == c.Fleet.ID {
		other = c.MergeChoice()[1]
	}
	if !c.AddWaypointTo(home, Thing{NearFleets, other}) {
		t.Fatal("no way back")
	}
	if w := c.Fleet.Waypoints[2]; place(&w) != home || w.TargetKind() != engine.WaypointFleet || w.TargetID != other {
		t.Errorf("%+v", w)
	}
}

func TestSetDriverWarp(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	target := (c.ID + 1) % c.Game.Header.PlanetCount
	c.Aim(target, false)
	c.SetDriverWarp(9)
	if aim := replay(t, c).Game.PlanetByID(c.ID).DriverTarget; aim != engine.PackDriverTarget(target, 9) {
		t.Errorf("%#x", aim)
	}
}
