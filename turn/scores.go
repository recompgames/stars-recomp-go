package turn

import (
	"github.com/recompgames/stars-recomp-go/engine"
)

// techPoints is what a level is worth in the score: 1 point for each level up to 3, 2 for 4 to 6, 3 for 7 to 9
// and 4 from 10 on.
func techPoints(level int32) int32 {
	switch {
	case level < 4:
		return level
	case level < 7:
		return 2*level - 3
	case level < 10:
		return 3*level - 9
	}
	return 4*level - 18
}

// playerScore gives the points and the numbers behind them; the other fields of the record are 0.
func (y *year) playerScore(player uint16) engine.ScoreRecord {
	const mostForColonists, forStarbase = 6, 3
	var s engine.ScoreRecord
	points, resources := int32(0), int32(0)
	for n := range y.Planets {
		p := &y.Planets[n]
		if p.Owner != player {
			continue
		}
		s.Planets++
		points += min(int32(p.SurfaceCargo[engine.CargoColonists]+999)/1000, mostForColonists)
		if p.HasStarbase() && y.Hull(y.StarbaseDesigns[player][p.StarbaseSlot()].Hull).Hold != 0 {
			s.Starbases++
		}
		resources += int32(y.PlanetResources(p, player))
	}
	points += resources/30 + forStarbase*int32(s.Starbases)

	if p := &y.Players[player]; !p.IsOut() {
		for _, level := range p.TechLevels {
			s.Tech += uint16(level)
			points += techPoints(int32(level))
		}
	}

	const capitalRating = 2000
	var class [engine.ShipDesignsPerPlayer]int // unarmed, escort, capital, not counted
	for slot := range class {
		d := &y.ShipDesigns[player][slot]
		if d.IsFree() {
			class[slot] = 3
		} else if rating := int32(y.BattleRating(d)); rating >= capitalRating {
			class[slot] = 2
		} else if rating > 0 {
			class[slot] = 1
		}
	}
	var ships [4]int32
	for _, f := range y.Fleets {
		if f.Owner != player || f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		for slot, c := range class {
			ships[c] += int32(max(f.Ships(slot), 0))
		}
	}
	planets := int32(s.Planets)
	points += min(ships[0], planets)/2 + min(ships[1], planets)*2
	if ships[2] > 0 {
		points += planets * ships[2] * 8 / (planets + ships[2])
	}
	for n := range s.Ships {
		s.Ships[n] = engine.PackScoreCount(uint32(ships[n]))
	}
	s.Score, s.Resources = uint32(points), uint32(resources)
	return s
}

// conditionValue is the value of a condition of victory as the players see it. No more conditions are needed
// than are switched on; the technology level and its fields are one.
func conditionValue(h *engine.GameHeader, condition int) int16 {
	steps := int16(h.VictoryConditions[condition] & engine.ConditionValueMask)
	switch condition {
	case engine.ConditionPlanets:
		return (steps + 4) * 5
	case engine.ConditionTechLevel:
		return steps + 8
	case engine.ConditionTechFields:
		return steps + 2
	case engine.ConditionScore:
		return (steps + 1) * 1000
	case engine.ConditionSecondPlace:
		return (steps + 2) * 10
	case engine.ConditionCapacity, engine.ConditionCapitals:
		return (steps + 1) * 10
	case engine.ConditionHighest, engine.ConditionYears:
		return (steps + 3) * 10
	case engine.ConditionsNeeded:
		on := int16(0)
		for other := range engine.ConditionsNeeded {
			if other != engine.ConditionTechFields && h.VictoryConditions[other]&engine.ConditionCounts != 0 {
				on++
			}
		}
		return min(steps, on)
	}
	return steps
}

// standing compares the players.
type standing struct {
	*year
	score        [engine.MaxPlayers]int32
	met          [engine.MaxPlayers]uint8 // the conditions that count and that the player meets
	best, second int32
	leader       uint16
	leaders, out int
}

func (s *standing) value(condition int) int16 { return conditionValue(&s.Header, condition) }

func (s *standing) meets(player uint16, flag uint16, condition int) {
	s.Scores[player].IDFlags |= flag
	if s.Header.VictoryConditions[condition]&engine.ConditionCounts != 0 {
		s.met[player]++
	}
}

