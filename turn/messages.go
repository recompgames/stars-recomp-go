package turn

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// messageSink takes a message for a player: its id, its subject and its values. Values behind the ones that
// the message has may be there, and those that are missing are 0.
type messageSink func(player, id, subject uint16, values ...uint16)

// Message is a message of the year for a player.
type Message struct {
	Player uint16
	files.Message
}

// Subjects of messages that are not a planet id. A fleet is its id with aboutTheFleet.
const (
	aboutTheMapObject = 0xfffa
	aboutThePlayers   = 0xfffb
	aboutTheVictory   = 0xfffc
	aboutTheDesigns   = 0xfffd
	aboutNothing      = 0xffff
)

const (
	msgInvaded       = 7 // these four reach computer players too
	msgColonistsDied = 35
	msgColonistsLeft = 64
	msgBombedEmpty   = msgBombsKilledAll
	deletedMessage   = 511

	messageRoom    = 65480 // bytes of the original's buffer
	longestMessage = 20
)

// newMessage makes a message, or none for a player who does not hear of it.
func (y *year) newMessage(player, id, subject uint16, values []uint16) (m Message, ok bool) {
	if player == engine.None || y.messageBytes+longestMessage > messageRoom {
		return m, false
	}
	const person = engine.PlayerAIKindMask >> engine.PlayerAIKindShift // this kind stands in for a person
	if p := &y.Players[player]; p.IsComputer() && p.AIKind() != person {
		switch id {
		case msgInvaded, msgColonistsDied, msgColonistsLeft, msgBombedEmpty:
		default:
			return m, false
		}
	}
	m = Message{Player: player, Message: files.Message{ID: id, Subject: subject, Values: make([]uint16, y.tables.MessageValues[id])}}
	copy(m.Values, values)
	y.messageBytes += 5
	for _, v := range m.Values {
		y.messageBytes++
		if v > 0xff {
			y.messageBytes++
		}
	}
	return m, true
}

// send gives a player a message; it is the messageSink of the year.
func (y *year) send(player, id, subject uint16, values ...uint16) {
	if m, ok := y.newMessage(player, id, subject, values); ok {
		y.messages = append(y.messages, m)
	}
}

// sendFirst puts the message in front of all others.
func (y *year) sendFirst(player, id, subject uint16, values ...uint16) {
	if m, ok := y.newMessage(player, id, subject, values); ok {
		y.messages = append([]Message{m}, y.messages...)
	}
}

// takeBack deletes what a player was told about a subject and tells how many messages that were.
func (y *year) takeBack(player, id, subject uint16) (count int16) {
	for n := range y.messages {
		if m := &y.messages[n]; m.Player == player && m.ID == id && m.Subject == subject {
			m.ID = deletedMessage
			count++
		}
	}
	return count
}

// tellOwner sends the owner of a planet a message that is about this planet only.
func (y *year) tellOwner(p *engine.Planet, id uint16, value uint16) {
	y.send(p.Owner, id, p.ID, p.ID, value)
}
