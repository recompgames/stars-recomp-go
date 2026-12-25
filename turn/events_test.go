package turn

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// eventVectors compares a step with the original in the cases that tests/vectors/emit_events.c of the decomp
// writes; the format is there. argument is that of the step.
func eventVectors(t *testing.T, name string, step func(y *year, argument uint16)) {
	t.Parallel()
	eachBattleVector(t, name, 1000, func(v *vector, data *gamedata.Data) (int, bool) {
		turn, size, argument := v.word(), v.word(), v.word()
		landings := make([]engine.Landing, v.word())
		v.read(landings)
		var conditions [10]uint8
		v.read(&conditions)
		scores := make([]engine.ScoreRecord, 4)
		v.read(scores)
		g, _, _ := v.state(data)
		v.waypoints(g)
		g.Header.Turn, g.Header.UniverseSize, g.Header.VictoryConditions = turn, size, conditions
		g.Scores = scores
		y := newYear(g, files.NewTables(data), Options{})
		g.Landings = landings
		step(y, argument)

		want, _, _ := v.state(data)
		v.waypoints(want)
		sent := make([]sentMessage, 0, len(y.messages))
		for _, m := range y.messages {
			s := sentMessage{Player: m.Player, ID: m.ID, Subject: m.Subject}
			copy(s.Values[:], m.Values)
			sent = append(sent, s)
		}
		same := sameMessages(t, sent, v.messages())
		wantScores := make([]engine.ScoreRecord, 4)
		v.read(wantScores)
		if over := v.word() != 0; name == "scores" && (!slices.Equal(g.Scores, wantScores) || y.gameOver != over) {
			t.Logf("game over %v, want %v; scores\n got %+v\nwant %+v", y.gameOver, over, g.Scores, wantScores)
			same = false
		}
		if len(g.Fleets) != len(want.Fleets) {
			t.Logf("%d fleets, want %d", len(g.Fleets), len(want.Fleets))
			return 0, false
		}
		return len(g.Fleets) + len(g.Planets), sameGame(t, g, want) && same
	})
}

func TestVectorsMoveObjects(t *testing.T) {
	eventVectors(t, "move_objects", func(y *year, phase uint16) { y.moveMapObjects(phase != 0) })
}
func TestVectorsWearObjects(t *testing.T) {
	eventVectors(t, "wear_objects", func(y *year, _ uint16) { y.wearDownMapObjects() })
}
func TestVectorsEvents(t *testing.T) {
	eventVectors(t, "events", func(y *year, part uint16) {
		[]func(*year){(*year).strikeWithComet, (*year).changeClimate, (*year).findMinerals, (*year).sendMysteryTrader, (*year).runRandomEvents}[part](y)
	})
}
func TestVectorsTraders(t *testing.T) {
	eventVectors(t, "traders", func(y *year, trades uint16) {
		if trades != 0 {
			y.meetMysteryTraders()
		}
	})
}
func TestVectorsLandings(t *testing.T) {
	eventVectors(t, "landings", func(y *year, _ uint16) { y.resolveLandings() })
}
func TestVectorsRepair(t *testing.T) {
	eventVectors(t, "repair", func(y *year, _ uint16) { y.repairShipsAndStarbases() })
}
func TestVectorsClaimAdjusters(t *testing.T) {
	eventVectors(t, "claim_adjusters", func(y *year, _ uint16) { y.terraformForClaimAdjusters() })
}
func TestVectorsOrbit(t *testing.T) {
	eventVectors(t, "orbit", func(y *year, _ uint16) { y.terraformFromOrbit() })
}
func TestVectorsFleetBirths(t *testing.T) {
	eventVectors(t, "fleet_births", func(y *year, _ uint16) { y.growColonistsInFleets() })
}
func TestVectorsScores(t *testing.T) {
	eventVectors(t, "scores", func(y *year, _ uint16) { y.updateScores() })
}