// updateScores: the scores and ranks of the players for this year, who is out of the game, and whether
// somebody has won it. A game with one player has no conditions of victory.
func (y *year) updateScores() {
	players := y.Header.PlayerCount
	if len(y.Scores) != int(players) {
		y.Scores = make([]engine.ScoreRecord, players)
	}
	s := &standing{year: y}
	for player := range players {
		record := y.playerScore(player)
		s.score[player] = int32(record.Score)
		record.Rank = y.Scores[player].Rank
		record.IDFlags = (y.Scores[player].IDFlags&^engine.ScorePlayerMask | player | engine.ScoreValid) &^ engine.ScoreMetMask
		y.Scores[player] = record
		s.checkIfOut(player)
		s.checkOwnConditions(player)
	}
	if players == 1 {
		y.Scores[0].Rank = 1
		return
	}
	s.rankPlayers()
	if s.value(engine.ConditionHighest) <= int16(y.Header.Turn) && s.leaders == 1 {
		s.meets(s.leader, engine.ScoreMetHighest, engine.ConditionHighest)
	}
	if s.out+1 >= int(players) {
		s.announceLastOne()
		return
	}
	if percent := int32(s.value(engine.ConditionSecondPlace) + 100); percent*s.second/100 <= s.best {
		s.meets(s.leader, engine.ScoreMetSecondPlace, engine.ConditionSecondPlace)
	}
	if uint16(s.value(engine.ConditionYears)) <= y.Header.Turn {
		if winners := s.findWinners(); winners != 0 {
			s.announceWinners(winners)
		}
	}
}

// checkIfOut: a player without planets and ships is out of the game, and the others hear about it.
func (s *standing) checkIfOut(player uint16) {
	const eliminated, asPlural = 187, 0x30
	record, p := &s.Scores[player], &s.Players[player]
	if record.Planets != 0 || record.Ships != [3]uint16{} || p.IsOut() {
		return
	}
	p.TurnFlags |= engine.PlayerTurnOut
	for other := range s.Header.PlayerCount {
		if other != player {
			s.sendFirst(other, eliminated, aboutTheVictory, player|asPlural)
		}
	}
}

// checkOwnConditions looks at the conditions that do not depend on the other players.
func (s *standing) checkOwnConditions(player uint16) {
	record := &s.Scores[player]
	if engine.MulDiv(int16(s.Header.PlanetCount), s.value(engine.ConditionPlanets), 100) <= int16(record.Planets) {
		s.meets(player, engine.ScoreMetPlanets, engine.ConditionPlanets)
	}
	if int32(s.value(engine.ConditionCapitals)) <= int32(engine.UnpackScoreCount(record.Ships[2])) {
		s.meets(player, engine.ScoreMetCapitals, engine.ConditionCapitals)
	}
	if int32(s.value(engine.ConditionScore)) <= s.score[player] {
		s.meets(player, engine.ScoreMetScore, engine.ConditionScore)
	}
	fields := int16(0)
	for _, level := range s.Players[player].TechLevels {
		if int16(level) >= s.value(engine.ConditionTechLevel) {
			fields++
		}
	}
	if s.value(engine.ConditionTechFields) <= fields {
		s.meets(player, engine.ScoreMetTech, engine.ConditionTechLevel)
	}
	if int32(s.value(engine.ConditionCapacity)) <= int32(record.Resources)/1000 {
		s.meets(player, engine.ScoreMetCapacity, engine.ConditionCapacity)
	}
}

// rankPlayers finds the best and the second score. If several share the first rank the last one leads.
func (s *standing) rankPlayers() {
	scores := s.score[:s.Header.PlayerCount]
	for n, score := range scores {
		p := &s.Players[n]
		if p.IsOut() {
			s.out++
		}
		p.Rank = 1
		for _, other := range scores {
			if other > score {
				p.Rank++
			}
		}
		s.Scores[n].Rank = p.Rank
		switch p.Rank {
		case 1:
			s.leader, s.best = uint16(n), score
			s.leaders++
		case 2:
			s.second = score
		}
	}
	if s.leaders > 1 {
		s.second = s.best
	}
}

const msgYouAreDead = 184

// announceLastOne: everybody else is out, so the leader has won.
func (s *standing) announceLastOne() {
	const youAloneAreLeft = 188
	s.gameOver = true
	if !s.Players[s.leader].IsOut() {
		s.sendFirst(s.leader, youAloneAreLeft, aboutTheVictory)
	}
	for player := range s.Header.PlayerCount {
		if player != s.leader {
			s.sendFirst(player, msgYouAreDead, aboutTheVictory)
		}
	}
}

// findWinners gives the players who meet enough conditions.
func (s *standing) findWinners() (winners playerSet) {
	needed := s.value(engine.ConditionsNeeded)
	if needed < 1 {
		return 0
	}
	for player := range s.Header.PlayerCount {
		if int16(s.met[player]) >= needed {
			s.Scores[player].IDFlags |= engine.ScoreWinner
			winners |= playerBit(player)
		}
	}
	return winners
}

func (s *standing) announceWinners(winners playerSet) {
	const othersWon, youWon, youAndOthersWon = 181, 182, 183
	s.gameOver = true
	for player := range s.Header.PlayerCount {
		bit := playerBit(player)
		message, named := uint16(othersWon), winners
		switch {
		case s.Players[player].IsOut():
			message = msgYouAreDead
		case winners == bit:
			message = youWon
		case winners&bit != 0:
			message, named = youAndOthersWon, winners&^bit
		}
		s.sendFirst(player, message, aboutTheVictory, named)
	}
}
