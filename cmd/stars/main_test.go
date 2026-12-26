package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDataFolder(t *testing.T) {
	for _, test := range []struct {
		args []string
		dir  string
		rest []string
		bad  bool
	}{
		{args: []string{"-g5", "a.hst"}, rest: []string{"-g5", "a.hst"}},
		{args: []string{"-w", "-data", "x y", "a.m1"}, dir: "x y", rest: []string{"-w", "a.m1"}},
		{args: []string{"--data=z"}, dir: "z"},
		{args: []string{"-data"}, bad: true},
		{args: []string{"-data="}, bad: true},
	} {
		dir, rest, err := dataFolder(test.args)
		if dir != test.dir || !slices.Equal(rest, test.rest) || (err != nil) != test.bad {
			t.Errorf("%q: %q %q %v", test.args, dir, rest, err)
		}
	}
}

func TestBackToStart(t *testing.T) {
	root := t.TempDir()
	resources, start := filepath.Join(root, "Stars.app", "Contents", "Resources"), filepath.Join(root, "start")
	program := filepath.Join(root, "Stars.app", "Contents", "MacOS", "stars")
	for _, dir := range []string{resources, start, filepath.Dir(program)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(start, "x.hst"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, from, program, pwd string
		found                    bool // the relative x.hst
	}{
		{"app from a shell", resources, program, start, true},
		{"no PWD", resources, program, "", false},
		{"relative PWD", resources, program, "../../../start", false},
		{"PWD is gone", resources, program, filepath.Join(root, "gone"), false},
		{"no app", root, filepath.Join(root, "bin", "stars"), start, false},
		{"app that is elsewhere", root, program, start, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Chdir(test.from)
			backToStart(test.program, test.pwd)
			if _, err := os.Stat("x.hst"); (err == nil) != test.found {
				t.Errorf("x.hst: %v", err)
			}
		})
	}
}
