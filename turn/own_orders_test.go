package turn_test

import (
	"github.com/recompgames/stars-recomp-go/ai"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/turn"
)

func init() {
	turn.NewComputerPlayers = func() turn.ComputerPlayers {
		session := new(ai.Session)
		return func(host *engine.Game, tables *files.Tables, turns, histories [][]byte) (orders, newHistories [][]byte, err error) {
			players := make([]ai.Files, len(turns))
			for n := range players {
				players[n] = ai.Files{Turn: turns[n], History: histories[n]}
			}
			err = session.RunComputerPlayers(host, tables, players, 0)
			for _, p := range players {
				orders, newHistories = append(orders, p.Orders), append(newHistories, p.History)
			}
			return orders, newHistories, err
		}
	}
}
