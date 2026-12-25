package newgame

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// TutorialSeed starts the generator for the game of the tutorial.
const TutorialSeed = 1234567890

// TutorialGame gives what the game of the tutorial is made from; it is always the same: a person against one
// computer player.
func TutorialGame(data *gamedata.Data) (Settings, []engine.Player) {
	const title, moderate = 483, 1
	s := Settings{StartingDistance: moderate, Options: engine.GameTutorial | engine.GameFastStart | engine.GamePublicScores | engine.GameNoRandomEvents}
	s.Name, _ = data.Text(title)
	s.VictoryConditions[engine.ConditionHighest] = engine.ConditionCounts
	s.VictoryConditions[engine.ConditionsNeeded] = engine.ConditionCounts | 1
	races := []engine.Player{StandardRace(0, data), ComputerRace(1, 0, data)}
	races[1].Name.Set(data.Races.RandomNames[0])
	return s, races
}
