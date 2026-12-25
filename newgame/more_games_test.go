package newgame

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/turn"
)

// testRace makes the races for the games of gameCase: 0 to 29 are Humanoids with another primary trait, use of the
// spare points and lesser traits, 30 is the random one.
func testRace(n int, data *gamedata.Data) engine.Player {
	if n == 30 {
		return StandardRace(6, data)
	}
	p := StandardRace(0, data)
	p.Attrs[engine.RaceAttrPrimaryTrait], p.Attrs[engine.RaceAttrSparePoints] = int8(n%10), int8(n*3%7)
	p.TraitBits = [...]uint32{0, 1<<0 | 1<<2 | 1<<8 | 1<<11 | 1<<29, 1<<2 | 1<<9 | 1<<12}[n/10]
	switch n / 10 {
	case 1:
		clear(p.Attrs[engine.RaceAttrResearchCosts:][:engine.TechFields])
	case 2:
		p.EnvLow[2], p.EnvCenter[2], p.EnvHigh[2] = -1, -1, -1
	}
	for engine.RacePoints(&p, data) < 0 && p.GrowthRate > 1 {
		p.GrowthRate--
	}
	return p
}

// gameCase is the definition file of a game that makes use of all settings.
func gameCase(c int) string {
	players := 1 + c*5%16
	var options []string
	for bit := range 7 {
		options = append(options, fmt.Sprint(c*37>>bit&1))
	}
	lines := []string{fmt.Sprintf("Case %d", c), fmt.Sprintf("%d %d %d %d", c%5, c%4, c/4%4, 1000+7*c), strings.Join(options, " "), fmt.Sprint(players)}
	for p := range players {
		if p > 0 && (c+p)%4 == 3 {
			lines = append(lines, fmt.Sprintf("#%d %d", (c+p)%5, p%5))
		} else {
			lines = append(lines, fmt.Sprintf("R%d.R1", (c*3+p)%31))
		}
	}
	victory := []string{"1 60", "1 22 4", "1 11000", "1 100", "1 100", "1 100", "1 100", "3 50"}
	if c%2 != 0 {
		victory = strings.Fields("0 0 0 0 0 0 0 0")
	}
	return strings.Join(append(append(lines, victory...), "GOLD.xy"), "\r\n") + "\r\n"
}

