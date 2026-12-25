package turn

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

func sent(y *year) (list []sentMessage) {
	for _, m := range y.messages {
		s := sentMessage{Player: m.Player, ID: m.ID, Subject: m.Subject}
		copy(s.Values[:], m.Values)
		list = append(list, s)
	}
	return list
}

// orderVectors compares a phase of the orders with the original: also what will land, and the resources from
// scrapped ships.
func orderVectors(t *testing.T, name string, phase int) {
	eachBattleVector(t, name, 1000, func(v *vector, data *gamedata.Data) (int, bool) {
		g, _, _ := v.state(data)
		v.waypoints(g)
		want, _, _ := v.state(data)
		v.waypoints(want)
		messages, block, scrap := v.messages(), vector{v.block()}, make([]uint16, len(g.Planets))
		landings := make([]engine.Landing, len(block.b)/12)
		block.read(landings)
		v.read(scrap)
		count := len(g.Fleets)
		y := newYear(g, files.NewTables(data), Options{})
		y.executeWaypointOrders(phase)
		same := sameMessages(t, sent(y), messages)
		if len(g.Fleets) != len(want.Fleets) {
			t.Logf("%d fleets, want %d", len(g.Fleets), len(want.Fleets))
			return count, false
		}
		if !slices.Equal(y.Landings, landings) || !slices.Equal(y.scrap, scrap) {
			t.Logf("landings %v and scrap %v,\nwant %v and %v", y.Landings, y.scrap, landings, scrap)
			same = false
		}
		return count, sameGame(t, g, want) && same
	})
}

func TestVectorsOrders1(t *testing.T) { orderVectors(t, "orders_1", 1) }
func TestVectorsOrders2(t *testing.T) { orderVectors(t, "orders_2", 2) }
func TestVectorsOrders3(t *testing.T) { orderVectors(t, "orders_3", 3) }
func TestVectorsOrders4(t *testing.T) { orderVectors(t, "orders_4", 4) }

func TestVectorsGifts(t *testing.T) {
	eachBattleVector(t, "gifts", 1000, func(v *vector, data *gamedata.Data) (int, bool) {
		g, _, _ := v.state(data)
		v.waypoints(g)
		y := newYear(g, files.NewTables(data), Options{})
		block := vector{v.block()}
		g.ForeignTransfers = make([]engine.ForeignTransfer, len(block.b)/25)
		block.read(g.ForeignTransfers)
		want, _, _ := v.state(data)
		v.waypoints(want)
		y.deliverGifts()
		same := sameMessages(t, sent(y), v.messages())
		return len(g.ForeignTransfers), sameGame(t, g, want) && same
	})
}

func TestGiftToComputerRefused(t *testing.T) {
	const snubbed, noRoom, noRoomHere, given = 332, 330, 331, 333
	for _, c := range []struct {
		name   string
		change func(taker *engine.Player)
		want   []uint16
		gone   bool
	}{
		{"to a computer player", func(taker *engine.Player) { taker.StatusFlags |= engine.PlayerStatusComputer }, []uint16{snubbed, msgOrdersDone}, false},
		{"to an enemy", func(taker *engine.Player) { taker.Relations[0] = engine.RelationEnemy }, []uint16{snubbed, msgOrdersDone}, false},
		{"to one with too many fleets", func(taker *engine.Player) { taker.AddFleets(engine.MaxFleetsPerPlayer) }, []uint16{noRoom, noRoomHere, msgOrdersDone}, false},
		{"to a person", func(*engine.Player) {}, []uint16{given, given + 1}, true},
	} {
		y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
		for n := range y.ShipDesigns[1] {
			y.ShipDesigns[1][n].Flags = engine.DesignFree
		}
		c.change(&y.Players[1])
		f.Waypoints[0].SetTask(engine.TaskTransfer) // Orders[0] = 0: the first of the others
		y.executeWaypointOrders(phaseLast)
		var ids []uint16
		for _, m := range y.messages {
			ids = append(ids, m.ID)
		}
		if gone := f.Flags&engine.FleetEmpty != 0; gone != c.gone || !slices.Equal(ids, c.want) {
			t.Errorf("%s: gone %v, messages %v; want %v, %v", c.name, gone, ids, c.gone, c.want)
		}
	}
}
