package ai

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// cleanWaypoint takes out of a waypoint what the original leaves there by chance (GOLDEN_GAMES.md): the bits 13 to 15
// of its flags, and the orders of a task that has none. It writes there what its stack held.
func cleanWaypoint(b []byte) []byte {
	const flagsAt, ordersAt, unused = 6, 8, engine.WaypointKeepsPlace | 0xc000
	b = append(bytes.Clone(b), make([]byte, max(0, ordersAt-len(b)))...)
	w := engine.Waypoint{Flags: binary.LittleEndian.Uint16(b[flagsAt:]) &^ unused}
	binary.LittleEndian.PutUint16(b[flagsAt:], w.Flags)
	switch w.Task() {
	case engine.TaskLayMines: // the years, twice; kind 5 leaves the words behind them as they are
		return bytes.TrimRight(b[:min(len(b), ordersAt+4)], "\x00")
	case engine.TaskTransport, engine.TaskPatrol, engine.TaskTransfer:
		return bytes.TrimRight(b, "\x00")
	}
	return b[:ordersAt]
}

func cleanOrder(o files.Order) files.Order {
	const idsOfWaypoint = 4
	switch {
	case o.Kind == files.OrderAddWaypoint || o.Kind == files.OrderChangeWaypoint:
		o.Data = append(bytes.Clone(o.Data[:idsOfWaypoint]), cleanWaypoint(o.Data[idsOfWaypoint:])...)
	case o.Kind == files.OrderDesign: // the high bits of the slot
		o.Data = bytes.Clone(o.Data)
		o.Data[1] &= 31
	}
	return o
}

// playedYear is what one computer player did in a year, compared with the original.
type playedYear struct {
	orders, history, random string // what is different, "" for nothing
	kind                    uint8
	err                     error
}

func compareOrders(want, have []files.Order) string {
	for n := range max(len(want), len(have)) {
		switch {
		case n >= len(have):
			return fmt.Sprintf("order %d of %d is missing: kind %d % x", n, len(want), want[n].Kind, want[n].Data)
		case n >= len(want):
			return fmt.Sprintf("order %d is one too many: kind %d % x", n, have[n].Kind, have[n].Data)
		}
		a, b := cleanOrder(want[n]), cleanOrder(have[n])
		if a.Kind != b.Kind || !bytes.Equal(a.Data, b.Data) {
			return fmt.Sprintf("order %d of %d:\nhave %d % x\nwant %d % x", n, len(want), b.Kind, b.Data, a.Kind, a.Data)
		}
	}
	return ""
}

// clearMark is for the one place where the notes of player 5 of ai_all differ, in year 48: exploreByPacket marks the planet that
// a variable without a value names, which in this one turn was not 280 but 4 (GOLDEN_GAMES.md).
func clearMark(notes []byte) []byte {
	notes = bytes.Clone(notes)
	for _, planet := range []int{4, 280} {
		notes[2+2*planet] = 0
	}
	return notes
}

// cleanNotes takes the ids behind the fleets of a freight hub out of the notes of a computer player: the memory for
// the notes is not cleared, so they can hold anything. In kinds 4 and 5 the notes are something else.
func cleanNotes(b []byte) []byte {
	b = bytes.Clone(b)
	for at := hubsAt; at+hubSize <= len(b); at += hubSize {
		clear(b[at+fleetsOfHubs+2*int(le.Uint16(b[at+2:])) : at+hubSize])
	}
	return b
}

func compareHistories(want, have []byte, tables *files.Tables, cleanNotes func([]byte) []byte) string {
	const header, notes = 8, 41
	a, _, errA := files.ReadAll(want, tables.Seeds)
	b, _, errB := files.ReadAll(have, tables.Seeds)
	if errA != nil || errB != nil || len(a) != len(b) {
		return fmt.Sprintf("%d blocks, want %d; %v %v", len(b), len(a), errA, errB)
	}
	for n := range a {
		if cleanNotes != nil && a[n].Type == notes && b[n].Type == notes {
			a[n].Data, b[n].Data = cleanNotes(a[n].Data), cleanNotes(b[n].Data)
		}
		if a[n].Type != b[n].Type || a[n].Type != header && !bytes.Equal(a[n].Data, b[n].Data) {
			return fmt.Sprintf("block %d:\nhave %d % x\nwant %d % x", n, b[n].Type, b[n].Data, a[n].Type, a[n].Data)
		}
	}
	return ""
}

