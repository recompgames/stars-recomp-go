package main

import (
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
