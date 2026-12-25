package newgame

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// DefinitionError tells the line of a definition file that is wrong, from 1. Message is the number of the text that
// the original shows.
type DefinitionError struct {
	Line, Message int
	Reason        string
}

func (e *DefinitionError) Error() string {
	return fmt.Sprintf("newgame: line %d of the definition file: %s", e.Line, e.Reason)
}

// The texts of the original about a definition file.
const (
	msgTooLarge     = 5
	msgTitle        = 6
	msgUniverse     = 7
	msgOptions      = 8
	msgPlayerCount  = 9
	msgBadPlayer    = 10
	msgBadCondition = 11
	msgTooShort     = 12
)

// definition reads the lines of a definition file.
type definition struct {
	rest []byte
	line int
}

// next gives the next line without the spaces before it. Behind the end all lines are empty.
func (d *definition) next() string {
	d.line++
	text := bytes.TrimLeft(d.rest, " ")
	n := bytes.IndexAny(text, "\r\n\x00")
	if n < 0 {
		d.rest = nil
		return string(text)
	}
	d.rest = text[n+1:]
	if text[n] == '\r' && len(d.rest) > 0 && d.rest[0] == '\n' {
		d.rest = d.rest[1:]
	}
	return string(text[:n])
}

func (d *definition) ended() bool { return len(d.rest) == 0 }

func (d *definition) wrong(message int, reason string) error {
	return &DefinitionError{d.line, message, reason}
}

// tooShort is the error for a file that ends with this line.
func (d *definition) tooShort() error { return d.wrong(msgTooShort, "the file ends too early") }

// parseNumbers reads at most so many decimal numbers with spaces between them; ok is false at any other character.
// What follows the last wanted number is not looked at. Numbers wrap at 32 bits.
func parseNumbers(text string, most int) (numbers []int32, ok bool) {
	number, open := int32(0), false
	for _, c := range []byte(text) {
		switch {
		case len(numbers) == most:
			return numbers, true
		case c >= '0' && c <= '9':
			number, open = number*10+int32(c-'0'), true
		case c != ' ':
			return nil, false
		case open:
			numbers, number, open = append(numbers, number), 0, false
		}
	}
	if open {
		numbers = append(numbers, number)
	}
	return numbers, true
}

// ParseDefinition reads a definition file, from which a host makes a game without questions. readRace gives the
// content of the race files it names. A seed in the file starts rnd, else rnd goes on; it draws what the file leaves
// open. seed is 0 when there is none.
func ParseDefinition(text []byte, readRace func(name string) ([]byte, error), data *gamedata.Data, rnd *engine.Random) (s Settings, races []engine.Player, seed uint32, err error) {
	const tooManyBytes, longestTitle = 16000, 31
	fail := func(err error) (Settings, []engine.Player, uint32, error) { return Settings{}, nil, 0, err }
	d := &definition{rest: text}
	if len(text) >= tooManyBytes {
		return fail(d.wrong(msgTooLarge, "the file is too large"))
	}
	if s.Name = d.next(); s.Name == "" || len(s.Name) > longestTitle {
		return fail(d.wrong(msgTitle, "the name of the game must have 1 to 31 characters"))
	}
	if d.ended() {
		return fail(d.tooShort())
	}
	if seed, err = d.readUniverse(&s, data, rnd); err != nil {
		return fail(err)
	}
	if d.ended() {
		return fail(d.tooShort())
	}
	if err = d.readOptions(&s); err != nil {
		return fail(err)
	}
	count, _ := parseNumbers(d.next(), 1)
	if len(count) < 1 || count[0] < 1 || count[0] > engine.MaxPlayers {
		return fail(d.wrong(msgPlayerCount, "the number of players must be 1 to 16"))
	}
	if d.ended() {
		return fail(d.tooShort())
	}
	if races, err = d.readPlayers(int(count[0]), readRace, data, rnd); err != nil {
		return fail(err)
	}
	if err = d.readVictory(&s); err != nil {
		return fail(err)
	}
	const extension = ".xy"
	if s.FileName = d.next(); len(s.FileName) > len(extension) {
		s.FileName = strings.TrimSuffix(s.FileName, extension)
	}
	if err = checkRaces(races, data, rnd); err != nil {
		return fail(err)
	}
	makeNamesDifferent(races, false, data, rnd)
	makeEmblemsDifferent(races, false, rnd)
	return s, races, seed, nil
}

// readUniverse reads the size, the density and the distance of the universe, and a random seed.
func (d *definition) readUniverse(s *Settings, data *gamedata.Data, rnd *engine.Random) (seed uint32, err error) {
	numbers, ok := parseNumbers(d.next(), 4)
	for n, most := range [...]uint32{4, 3, 3} {
		ok = ok && (n >= len(numbers) || uint32(numbers[n]) <= most)
	}
	if !ok {
		return 0, d.wrong(msgUniverse, "wanted are the size 0 to 4, the density and the distance 0 to 3, and a seed")
	}
	for n, field := range [...]*uint16{&s.UniverseSize, &s.PlanetDensity, &s.StartingDistance} {
		if n < len(numbers) {
			*field = uint16(numbers[n])
		}
	}
	if len(numbers) == 4 {
		seed = uint32(numbers[3])
		rnd.Seed(seed, data.Rules.RandomSeedValues)
	}
	return seed, nil
}

