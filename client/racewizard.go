package client

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/newgame"
)

// The predefined races of the first page; behind them there is only the player's own one.
const (
	StandardRaces = 7 // the last one is the random race
	RandomRace    = StandardRaces - 1
	CustomRace    = StandardRaces
)

// Pictures is the number of pictures that a race can have.
const Pictures = 32

// Limits of the environment page.
const (
	fullRange     = 100
	narrowest     = 20
	highestGrowth = 20
	freshLow      = 20 // when the race is not immune any more
	freshHigh     = 80
)

// Immune is what all three values of an axis are when the race is immune to it.
const Immune = -1

// RaceWizard changes a race within the rules of the original's race wizard (ui.md section 3).
type RaceWizard struct {
	Race     engine.Player
	Password string // as it is typed; TakePassword puts it into the race

	data *gamedata.Data
}

// NewRaceWizard starts with a race.
func NewRaceWizard(race engine.Player, data *gamedata.Data) *RaceWizard {
	return &RaceWizard{Race: race, data: data}
}

// Points are the advantage points that are left.
func (w *RaceWizard) Points() int { return int(engine.RacePoints(&w.Race, w.data)) }

// CanSave tells whether the race may be saved: not with fewer than 0 points.
func (w *RaceWizard) CanSave() bool { return w.Points() >= 0 }

// Attribute is one of the numbers of a race, engine.RaceAttr….
func (w *RaceWizard) Attribute(n int) int { return int(w.Race.Attrs[n]) }

// Set changes a number of the race; it stays between its limits. It tells whether something has changed.
func (w *RaceWizard) Set(attribute, value int) bool {
	before := w.Race.Attrs[attribute]
	w.Race.SetAttr(attribute, int16(value), w.data)
	return w.Race.Attrs[attribute] != before
}

// SetPrimaryTrait gives the race another primary trait. A race that lives in starbases has no factories and mines:
// they go back to the usual values.
func (w *RaceWizard) SetPrimaryTrait(n int) {
	const usual, usualMineCost = 10, 5
	w.Set(engine.RaceAttrPrimaryTrait, n)
	if !w.Race.LivesInStarbases() {
		return
	}
	for a := engine.RaceAttrFactoryOutput; a <= engine.RaceAttrMinesOperated; a++ {
		w.Set(a, usual)
	}
	w.Set(engine.RaceAttrMineCost, usualMineCost)
	w.Race.SetTrait(engine.LesserLightFactories, false)
}

// IsImmune tells whether the race can live with every value of an axis.
func (w *RaceWizard) IsImmune(axis int) bool { return w.Race.EnvHigh[axis] < 0 }

// SetImmune makes the race immune to an axis, or gives it a range in the middle.
func (w *RaceWizard) SetImmune(axis int, on bool) {
	r := &w.Race
	if on {
		r.EnvLow[axis], r.EnvCenter[axis], r.EnvHigh[axis] = Immune, Immune, Immune
		return
	}
	w.setRange(axis, freshLow, freshHigh)
}

// setRange puts the best value into the middle.
func (w *RaceWizard) setRange(axis, low, high int) {
	r := &w.Race
	r.EnvLow[axis], r.EnvHigh[axis], r.EnvCenter[axis] = int8(low), int8(high), int8((high-low)/2+low)
}

// ChangeRange moves the range of an axis and makes it wider at both ends. It stays between 0 and 100 and at least 20
// wide.
func (w *RaceWizard) ChangeRange(axis, move, widen int) {
	if w.IsImmune(axis) {
		return
	}
	low, high := int(w.Race.EnvLow[axis])-widen+move, int(w.Race.EnvHigh[axis])+move+widen
	if high > fullRange {
		low, high = low+fullRange-high, fullRange
	}
	if low < 0 {
		low, high = 0, min(high-low, fullRange)
	}
	if high-low < narrowest {
		missing := (narrowest - (high - low)) >> 1
		low, high = low-missing, high+missing
	}
	w.setRange(axis, low, high)
}

// DragRange puts the middle of the range as near to a value as the limits allow; the width stays. A range of an odd
// width loses one.
func (w *RaceWizard) DragRange(axis, center int) {
	if w.IsImmune(axis) {
		return
	}
	half := int(w.Race.EnvHigh[axis]-w.Race.EnvLow[axis]) / 2
	center = max(half, min(center, fullRange-half))
	if int(w.Race.EnvHigh[axis])-half != center {
		w.setRange(axis, center-half, center+half)
	}
}

// ChangeGrowth changes the growth rate, which stays between 1 and 20.
func (w *RaceWizard) ChangeGrowth(by int) {
	w.Race.GrowthRate = int8(max(1, min(int(w.Race.GrowthRate)+by, highestGrowth)))
}

