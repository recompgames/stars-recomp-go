package gamedata

import (
	"os"
	"strings"
	"testing"
)

func readExe(t *testing.T) []byte {
	t.Helper()
	path := os.Getenv("STARS_EXE")
	if path == "" {
		t.Skip("STARS_EXE is not set: it names the player's copy of the program")
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

func load(t *testing.T) *Data {
	t.Helper()
	d, err := Load(readExe(t))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func decompDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("STARS_DECOMP")
	if dir == "" {
		t.Skip("STARS_DECOMP is not set: it names the checkout of stars-decomp")
	}
	return dir
}

func TestOpenRejectsOtherFile(t *testing.T) {
	reject := func(data []byte) {
		t.Helper()
		if _, err := Open(data); err == nil || !strings.Contains(err.Error(), "not the supported version") {
			t.Errorf("Open: %v", err)
		}
	}
	reject(nil)
	reject(make([]byte, 100))
	exe := readExe(t)
	exe[len(exe)/2] ^= 1
	reject(exe)
}