// goldenGame is a game that the original played, with the state of its generator after each computer player.
type goldenGame struct {
	folder string
	before map[int]engine.Random    // by year
	after  map[[2]int]engine.Random // by year and player
	tables *files.Tables
	once   sync.Once
	played map[[2]int]playedYear // by year and player
}

func openGoldenGame(t *testing.T, name string) *goldenGame {
	t.Helper()
	g := &goldenGame{
		folder: filepath.Join(os.Getenv("STARS_DECOMP"), "tests", "golden", name),
		before: map[int]engine.Random{}, after: map[[2]int]engine.Random{}, tables: files.NewTables(gameData(t)),
	}
	number := func(text string) int {
		n, err := strconv.Atoi(text)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	read := func(file string, use func(row []string)) {
		data, err := os.ReadFile(filepath.Join(g.folder, file))
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(data)) {
			if row := strings.Fields(line); row[0] != "year" {
				use(row)
			}
		}
	}
	read("state.tsv", func(row []string) {
		g.before[number(row[0])] = engine.Random{A: int32(number(row[5])), B: int32(number(row[6]))}
	})
	read("stages.tsv", func(row []string) {
		if row[1] == "ai" {
			g.after[[2]int{number(row[0]), number(row[2])}] = engine.Random{A: int32(number(row[4])), B: int32(number(row[5]))}
		}
	})
	return g
}

func (g *goldenGame) read(year int, kind string) []byte {
	data, _ := os.ReadFile(filepath.Join(g.folder, fmt.Sprintf("year_%d", year), "GOLD."+kind))
	return data
}

// playAll plays all turns in one session, as the original did.
func (g *goldenGame) playAll() {
	g.played = map[[2]int]playedYear{}
	s := new(Session)
	for year := range len(g.before) {
		for player := range engine.MaxPlayers {
			if _, played := g.after[[2]int{year, player}]; played {
				result, kind, err := g.play(s, year, player)
				result.kind, result.err = kind, err
				g.played[[2]int{year, player}] = result
			}
		}
	}
}

// play plays a player's turn of a year from the original's files, with the generator as the player before left it.
func (g *goldenGame) play(s *Session, year, player int) (result playedYear, kind uint8, err error) {
	defer func() {
		if r := recover(); r != nil {
			result.orders = fmt.Sprintf("panic: %v", r)
		}
	}()
	file := func(year int, kind string) []byte { return g.read(year, fmt.Sprint(kind, player+1)) }
	universe, _, err := files.ReadUniverse(g.read(year, "XY"), g.tables)
	if err != nil {
		return result, 0, err
	}
	host, _, err := files.ReadHost(g.read(year, "HST"), universe, g.tables)
	if err != nil {
		return result, 0, err
	}
	kind = host.Players[player].AIKind()
	host.Random = g.before[year]
	for other := range player {
		if state, ok := g.after[[2]int{year, other}]; ok {
			host.Random = state
		}
	}
	players := make([]Files, host.Header.PlayerCount)
	for n := range players {
		players[n].Orders = []byte{}
	}
	players[player] = Files{Turn: file(year, "M"), History: file(year-1, "H")}
	if err := s.RunComputerPlayers(host, g.tables, players, 0); err != nil {
		return result, kind, err
	}
	logOf := func(data []byte) []files.Order {
		want := files.Want{Player: player, GameID: host.Header.GameID, Turn: host.Header.Turn, Tag: host.Header.Flags81 >> 1 & 7}
		orders, _, readErr := files.ReadOrders(data, want, g.tables)
		if readErr != nil {
			err = readErr
			return nil
		}
		return orders.Log
	}
	result.orders = compareOrders(logOf(file(year, "X")), logOf(players[player].Orders))
	var clean func([]byte) []byte
	if kind != 4 && kind != 5 {
		clean = cleanNotes
	} else if filepath.Base(g.folder) == "ai_all" && year == 48 && player == 4 {
		clean = clearMark
	}
	result.history = compareHistories(file(year, "H"), players[player].History, g.tables, clean)
	if want := g.after[[2]int{year, player}]; host.Random != want {
		result.random = fmt.Sprintf("generator %v, want %v", host.Random, want)
	}
	return result, kind, err
}