// gameSum is a check sum over the places and names of the planets, and the records of the other files.
func gameSum(t *testing.T, universe []byte, all [][]byte, tables *files.Tables) uint32 {
	t.Helper()
	sum := crc32.NewIEEE()
	u, _, err := files.ReadUniverse(universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(sum, u.Header, u.Positions, u.PlanetNames)
	for _, file := range all {
		blocks, _, err := files.ReadAll(file, tables.Seeds)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range blocks {
			if b.Type != 8 { // the header has a salt from the clock
				sum.Write([]byte{b.Type})
				sum.Write(b.Data)
			}
		}
	}
	return sum.Sum32()
}

// gameSums are the check sums over the files, and the state of the generator, that the
// original made from gameCase.
var gameSums = [...]struct {
	sum  uint32
	a, b int32
}{
	{0x5189c254, 1588075885, 765986461}, {0xd936bee7, 1212503629, 471924695}, {0x25260cbe, 1887532163, 1877153468}, {0x56be9149, 1133277608, 506584231},
	{0x6d60c134, 1268804908, 295190524}, {0x13198fcf, 115771261, 424559314}, {0xd3076046, 2076887273, 786827692}, {0x1ebabc48, 376405429, 358527183},
	{0x9d4e8576, 411496848, 789974959}, {0xe4492f79, 1610627074, 1920888796}, {0x874f0a3e, 1532455053, 1868133745}, {0x69cab1b5, 1648410020, 2049131971},
	{0x21f6539b, 142254661, 1303422252}, {0x0a7266c4, 701120584, 896478946}, {0x6c6c04f3, 1170050421, 533942716}, {0x5c608be9, 530607890, 776274471},
	{0x8b223e0d, 1182151387, 1865274565}, {0x3ee565be, 680059881, 227293003}, {0x6d5ac0d5, 1794384789, 725330886}, {0x9c9e9c25, 1516207250, 648373850},
	{0x021c8493, 2083202985, 1407225381}, {0xfbde03de, 1591869818, 1309258175}, {0xf9015134, 1895574143, 1712846152}, {0x6be8041d, 1097782559, 445228461},
	{0x3919cd36, 384755533, 1614135959}, {0xd5d8952c, 18172426, 844976726}, {0x15e0d979, 1628887048, 1477886856}, {0x419cdc7f, 950635896, 1170948407},
	{0xb3c9831b, 1929285199, 1759507352}, {0xa7198955, 2051616490, 319633405}, {0xc3489fc8, 1962508421, 1589409305}, {0xfbb173d0, 1436395818, 1558463453},
	{0x8c503494, 1371515272, 76596479}, {0x319445e1, 1002457113, 2095247305}, {0xee246a29, 959116579, 861942641}, {0xd4b62d29, 1731653455, 1400588263},
	{0xde07a582, 463492896, 582761583}, {0xd6cd00cf, 1629037401, 241517226}, {0x92b014dc, 75169074, 624305703}, {0x9bc2d1dd, 1071452796, 1654188682},
	{0x17f187e8, 200561480, 1751392017}, {0x12ce5dc8, 504897547, 539756391}, {0x1328aefe, 1756190658, 278270977}, {0x58995d62, 113825418, 280910078},
	{0x9faa9d4d, 686946678, 1993739654}, {0x5d9b68c8, 25009577, 1594865690}, {0x932ca332, 951531656, 1117933495}, {0x1bfdc561, 665476945, 1515317914},
	{0xe425712e, 767577083, 721310018}, {0x0a1c5c2e, 2111245828, 521167638}, {0x6923049c, 807883997, 1947202732}, {0x04ab629e, 34267914, 268795822},
	{0xa0eaa610, 43006893, 354191367}, {0xaefd750c, 577738706, 1288349941}, {0xa22dc7d7, 458278221, 533033460}, {0x175b671e, 949860344, 1606872763},
	{0x8f733284, 1667228366, 489115583}, {0x5cb88bb5, 757958740, 169012921}, {0xb76fcd37, 2085181572, 44117159}, {0x993bf4a5, 167055248, 1337366762},
}

func TestCreationWithAllSettings(t *testing.T) {
	data := gameData(t)
	tables := files.NewTables(data)
	readRace := func(name string) ([]byte, error) {
		var n int
		_, err := fmt.Sscanf(name, "R%d.R1", &n)
		return files.WriteRace(files.NewHeader(files.KindRace, 0, 0, files.Nobody, 0, 0, 0), testRace(n, data), tables.Seeds), err
	}
	for c := range 60 {
		t.Run(fmt.Sprint(c), func(t *testing.T) {
			t.Parallel()
			var rnd engine.Random
			s, races, _, err := ParseDefinition([]byte(gameCase(c)), readRace, data, &rnd)
			if err != nil {
				t.Fatal(err)
			}
			g, err := Create(s, races, data, &rnd, 2353495552)
			if err != nil {
				t.Fatal(err)
			}
			r := turn.FirstFiles(g, tables, turn.Options{})
			check(t, "generator", g.Random, engine.Random{A: gameSums[c].a, B: gameSums[c].b})
			check(t, "check sum", gameSum(t, r.Universe, append([][]byte{r.Host}, r.Turns...), tables), gameSums[c].sum)
		})
	}
}

// TestRandomRaces and TestChooseOpponents compare the check sums over many results, and over the generator after
// each, with those of the original's functions for the same seeds. The bytes behind the end of a name count as 0.
func TestRandomRaces(t *testing.T) {
	data := gameData(t)
	sums := [...]string{"0adc9c45", "8d1df3a7", "77a5106f", "f8d33e7f"}
	for part := range sums {
		t.Run(fmt.Sprint(part), func(t *testing.T) {
			t.Parallel()
			const seeds = 75
			sum := crc32.NewIEEE()
			for s := uint32(part * seeds); s < uint32(part+1)*seeds; s++ {
				rnd := seeded(data, s*7919)
				p := StandardRace(int(s%7), data)
				randomizeRace(&p, data, &rnd)
				binary.Write(sum, binary.LittleEndian, &p)
				binary.Write(sum, binary.LittleEndian, &rnd)
			}
			check(t, "check sum", fmt.Sprintf("%08x", sum.Sum32()), sums[part])
		})
	}
}

func TestChooseOpponents(t *testing.T) {
	data := gameData(t)
	sum := crc32.NewIEEE()
	for s := range uint32(4000) {
		rnd := seeded(data, s*7919)
		choices := ChooseOpponents(uint16(s%5), int(s/5%4), &rnd)
		record := make([]byte, 17)
		record[0] = uint8(len(choices))
		for n, c := range choices[1:] {
			record[n+2] = uint8(c.Level<<5 | c.Number<<2 | 3)
		}
		sum.Write(record)
		binary.Write(sum, binary.LittleEndian, &rnd)
	}
	check(t, "check sum", fmt.Sprintf("%08x", sum.Sum32()), "40cfbaa7")
}
