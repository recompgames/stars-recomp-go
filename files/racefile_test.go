package files

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestRaceFileRoundTrip(t *testing.T) {
	race := engine.Player{RecordFlags: engine.PlayerRecordLongMask, ResearchPercent: 15}
	race.Name.Set("Humanoid")
	race.PluralName.Set("Humanoids")
	for n := range race.Attrs {
		race.Attrs[n] = int8(n + 1)
	}
	h, seeds := NewHeader(KindRace, 0, 0, Nobody, 9, 0, 0), testSeeds()
	data := WriteRace(h, race, seeds)
	got, message, err := ReadRace(data, seeds)
	if err != nil || message != NoMessage {
		t.Fatalf("message %d, %v", message, err)
	}
	if !reflect.DeepEqual(got, race) {
		t.Errorf("got %+v\nwant %+v", got, race)
	}
	if !bytes.Equal(WriteRace(h, got, seeds), data) {
		t.Error("another file when written again")
	}
	if _, _, err := ReadRace(testOrders(5, 3), seeds); err != ErrNoRace {
		t.Errorf("an orders file as a race: %v", err)
	}
}
