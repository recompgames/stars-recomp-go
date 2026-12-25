package files

import "github.com/recompgames/stars-recomp-go/gamedata"

// Hull is what the files need to know of a hull.
type Hull struct {
	Name    string
	Picture uint16 // the first of four
}

// Tables are the tables of the original program that the files depend on. They
// come from the player's copy of it.
type Tables struct {
	Data          *gamedata.Data // goes into the games that are read; without it the designs get no mass and cost
	Seeds         Seeds
	Hulls         []Hull // 32 ship hulls and 5 starbase hulls, by number
	MessageValues []int  // how many values a message has, by its id
}

// NewTables takes the tables from the player's copy of the program.
func NewTables(d *gamedata.Data) *Tables {
	t := &Tables{Data: d, Seeds: d.Rules.RandomSeedValues}
	for _, hulls := range [...][]gamedata.Hull{d.Hulls.Ships, d.Hulls.Starbases} {
		for _, h := range hulls {
			t.Hulls = append(t.Hulls, Hull{h.Name, uint16(h.Picture)})
		}
	}
	for n := 0; n < messageCount; n++ {
		t.MessageValues = append(t.MessageValues, d.MessageValueCount(n))
	}
	return t
}

const messageCount = 385
