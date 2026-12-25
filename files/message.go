package files

import (
	"errors"
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	messageIDMask  = 511
	messageDeleted = 511
	longestMessage = 20 // room that the writer keeps free in a block
)

// Message is a message of the game to a player.
type Message struct {
	ID      uint16
	Subject uint16 // what the Goto button shows
	Values  []uint16
}

// NewPlanet is a planet that the player sees for the first time.
type NewPlanet struct {
	Planet engine.Planet // as it was then
	Race   engine.Player // the player, as it was then
	Behind int           // how many of the messages of the file stand before the one about it
}

// Comment is what a player wrote. Next has no meaning in a file.
type Comment struct {
	engine.Comment
	Next uint32
}

// NewComment packs a text, unless that makes it longer. to is 0 for everybody, else the player + 1.
func NewComment(from, to, about uint16, text string) Comment {
	b := PackText(text)
	if len(b) > len(text) {
		return Comment{Comment: engine.Comment{From: from, To: to, About: about, Length: int16(^len(text)), Text: append([]byte(text), 0)}}
	}
	return Comment{Comment: engine.Comment{From: from, To: to, About: about, Length: int16(len(b)), Text: b}}
}

// String is the text of the comment.
func (c Comment) String() string {
	if c.Length >= 0 {
		s, err := UnpackText(c.Text)
		if err != nil {
			return ""
		}
		return s
	}
	for n, b := range c.Text {
		if b == 0 {
			return string(c.Text[:n])
		}
	}
	return string(c.Text)
}

func readComment(b []byte) (Comment, error) {
	c, m := cursor{b: b}, Comment{}
	m.Next = c.u32()
	m.From, m.To, m.About, m.Length = c.u16(), c.u16(), c.u16(), int16(c.u16())
	if c.bad || len(c.b) != max(int(m.Length), -int(m.Length)) {
		return m, errors.New("files: a comment of a wrong length")
	}
	if m.From >= engine.MaxPlayers || m.To > engine.MaxPlayers {
		return m, fmt.Errorf("files: a comment from %d to %d", m.From, m.To)
	}
	m.Text = c.b
	return m, nil
}

func writeComment(w *Writer, m Comment) {
	rec := le.AppendUint32(nil, m.Next)
	for _, v := range [...]uint16{m.From, m.To, m.About, uint16(m.Length)} {
		rec = le.AppendUint16(rec, v)
	}
	w.Block(blkComment, append(rec, m.Text...))
}

func (l *loader) messages() error {
	if l.player == Nobody {
		return nil
	}
	for ; l.b.Type == blkMessage; l.nextOrStop() {
		c := cursor{b: l.b.Data}
		for len(c.b) > 0 {
			head := c.u16()
			m := Message{ID: head & messageIDMask, Subject: c.u16()}
			if int(m.ID) >= len(l.t.MessageValues) {
				return fmt.Errorf("files: message %d", m.ID)
			}
			for n := 0; n < l.t.MessageValues[m.ID]; n++ {
				if head>>(9+n)&1 != 0 {
					m.Values = append(m.Values, c.u16())
				} else {
					m.Values = append(m.Values, uint16(c.u8()))
				}
			}
			if c.bad {
				return errors.New("files: a message is cut off")
			}
			l.x.Messages = append(l.x.Messages, m)
		}
	}
	for ; l.b.Type == blkComment; l.nextOrStop() {
		m, err := readComment(l.b.Data)
		if err != nil {
			return err
		}
		l.x.Comments = append(l.x.Comments, m)
	}
	return l.stopped
}

func writeMessages(w *Writer, messages []Message, comments []Comment) {
	var rec []byte
	for _, m := range messages {
		if len(rec)+longestMessage > maxBlock {
			w.Block(blkMessage, rec)
			rec = nil
		}
		if m.ID == messageDeleted {
			continue
		}
		at, head := len(rec), m.ID
		rec = le.AppendUint16(append(rec, 0, 0), m.Subject)
		for n, v := range m.Values {
			if v > 0xff {
				head |= 1 << (9 + n)
				rec = le.AppendUint16(rec, v)
			} else {
				rec = append(rec, byte(v))
			}
		}
		le.PutUint16(rec[at:], head)
	}
	if len(rec) != 0 {
		w.Block(blkMessage, rec)
	}
	for _, m := range comments {
		writeComment(w, m)
	}
}