// TestGoldenOrders lets the computer players play every year of the golden games again. Their orders must be those of
// the original, but for what cleanOrder leaves out.
func TestGoldenOrders(t *testing.T) {
	if os.Getenv("STARS_DECOMP") == "" || os.Getenv("STARS_GOLDEN_GAMES") == "" {
		t.Skip("STARS_DECOMP and STARS_GOLDEN_GAMES are not both set")
	}
	games := []string{"ai_all", "ar", "away", "crowded", "tiny45", "trait_ar", "trait_ca", "trait_he", "trait_is", "trait_it", "trait_jt", "trait_pp", "trait_sd", "trait_ss", "trait_wm"}
	if only := os.Getenv("STARS_GOLDEN_ONLY"); only != "" {
		games = strings.Split(only, ",")
	}
	opened := map[string]*goldenGame{}
	for _, name := range games {
		opened[name] = openGoldenGame(t, name)
	}
	for _, kind := range []uint8{0, 1, 2, 3, 4, 5, 7} {
		t.Run(fmt.Sprintf("kind%d", kind), func(t *testing.T) {
			for _, name := range games {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					g := opened[name]
					g.once.Do(g.playAll)
					var players []int
					for at := range g.after {
						if at[0] == 1 {
							players = append(players, at[1])
						}
					}
					slices.Sort(players)
					for _, player := range players {
						g.comparePlayer(t, kind, player)
					}
				})
			}
		})
	}
}

// stackYears are the years of tiny45 in which the orders of a player follow from what the original's stack held, by
// player: see "Computer players: where the C differs" in GOLDEN_GAMES.md. The generator differs only in some of them.
var stackYears = map[int][]int{
	0: {75, 80},
	1: {71, 86, 110, 113, 115, 116, 118, 137, 138, 141, 143, 145, 147, 151, 152, 153, 154, 155, 156, 157, 158, 159, 160, 161, 162, 163,
		164, 165, 166, 167, 168, 170, 171, 172, 173, 174, 175, 176, 177, 178, 179, 180, 181, 183, 184, 185, 186, 187, 188, 189, 190,
		191, 192, 193, 194, 195, 196, 197, 198, 199},
}

func (g *goldenGame) comparePlayer(t *testing.T, kind uint8, player int) {
	years, orders, histories, randoms := 0, 0, 0, 0
	for year := range len(g.before) {
		if _, played := g.after[[2]int{year, player}]; !played {
			continue
		}
		result := g.played[[2]int{year, player}]
		if result.kind != kind {
			return
		}
		if result.err != nil {
			t.Errorf("player %d year %d: %v", player, year, result.err)
			continue
		}
		years++
		stack := filepath.Base(g.folder) == "tiny45" && slices.Contains(stackYears[player], year)
		if stack && result.orders == "" {
			t.Errorf("player %d year %d: the orders are equal now; take the year out of stackYears", player, year)
		}
		count := func(matched *int, what, difference string) {
			if difference == "" {
				*matched++
			} else if !stack || what == "history" {
				t.Errorf("player %d year %d: %s: %.700s", player, year, what, difference)
			}
		}
		count(&orders, "orders", result.orders)
		count(&histories, "history", result.history)
		count(&randoms, "random", result.random)
	}
	t.Logf("| %s | %d | %d | %d | %d | %d | %d |", filepath.Base(g.folder), player, kind, years, orders, histories, randoms)
}