// Texts about the planets on which a race can live.
const (
	textOneIn      = 387
	textAllPlanets = 388
	textNearlyAll  = 389
)

// PlanetOdds tells which text says how many planets the race can live on, and the number in it: one in so many.
func (w *RaceWizard) PlanetOdds() (text, oneIn int) {
	const every = 1000000 // hundred for each axis
	chances := int32(1)
	for axis := range w.Race.EnvLow {
		chances = w.chances(axis, chances)
	}
	chances = max(chances, 1)
	oneIn = int((chances/2 + every) / chances)
	switch {
	case oneIn != 1:
		return textOneIn, oneIn
	case chances == every:
		return textAllPlanets, oneIn
	}
	return textNearlyAll, oneIn
}

// chances multiplies by the planets of 100 that have a good value on an axis. The values near the ends of the first two
// axes are rare.
func (w *RaceWizard) chances(axis int, before int32) int32 {
	const radiation, rare, weights = 2, 10, 9
	low, high := int32(w.Race.EnvLow[axis]), int32(w.Race.EnvHigh[axis])
	if high < 0 || high-low == fullRange {
		return before * fullRange
	}
	if axis == radiation {
		return before * (high - low)
	}
	sum := int32(0)
	for v := low; v <= high; v++ {
		sum += min(v, rare, fullRange-v)
	}
	return sum * before / weights
}

// Picture is the number of the picture, 0 to 31.
func (w *RaceWizard) Picture() int { return int(w.Race.Picture()) }

// SetPicture gives the race a picture; the number goes on at the other end.
func (w *RaceWizard) SetPicture(n int) {
	n = (n%Pictures + Pictures) % Pictures
	w.Race.RecordFlags = w.Race.RecordFlags&(1<<engine.PlayerPictureShift-1) | uint8(n)<<engine.PlayerPictureShift
}

// Standard tells which of the predefined races this one is, or CustomRace. The picture and the names do not matter.
func (w *RaceWizard) Standard() int {
	for n := range StandardRaces {
		s := newgame.StandardRace(n, w.data)
		s.RecordFlags = s.RecordFlags&(1<<engine.PlayerPictureShift-1) | w.Race.RecordFlags&^(1<<engine.PlayerPictureShift-1)
		s.Name, s.PluralName = w.Race.Name, w.Race.PluralName
		if s == w.Race {
			return n
		}
	}
	return CustomRace
}

// Take makes the race one of the predefined ones; only the picture and the names stay. CustomRace changes nothing.
func (w *RaceWizard) Take(standard int) {
	if standard == CustomRace {
		return
	}
	name, plural, picture := w.Race.Name, w.Race.PluralName, w.Picture()
	w.Race = newgame.StandardRace(standard, w.data)
	w.Race.Name, w.Race.PluralName = name, plural
	w.SetPicture(picture)
}

// Of gives the points of another race with the rules of this wizard: the first page shows them before it is taken.
func (w *RaceWizard) Of(standard int) (race engine.Player, points int) {
	race = w.Race
	if standard != CustomRace {
		race = newgame.StandardRace(standard, w.data)
	}
	return race, int(engine.RacePoints(&race, w.data))
}

// SetNames stores the names, at most 15 characters each.
func (w *RaceWizard) SetNames(name, plural string) {
	w.Race.Name, w.Race.PluralName = raceName(name), raceName(plural)
}

func raceName(s string) (t engine.Text32) {
	const longest = 15
	copy(t[:longest], Bytes(s))
	return t
}

// Bytes is a text as the original has it: one byte for each character.
func Bytes(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			r = '?'
		}
		out = append(out, byte(r))
	}
	return out
}

// IsStandardName tells whether a name is that of a predefined race, so that it changes with the choice of a race.
func (w *RaceWizard) IsStandardName(name string) bool {
	for n := range StandardRaces {
		if newgame.StandardRace(n, w.data).Name == raceName(name) {
			return true
		}
	}
	return false
}

// TakePassword puts the typed password into the race.
func (w *RaceWizard) TakePassword() { w.Race.Password = engine.PasswordHash(Bytes(w.Password)) }

// File is the race as a file.
func (w *RaceWizard) File(tables *files.Tables, salt uint16) []byte {
	return files.WriteRace(files.NewHeader(files.KindRace, 0, 0, files.Nobody, salt, 0, 0), w.Race, tables.Seeds)
}

// OpenRace reads a race file. message is the text that says what is wrong with it.
func OpenRace(data []byte, tables *files.Tables) (race engine.Player, message int, err error) {
	race, message, err = files.ReadRace(data, tables.Seeds)
	if err == nil && !newgame.RaceCounts(&race) {
		return race, files.MsgDamaged, files.ErrNoRace
	}
	return race, message, err
}
