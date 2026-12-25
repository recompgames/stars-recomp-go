package client

import (
	"bytes"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const teamster = 3 // the freighter of the tutorial, at the home world with 210 kT of room

func freighter(t *testing.T) (*Client, *engine.Fleet) {
	t.Helper()
	c := openGolden(t, "turn_1", 1)
	if !c.Command(engine.ObjectFleet, teamster) {
		t.Fatal("no freighter")
	}
	return c, c.Game.FleetByID(teamster)
}

func TestCargoRecordSize(t *testing.T) {
	c, f := freighter(t)
	f.ShipCount[3] = 400 // room for 84000 kT
	c.Command(engine.ObjectFleet, teamster)
	home := c.Game.PlanetByID(f.PlanetID)
	home.SurfaceCargo[0] = 100000
	for _, x := range []struct {
		amount int32
		kind   uint8
	}{
		{127, files.OrderCargoBytes},
		{200, files.OrderCargoWords}, // a byte has a sign: the original takes it for up to 127
		{300, files.OrderCargoWords},
		{70000, files.OrderCargoLongs},
	} {
		for _, way := range []int{0, 1} { // load, then unload
			tr := c.OpenJettison()
			if moved := tr.Move(way, 0, x.amount); moved != x.amount {
				t.Fatalf("moved %d, not %d", moved, x.amount)
			}
			if err := tr.Accept(); err != nil {
				t.Fatal(err)
			}
			log := c.Log()
			if got := log[len(log)-1].Kind; got != x.kind {
				t.Errorf("%d kT, way %d: record %d, not %d", x.amount, way, got, x.kind)
			}
		}
	}
	if f.Cargo[0] != 0 || home.SurfaceCargo[0] != 100000 || len(c.Log()) != 8 {
		t.Error("after all", f.Cargo, home.SurfaceCargo, len(c.Log()))
	}
}

func TestTransferLimits(t *testing.T) {
	c, f := freighter(t)
	home := c.Game.PlanetByID(f.PlanetID)
	tr := c.OpenJettison()
	if !tr.CanReceive(0, 0) || tr.CanReceive(1, 0) || tr.CanReceive(1, engine.CargoFuel) || tr.CanReceive(0, engine.CargoFuel) {
		t.Error("buttons before the transfer")
	}
	if got := tr.Move(0, engine.CargoColonists, 1000); got != 210 {
		t.Error("loaded", got)
	}
	if tr.CanReceive(0, 0) || !tr.CanReceive(1, engine.CargoColonists) {
		t.Error("buttons of a full fleet")
	}
	if got := tr.Move(0, engine.CargoColonists, -1000); got != -210 || tr.Move(1, engine.CargoColonists, 5) != 0 {
		t.Error("unloaded", got)
	}
	if capacity, ok := tr.Capacity(0, 0); !ok || capacity != 210 {
		t.Error("capacity", capacity, ok)
	}
	if capacity, _ := tr.Capacity(0, engine.CargoFuel); capacity != 450 {
		t.Error("fuel capacity", capacity)
	}
	if _, ok := tr.Capacity(1, 0); ok || tr.CanDrag(1, 0) || !tr.CanDrag(0, engine.CargoFuel) {
		t.Error("gauges")
	}
	tr.Cancel()
	if tr.Accept(); len(c.Log()) != 0 || home.SurfaceCargo[3] != c.Planet.SurfaceCargo[3] {
		t.Error("nothing moved, but it is logged")
	}
	if c.OpenTransfer(engine.ObjectFleet, 99, engine.ObjectSpace, None) != nil || c.OpenSplit(99) != nil || c.OpenShips(teamster, 99) != nil {
		t.Error("a transfer with a fleet that does not exist")
	}
}

func TestFuelBetweenFleets(t *testing.T) {
	c, f := freighter(t)
	tr := c.OpenTransferWith(Thing{NearFleets, 5}) // the Cotton Picker is full, too
	if tr.CanReceive(1, engine.CargoFuel) || tr.Move(1, engine.CargoFuel, 10) != 0 {
		t.Error("a full tank takes more")
	}
	f.Fuel = 400
	tr = c.OpenTransferWith(Thing{NearFleets, 5})
	if tr.Move(0, engine.CargoFuel, 100) != 50 {
		t.Error("the tank takes more than it holds")
	}
	tr.Accept()
	if c.Fleet.Fuel != 450 || c.Game.FleetByID(5).Fuel != 160 || len(c.Log()) != 1 {
		t.Error("fuel", c.Fleet.Fuel, c.Game.FleetByID(5).Fuel, len(c.Log()))
	}
}

func TestSpaceAndPackets(t *testing.T) {
	c, f := freighter(t)
	f.PlanetID, f.Cargo = None, [4]uint32{50, 60, 0, 70}
	f.X += 3
	c.Command(engine.ObjectFleet, teamster)
	c.SetRepeat(true)
	for _, amount := range []int32{20, 10} {
		tr := c.OpenJettison()
		tr.Move(1, 0, amount)
		tr.Move(1, 3, amount)
		tr.Accept()
	}
	tr := c.OpenJettison()
	if tr.Amount(1, 0) != 30 || tr.Amount(1, 3) != 30 || tr.Amount(1, 1) != 0 || tr.Amount(1, engine.CargoFuel) != 0 {
		t.Error("space has", tr.Sides[1].Planet.SurfaceCargo)
	}
	if tr.Move(0, 0, 100) != 30 {
		t.Error("what was thrown away does not come back")
	}
	tr.Accept()
	if f.Cargo != [4]uint32{50, 60, 0, 40} || len(c.Log()) != 4 {
		t.Error("cargo", f.Cargo, len(c.Log()))
	}

	packet := &engine.MapObject{IDKind: engine.MapObjectID(engine.KindPacket, 0, 1), X: f.X, Y: f.Y}
	*packet.PacketSize() = 5
	packet.Data[1] = 40
	c.Game.MapObjects = append(c.Game.MapObjects, packet)
	if c.CanJettison() || c.OpenJettison() != nil {
		t.Error("cargo is thrown away beside a packet")
	}
	things := c.ThingsHere()
	if len(things) != 1 || things[0].Kind != NearMapObjects {
		t.Fatal("things here", things)
	}
	tr = c.OpenTransferWith(things[0])
	if capacity, ok := tr.Capacity(1, 0); capacity != 50 || !ok || !tr.CanDrag(1, 0) || !tr.CanDrag(0, 1) || tr.CanDrag(0, 3) || tr.CanDrag(0, engine.CargoFuel) {
		t.Error("gauges", capacity, ok)
	}
	if !tr.CanReceive(1, 0) || tr.CanReceive(0, 3) {
		t.Error("buttons")
	}
	if got := tr.Move(1, 1, 60); got != 10 {
		t.Error("the packet took", got)
	}
	tr.Move(0, 0, 40)
	tr.Accept()
	if f.Cargo != [4]uint32{90, 50, 0, 40} || packet.Data[1] != 0 || packet.Data[2] != 10 {
		t.Error("after the packet", f.Cargo, packet.Data)
	}
}

func TestSplitThenUndo(t *testing.T) {
	c, f := freighter(t)
	f.ShipCount[3] = 3
	c.Command(engine.ObjectFleet, teamster)
	c.SetRepeat(true)
	before, fleets, count := logBytes(c), len(c.Game.Fleets), c.Me().FleetCount()
	undone := func(what string) {
		t.Helper()
		if !bytes.Equal(logBytes(c), before) || len(c.Game.Fleets) != fleets || c.Me().FleetCount() != count || f.ShipCount[3] != 3 {
			t.Error(what, "leaves something behind")
		}
	}
	tr := c.OpenSplit(teamster)
	if log := c.Log(); log[len(log)-1].Kind != files.OrderSplitFleet || len(c.Game.Fleets) != fleets+1 {
		t.Fatal("no split")
	}
	tr.MoveShips(1, 3, 2)
	tr.Cancel()
	undone("the cancelled split")
	tr = c.OpenSplit(teamster)
	if tr.Accept() != nil {
		t.Error("an empty split is an error")
	}
	undone("the split without ships")

	f.Cargo[0], f.Fuel = 300, 900
	tr = c.OpenSplit(teamster)
	same(t, "designs", len(tr.Designs()), 1)
	if tr.CanReceive(0, 3) || !tr.CanReceive(1, 3) || tr.CanDrag(0, 0) {
		t.Error("buttons of a split")
	}
	tr.MoveShips(1, 3, 1)
	tr.MoveShips(0, 5, 1) // there are none
	if tr.Accept() != nil {
		t.Fatal("no split")
	}
	created := c.Game.FleetByID(tr.Sides[1].Fleet.ID)
	if f.ShipCount[3] != 2 || created.ShipCount[3] != 1 || f.Cargo[0] != 200 || created.Cargo[0] != 100 || f.Fuel+created.Fuel != 900 {
		t.Error("shared out", f.Cargo, f.Fuel, created.Cargo, created.Fuel)
	}
	if c.ID != teamster || c.Fleet.ShipCount[3] != 2 {
		t.Error("the old fleet is not shown any more")
	}
	if log := c.Log(); log[len(log)-1].Kind != files.OrderMoveShips {
		t.Error("the ships are not in the log")
	}

	// all ships go to the other fleet: the old one is gone
	c.SelectPlace(c.Nearest(c.At, NearFleets|NearExact), false)
	c.Place.Fleet = uint16(slices.Index(c.Game.Fleets, f))
	tr = c.OpenShips(teamster, created.ID)
	tr.MoveShips(1, 3, 100)
	tr.Accept()
	if c.Game.FleetByID(teamster) != nil || c.ID != created.ID || created.ShipCount[3] != 3 {
		t.Error("the emptied fleet is still there")
	}
	if int(c.Place.Fleet) >= len(c.Game.Fleets) {
		t.Error("the map shows no fleet:", c.Place.Fleet)
	}
}

func TestMostShips(t *testing.T) {
	c, f := freighter(t)
	f.ShipCount[3] = mostShips - 1
	c.Game.FleetByID(5).ShipCount[3] = 10
	tr := c.OpenShips(teamster, 5)
	tr.MoveShips(0, 3, 10) // the step gets smaller
	if got := tr.Sides[0].Fleet.ShipCount[3]; got != mostShips || tr.CanReceive(0, 3) {
		t.Error("ships", got)
	}
}
