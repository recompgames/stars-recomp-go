package host

import (
	"errors"
	"io/fs"
	"path"
	"strings"
)

// The new files of a turn are written beside the old ones with newEnd behind their names. When all are there the
// list of what is still to do is written, with commitEnd behind the name of the game; from then on the new year
// counts: Open finishes it when the program has ended in the middle.
const newEnd, commitEnd = ".new", ".commit"

// The first letter of a line of the list.
const lineRename, lineRemove = '+', '-'

type step struct {
	name string
	data []byte // nil: remove the file
}

// commit changes several files of a game at once.
type commit struct {
	h      *Game
	folder string // of the backup, with a slash
	backup []step
	steps  []step
}

func (c *commit) write(ext string, data []byte) {
	c.steps = append(c.steps, step{c.h.name(ext), data})
}

func (c *commit) remove(ext string) { c.steps = append(c.steps, step{c.h.name(ext), nil}) }

// backUp puts a copy into the backup folder; without data the file of an earlier turn there goes.
func (c *commit) backUp(ext string, data []byte) {
	c.backup = append(c.backup, step{c.folder + c.h.name(ext), data})
}

func (c *commit) run() error {
	store := c.h.store
	for _, s := range c.backup {
		var err error
		if s.data != nil {
			err = store.Write(s.name, s.data)
		} else {
			err = removeIfThere(store, s.name)
		}
		if err != nil {
			return err
		}
	}
	var list strings.Builder
	for _, s := range c.steps {
		kind := byte(lineRemove)
		if s.data != nil {
			kind = lineRename
			if err := store.Write(s.name+newEnd, s.data); err != nil {
				return errors.Join(err, removeNew(store, c.h.base))
			}
		}
		list.WriteByte(kind)
		list.WriteString(s.name + "\n")
	}
	marker := c.h.base + commitEnd
	if err := store.Write(marker, []byte(list.String())); err != nil {
		return errors.Join(err, removeNew(store, c.h.base))
	}
	return finish(store, marker)
}

func removeIfThere(store Store, name string) error {
	if err := store.Remove(name); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// removeNew takes away the new files of a game that never got their list.
func removeNew(store Store, base string) error {
	names, err := store.List()
	for _, name := range names {
		if old, isNew := strings.CutSuffix(name, newEnd); isNew && strings.TrimSuffix(old, path.Ext(old)) == base {
			err = errors.Join(err, removeIfThere(store, name))
		}
	}
	return err
}

// finish does what the list says. It may have been done in part before.
func finish(store Store, marker string) error {
	list, err := store.Read(marker)
	if err != nil {
		return err
	}
	for line := range strings.Lines(string(list)) {
		name := strings.TrimSuffix(line[1:], "\n")
		if line[0] == lineRemove {
			err = removeIfThere(store, name)
		} else if err = store.Rename(name+newEnd, name); errors.Is(err, fs.ErrNotExist) {
			err = nil // it has its name already
		}
		if err != nil {
			return err
		}
	}
	return store.Remove(marker)
}

// listFinished lists the files of the folder, after it has finished the turns whose list is there.
func listFinished(store Store) ([]string, error) {
	names, err := store.List()
	if err != nil {
		return nil, err
	}
	finished := false
	for _, name := range names {
		if strings.HasSuffix(name, commitEnd) {
			if err := finish(store, name); err != nil {
				return nil, err
			}
			finished = true
		}
	}
	if finished {
		return store.List()
	}
	return names, nil
}
