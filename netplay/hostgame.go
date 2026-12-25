package netplay

import (
	"time"

	"github.com/recompgames/stars-recomp-go/host"
)

// hostGame is the game of a folder as Server wants it.
type hostGame struct{ g *host.Game }

// HostGame makes a game of a folder ready for NewServer. The players' files come from the network, so their orders
// are not trusted: StrictOrders is switched on. Nobody else may use g while the server runs.
func HostGame(g *host.Game) Game {
	g.StrictOrders = true
	return hostGame{g}
}

// Year is the number of turns that were made, or -1 while the files cannot be read.
func (h hostGame) Year() int {
	turn, err := h.g.Turn()
	if err != nil {
		return -1
	}
	return turn
}

// Players gives nobody while the files cannot be read; then nobody can log in.
func (h hostGame) Players() []Player {
	all, err := h.g.Status()
	if err != nil {
		return nil
	}
	players := make([]Player, len(all))
	for n, p := range all {
		players[n] = Player{p.Name, State(p.State), p.Computer, p.Password}
	}
	return players
}

func (h hostGame) TurnFile(player int) ([]byte, error)        { return h.g.TurnFile(player) }
func (h hostGame) UniverseFile() ([]byte, error)              { return h.g.UniverseFile() }
func (h hostGame) SubmitOrders(player int, file []byte) error { return h.g.SubmitOrders(player, file) }
func (h hostGame) Generate(now time.Time) error               { return h.g.Generate(now) }
