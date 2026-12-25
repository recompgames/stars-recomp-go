package turn

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// PlaceCrowding tells how bad the place of a wormhole is: 0 good to 15 impossible.
func PlaceCrowding(g *engine.Game, m *engine.MapObject) uint16 {
	return (&year{Game: g}).placeCrowding(m)
}

// FirstFiles greets the players of a new game and writes the files of its first year: that of the universe,
// that of the host, and one for each player. It leaves marks in g; to play on, read the host file.
func FirstFiles(g *engine.Game, t *files.Tables, opt Options) *Result {
	const firstGreeting, greetings, homeWorld = 127, 4, 169
	y := newYear(g, t, opt)
	y.unrated = true
	for player := range g.Header.PlayerCount {
		for n := range uint16(greetings) {
			y.send(player, firstGreeting+n, aboutNothing)
		}
		home := g.Players[player].HomePlanetID
		y.send(player, homeWorld, home, home)
	}
	r := &Result{Messages: y.messages}
	r.Universe = files.WriteUniverse(g, &files.FileExtras{Header: y.fileHeader(files.KindUniverse, files.Nobody)}, t)
	r.Host = y.hostFile()
	for player := range g.Header.PlayerCount {
		r.Turns = append(r.Turns, y.turnFile(player))
		y.markWhatPlayerSees(host)
	}
	return r
}
