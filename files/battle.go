package files

import (
	"errors"
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	battleHeadSize  = 14
	battleTokenSize = 29
	battleStepSize  = 6
	battleHitSize   = 8
)

// Battle is the recording of a battle as it stands in the files: a
// BattleRecord, its tokens, and the steps, each with its hits.
type Battle []byte

// BattleSteps is a step with its hits.
type BattleSteps struct {
	engine.BattleStep
	Hits []engine.BattleHit
}

// NewBattle puts a recording together; it sets the counts and the size.
func NewBattle(head engine.BattleRecord, tokens []engine.BattleToken, steps []BattleSteps) Battle {
	size := battleHeadSize + battleTokenSize*len(tokens)
	for _, s := range steps {
		size += battleStepSize + battleHitSize*len(s.Hits)
	}
	head.TokenCount, head.Size = uint8(len(tokens)), uint16(size)
	b := appendStruct(make([]byte, 0, size), head)
	b = appendStruct(b, tokens)
	for _, s := range steps {
		s.HitCount = uint16(len(s.Hits))
		b = appendStruct(appendStruct(b, s.BattleStep), s.Hits)
	}
	return b
}

// Decode takes a recording apart.
func (b Battle) Decode() (head engine.BattleRecord, tokens []engine.BattleToken, steps []BattleSteps, err error) {
	c := cursor{b: b}
	if err = readStruct(c.take(battleHeadSize), &head, "a battle"); err != nil {
		return
	}
	if int(head.Size) != len(b) || battleHeadSize+battleTokenSize*int(head.TokenCount) > len(b) {
		err = fmt.Errorf("files: a battle of %d bytes with %d", head.Size, len(b))
		return
	}
	tokens = make([]engine.BattleToken, head.TokenCount)
	if err = readStruct(c.take(battleTokenSize*len(tokens)), tokens, "the stacks of a battle"); err != nil {
		return
	}
	for len(c.b) > 0 && err == nil {
		var s BattleSteps
		if err = readStruct(c.take(battleStepSize), &s.BattleStep, "a step of a battle"); err != nil {
			return
		}
		if size := battleHitSize * int(s.HitCount); size > len(c.b) {
			err = errors.New("files: a step of a battle is cut off")
		} else {
			s.Hits = make([]engine.BattleHit, s.HitCount)
			err = readStruct(c.take(size), s.Hits, "the hits in a battle")
			steps = append(steps, s)
		}
		if c.bad {
			err = errors.New("files: a battle is cut off")
		}
	}
	return
}

func (b Battle) stepSize(at int) int {
	return battleStepSize + battleHitSize*int(le.Uint16(b[at+2:]))
}

// convertOld brings the steps of a file before version 2.80 to the form of
// today: the number of hits was a byte, with the two bytes behind it in front.
func (b Battle) convertOld() error {
	at := battleHeadSize
	if len(b) >= at {
		at += battleTokenSize * int(b[3])
	}
	for at < len(b) {
		if at+battleStepSize > len(b) {
			return errors.New("files: a battle is cut off")
		}
		s := b[at:]
		s[2], s[3], s[5] = s[3], 0, s[2]
		at += b.stepSize(at)
	}
	return nil
}

func (l *loader) battles() error {
	if l.player == Nobody {
		return nil
	}
	first := len(l.x.Battles)
	for l.b.Type == blkBattle || l.b.Type == blkBattleMore {
		if l.b.Type == blkBattle {
			l.x.Battles = append(l.x.Battles, l.b.Data)
		} else if n := len(l.x.Battles); n > first {
			l.x.Battles[n-1] = append(l.x.Battles[n-1], l.b.Data...)
		} else {
			return errors.New("files: the rest of a battle without its beginning")
		}
		if err := l.next(); err != nil {
			return err
		}
	}
	for _, b := range l.x.Battles[first:] {
		if l.r.Header().minor() < 2560 {
			if err := b.convertOld(); err != nil {
				return err
			}
		}
		if _, _, _, err := b.Decode(); err != nil {
			return err
		}
	}
	return nil
}

// write puts a recording into one block, or if it is too long its head with as
// many stacks as fit, then the other stacks, then the steps.
func (b Battle) write(w *Writer) {
	if len(b) <= maxBlock {
		w.Block(blkBattle, b)
		return
	}
	piece := func(kind uint8, n int) {
		w.Block(kind, b[:n])
		b = b[n:]
	}
	left := int(b[3])
	first := min(left, 34)
	piece(blkBattle, battleHeadSize+first*battleTokenSize)
	for left -= first; left > 0; left -= first {
		first = min(left, 35)
		piece(blkBattleMore, first*battleTokenSize)
	}
	if len(b) <= maxBlock {
		piece(blkBattleMore, len(b))
		return
	}
	for len(b) > 0 {
		size := b.stepSize(0)
		if size > maxBlock { // a step that is longer than a block is cut
			for ; size > maxBlock; size -= maxBlock {
				piece(blkBattleMore, maxBlock)
			}
			piece(blkBattleMore, size)
			continue
		}
		total := size
		for total < len(b) && total+b.stepSize(total) <= maxBlock {
			total += b.stepSize(total)
		}
		piece(blkBattleMore, total)
	}
}