// readOptions reads up to seven options, 0 or 1 each.
func (d *definition) readOptions(s *Settings) error {
	options := [...]uint16{engine.GameMaximumMinerals, engine.GameSlowTech, engine.GameFastStart, engine.GameNoRandomEvents, engine.GameComputersAllied, engine.GamePublicScores, engine.GameHighClumps}
	numbers, ok := parseNumbers(d.next(), len(options))
	for n, number := range numbers {
		switch number {
		case 0:
		case 1:
			s.Options |= options[n]
		default:
			ok = false
		}
	}
	if !ok {
		return d.wrong(msgOptions, "wanted are up to seven numbers 0 or 1")
	}
	return nil
}

func (d *definition) readPlayers(count int, readRace func(name string) ([]byte, error), data *gamedata.Data, rnd *engine.Random) ([]engine.Player, error) {
	races := make([]engine.Player, count)
	var chosen engine.Player // the race of the last file
	for n := range races {
		line := d.next()
		if d.ended() {
			return nil, d.tooShort()
		}
		if n > 0 && strings.HasPrefix(line, "#") {
			race, ok := computerPlayer(line[1:], data, rnd)
			if !ok {
				return nil, d.wrong(msgBadPlayer, "a computer player is #race level, race 0 to 4 and level 0 to 6")
			}
			races[n] = race
			continue
		}
		file, err := readRace(line)
		if err != nil {
			return nil, d.wrong(msgBadPlayer, err.Error())
		}
		race, message, err := files.ReadRace(file, data.Rules.RandomSeedValues)
		switch {
		case err == nil:
			chosen = race
		case message != files.MsgNotAGame:
			return nil, d.wrong(msgBadPlayer, err.Error())
		} // QUIRK: a file of another version counts as read; the player gets the race of the file before
		if !RaceCounts(&chosen) { // or there is no file before
			return nil, d.wrong(msgBadPlayer, "the race file is damaged")
		}
		races[n] = chosen
	}
	return races, nil
}

// computerPlayer makes a computer player from its race and level, 0 for a random one.
// QUIRK: the original swaps the two limits: race 5 is refused, and levels 5 and 6 pass, whose races are those of the
// next kinds.
func computerPlayer(text string, data *gamedata.Data, rnd *engine.Random) (p engine.Player, ok bool) {
	const mostRace, mostLevel, kinds, levels = 4, 6, 6, 4
	numbers, _ := parseNumbers(text, 2)
	if len(numbers) < 2 {
		return p, false
	}
	kind, level := int(int16(numbers[0])), int(int16(numbers[1]))
	if kind < 0 || kind > mostRace || level < 0 || level > mostLevel {
		return p, false
	}
	if level--; level < 0 {
		level = int(rnd.Below(levels))
	}
	if kind--; kind < 0 {
		kind = int(rnd.Below(kinds))
	}
	from := kind*levels + level
	if from >= kinds*levels {
		return p, false // the original takes what is behind its table
	}
	p = ComputerRace(from/levels, from%levels, data)
	p.StatusFlags = p.StatusFlags&^(engine.PlayerAIKindMask|engine.PlayerAILevelMask) |
		uint8(kind)<<engine.PlayerAIKindShift | uint8(level)<<engine.PlayerAILevelShift
	return p, true
}

// readVictory reads the conditions of victory, one on each line: 0, or 1 with its value. The second line has two
// values; the last one says how many conditions must be met, and after how many years.
func (d *definition) readVictory(s *Settings) error {
	const techLine, lastLine, leastFields, mostFields, mostNeeded = 1, 7, 2, 6, 7
	for n, c := range [...]struct {
		condition         int
		step, least, most int32
	}{{engine.ConditionPlanets, 5, 20, 100}, {engine.ConditionTechLevel, 1, 8, 26}, {engine.ConditionScore, 1000, 1000, 20000}, {engine.ConditionSecondPlace, 10, 20, 300},
		{engine.ConditionCapacity, 10, 10, 500}, {engine.ConditionCapitals, 10, 10, 300}, {engine.ConditionHighest, 10, 30, 900}, {engine.ConditionYears, 10, 30, 500}} {
		wanted, mostFirst := 2, uint32(1)
		switch n {
		case techLine:
			wanted = 3
		case lastLine:
			mostFirst = mostNeeded
		}
		v, _ := parseNumbers(d.next(), wanted)
		if d.ended() {
			return d.tooShort()
		}
		if len(v) > 0 && v[0] == 0 {
			continue
		}
		if len(v) < wanted || uint32(v[0]) > mostFirst || v[1] < c.least || v[1] > c.most || n == techLine && (v[2] < leastFields || v[2] > mostFields) {
			return d.wrong(msgBadCondition, "a bad condition of victory")
		}
		if n == lastLine {
			s.SetVictory(engine.ConditionsNeeded, int16(v[0]))
		} else {
			s.EnableVictory(c.condition, true)
		}
		s.SetVictory(c.condition, int16((v[1]-c.least)/c.step))
		if n == techLine {
			s.EnableVictory(engine.ConditionTechFields, true)
			s.SetVictory(engine.ConditionTechFields, int16(v[2]-leastFields))
		}
	}
	return nil
}
