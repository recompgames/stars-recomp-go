package host

import (
	"os"
	"path"
)

const partEnd = ".part"

// DirStore is a folder of the disk. No name leads out of it.
type DirStore struct{ root *os.Root }

// OpenDir opens the folder of a game.
func OpenDir(folder string) (*DirStore, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	return &DirStore{root}, nil
}

// Close lets go of the folder.
func (d *DirStore) Close() error { return d.root.Close() }

// Read implements Store.
func (d *DirStore) Read(name string) ([]byte, error) { return d.root.ReadFile(name) }

// Write implements Store: the data gets its name when it is on the disk.
func (d *DirStore) Write(name string, data []byte) error {
	if err := d.root.MkdirAll(path.Dir(name), 0o777); err != nil {
		return err
	}
	part := name + partEnd
	f, err := d.root.Create(part)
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
		err = d.root.Rename(part, name)
	}
	if err != nil {
		d.root.Remove(part)
	}
	return err
}

// List implements Store.
func (d *DirStore) List() ([]string, error) {
	folder, err := d.root.Open(".")
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	all, err := folder.ReadDir(-1)
	var names []string
	for _, e := range all {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, err
}

// Rename implements Store.
func (d *DirStore) Rename(from, to string) error { return d.root.Rename(from, to) }

// Remove implements Store.
func (d *DirStore) Remove(name string) error { return d.root.Remove(name) }
