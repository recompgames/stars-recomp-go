package gamedata

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// The JSON shapes of the decomp's extractor, where they differ from the Go types.

func (v TechLevels) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]int8{"energy": v[0], "weapons": v[1], "propulsion": v[2], "construction": v[3], "electronics": v[4], "biotechnology": v[5]})
}

func (v Minerals) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]uint16{"ironium": v[0], "boranium": v[1], "germanium": v[2]})
}

func (v PlayerRecord) MarshalText() ([]byte, error) { return []byte(hex.EncodeToString(v[:])), nil }

func (c Constant) MarshalJSON() ([]byte, error) {
	typ, digits := "double", 16
	if c.Single {
		typ, digits = "float", 8
	}
	return json.Marshal(map[string]any{"offset": c.Offset, "type": typ, "value": c.Float64(), "bits": fmt.Sprintf("%0*x", digits, c.Bits)})
}

func toJSON(t *testing.T, v any) any {
	t.Helper()
	text, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(text, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// partsJSON leaves out the fields that the records of a table do not have.
func partsJSON(t *testing.T, d *Data) any {
	tables := map[string]any{}
	for _, table := range partTables {
		items := toJSON(t, d.Parts[table.category]).([]any)
		for _, item := range items {
			fields := item.(map[string]any)
			if table.size == engineSize {
				delete(fields, "value")
				delete(fields, "power")
				delete(fields, "initiative")
				continue
			}
			delete(fields, "fuel_use")
			for n, name := range []string{"value", "power", "initiative", "kind"} {
				if 52+2*n >= table.size {
					delete(fields, name)
				}
			}
		}
		tables[table.name] = map[string]any{"category": 1 << table.category, "items": items}
	}
	return tables
}

// diff names the first value that differs.
func diff(path string, got, want any) string {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return path + ": not an object"
		}
		for k := range g {
			if _, ok := w[k]; !ok {
				return path + "." + k + ": not expected"
			}
		}
		for k := range w {
			if _, ok := g[k]; !ok {
				return path + "." + k + ": missing"
			}
			if s := diff(path+"."+k, g[k], w[k]); s != "" {
				return s
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Sprintf("%s: not a list of %d", path, len(w))
		}
		for n := range w {
			if s := diff(fmt.Sprintf("%s[%d]", path, n), g[n], w[n]); s != "" {
				return s
			}
		}
	default:
		if !reflect.DeepEqual(got, want) {
			return fmt.Sprintf("%s: got %v, want %v", path, got, want)
		}
	}
	return ""
}

func compareWithExtractor(t *testing.T, files map[string]any) {
	t.Helper()
	dir := filepath.Join(decompDir(t), "re", "gamedata")
	for name, got := range files {
		text, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatalf("%v (make it with tools/extract_game_data.py)", err)
		}
		var want any
		if err := json.Unmarshal(text, &want); err != nil {
			t.Fatal(err)
		}
		if s := diff(name, toJSON(t, got), want); s != "" {
			t.Error(s)
		}
	}
}

func TestAgainstExtractor(t *testing.T) {
	d := load(t)
	compareWithExtractor(t, map[string]any{"parts": partsJSON(t, d), "hulls": d.Hulls, "races": d.Races, "rules": d.Rules, "ai": d.AI})
}

func TestCounts(t *testing.T) {
	d := load(t)
	tables, parts, computer := 0, 0, 0
	for _, items := range d.Parts {
		parts += len(items)
		if len(items) > 0 {
			tables++
		}
	}
	for _, levels := range d.Races.Computer {
		computer += len(levels)
	}
	got := []int{parts, tables, len(d.Hulls.Ships), len(d.Hulls.Starbases), len(d.Hulls.ShipTemplates), len(d.Hulls.StarbaseTemplates),
		len(d.Races.Standard), computer}
	if want := []int{202, 14, 32, 5, 22, 4, 7, 24}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPartNumbers(t *testing.T) {
	for category, items := range load(t).Parts {
		for n, item := range items {
			if int(item.Number) != n+1 {
				t.Errorf("category %d item %d has number %d", category, n, item.Number)
			}
		}
	}
}

func TestDesignsFitHulls(t *testing.T) {
	d := load(t)
	hulls := append(append([]Hull{}, d.Hulls.Ships...), d.Hulls.Starbases...)
	for _, design := range append(append([]Design{}, d.Hulls.ShipTemplates...), d.Hulls.StarbaseTemplates...) {
		hull := hulls[design.Hull]
		if len(design.Slots) != len(hull.Slots) {
			t.Errorf("%s: %d slots, hull has %d", design.Name, len(design.Slots), len(hull.Slots))
			continue
		}
		for n, s := range design.Slots {
			if s.Count > 0 && (s.Category&hull.Slots[n].Categories == 0 || s.Count > hull.Slots[n].Max) {
				t.Errorf("%s: slot %d does not fit", design.Name, n)
			}
		}
	}
}

func TestSeedTable(t *testing.T) {
	seeds := load(t).Rules.RandomSeedValues
	seen, largest := map[int16]bool{}, int16(0)
	for _, s := range seeds {
		if s%2 == 0 {
			t.Errorf("%d is even", s)
		}
		seen[s] = true
		largest = max(largest, s)
	}
	if len(seeds) != 128 || len(seen) != 128 || largest != 727 || !reflect.DeepEqual(seeds[:4], []int16{3, 5, 7, 11}) {
		t.Errorf("%d values, %d different, largest %d, first %v", len(seeds), len(seen), largest, seeds[:4])
	}
}

func TestConstantBits(t *testing.T) {
	c := load(t).Rules.Constants
	if got := c["fuel_per_kt"].Bits; got != 0x3f40624dd2f1a9fc {
		t.Errorf("fuel_per_kt %x", got)
	}
	if got := c["resources_tenth"].Bits; got != 0x3fb999999999999a {
		t.Errorf("resources_tenth %x", got)
	}
}

// Every slot of every hull has a picture that shows what it takes.
func TestEmptySlotCategories(t *testing.T) {
	d := load(t)
	known := d.EmptySlotCategories()
	for _, hull := range append(slices.Clone(d.Hulls.Ships), d.Hulls.Starbases...) {
		for n, slot := range hull.Slots {
			if slot.Categories != 0 && !slices.Contains(known, slot.Categories) {
				t.Errorf("slot %d of %s takes %#x", n, hull.Name, slot.Categories)
			}
		}
	}
	if len(known) != 21 {
		t.Error(len(known), "pictures")
	}
}
