package host

import (
	"os"
	"path"
	"path/filepath"
)

const partEnd = ".part"

// DirStore is a folder of the disk. No name leads out of it. It is opened for each use only: Windows does not let
// anybody delete or rename a folder that is open.
type DirStore struct{ folder string } // "" = closed

// OpenDir finds the folder of a game.
func OpenDir(folder string) (*DirStore, error) {
	folder, err := filepath.Abs(folder)
	if err != nil {
		return nil, err
	}
	d := &DirStore{folder}
	return d, d.use(func(*os.Root) error { return nil })
}

func (d *DirStore) use(f func(*os.Root) error) error {
	if d.folder == "" {
		return os.ErrClosed
	}
	root, err := os.OpenRoot(d.folder)
	if err != nil {
		return err
	}
	defer root.Close()
	return f(root)
}

// Close ends the use of the folder.
func (d *DirStore) Close() error {
	d.folder = ""
	return nil
}

// Read implements Store.
func (d *DirStore) Read(name string) (data []byte, err error) {
	err = d.use(func(root *os.Root) error {
		data, err = root.ReadFile(name)
		return err
	})
	return data, err
}

// Write implements Store: the data gets its name when it is on the disk.
func (d *DirStore) Write(name string, data []byte) error {
	return d.use(func(root *os.Root) error { return write(root, name, data) })
}

func write(root *os.Root, name string, data []byte) error {
	if err := root.MkdirAll(path.Dir(name), 0o777); err != nil {
		return err
	}
	part := name + partEnd
	f, err := root.Create(part)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = root.Rename(part, name)
	}
	if err != nil {
		root.Remove(part)
	}
	return err
}

// List implements Store.
func (d *DirStore) List() (names []string, err error) {
	err = d.use(func(root *os.Root) error {
		folder, err := root.Open(".")
		if err != nil {
			return err
		}
		defer folder.Close()
		all, err := folder.ReadDir(-1)
		for _, e := range all {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		return err
	})
	return names, err
}

// Rename implements Store.
func (d *DirStore) Rename(from, to string) error {
	return d.use(func(root *os.Root) error { return root.Rename(from, to) })
}

// Remove implements Store.
func (d *DirStore) Remove(name string) error {
	return d.use(func(root *os.Root) error { return root.Remove(name) })
}
