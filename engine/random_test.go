package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func seedTable(t *testing.T) []int16 {
	t.Helper()
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	data, err := os.ReadFile(filepath.Join(root, "re", "gamedata", "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rules struct {
		Values []int16 `json:"random_seed_values"`
	}
	if err := json.Unmarshal(data, &rules); err != nil {
		t.Fatal(err)
	}
	if len(rules.Values) != 128 {
		t.Fatalf("%d start values", len(rules.Values))
	}
	return rules.Values
}

func checkDraws(t *testing.T, r *Random, want ...uint16) {
	t.Helper()
	for i, w := range want {
		if got := r.Below(100); got != w {
			t.Errorf("draw %d is %d, want %d", i, got, w)
		}
	}
}

func TestRandomFromOneOne(t *testing.T) {
	r := Random{1, 1}
	checkDraws(t, &r, 84, 94, 64, 39, 1)
	if r != (Random{732249858, 652912057}) {
		t.Errorf("state %v", r)
	}
}

func TestSeedOne(t *testing.T) {
	var r Random
	r.Seed(1, seedTable(t))
	if r != (Random{5, 3}) {
		t.Errorf("state %v", r)
	}
	checkDraws(t, &r, 94, 97, 7, 86, 18, 16)
}

func TestSeedTutorial(t *testing.T) {
	var r Random
	r.Seed(1234567890, seedTable(t))
	if r != (Random{71, 41}) {
		t.Errorf("state %v", r)
	}
	checkDraws(t, &r, 22, 85, 20, 72, 19, 17)
}

// The indexes, read back from a table of its own.
func TestSeedIndexes(t *testing.T) {
	table := make([]int16, 128)
	for i := range table {
		table[i] = int16(i)
	}
	var r Random
	for _, c := range []struct {
		n        uint32
		fromTime bool
		want     Random
	}{
		{0, false, Random{0, 1}}, {63*64 + 63, false, Random{63, 0}}, {1234567890, false, Random{18, 11}},
		{0, true, Random{53, 92}}, {92 ^ 53, true, Random{92, 93}}, {5 + 7*128, true, Random{5 ^ 53, 7 ^ 92}},
	} {
		if c.fromTime {
			r.SeedFromTime(c.n, table)
		} else {
			r.Seed(c.n, table)
		}
		if r != c.want {
			t.Errorf("seed %d (time %t): %v, want %v", c.n, c.fromTime, r, c.want)
		}
	}
}

func TestBelowZeroLimitStillSteps(t *testing.T) {
	r := Random{1, 1}
	if got := r.Below(0); got != 0 {
		t.Errorf("Below(0) = %d", got)
	}
	if r == (Random{1, 1}) {
		t.Error("the state did not move")
	}
	checkDraws(t, &r, 94)
}
