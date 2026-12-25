package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// checkClean runs check_clean.sh in a new repository that tracks a file.
func checkClean(t *testing.T, name string, content []byte) (code int, out string) {
	t.Helper()
	for _, program := range []string{"sh", "git"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skip("no ", program)
		}
	}
	script, err := filepath.Abs("check_clean.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
		if b, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
	}
	cmd := exec.Command("sh", script)
	cmd.Dir = dir
	b, _ := cmd.CombinedOutput()
	return cmd.ProcessState.ExitCode(), string(b)
}

func TestCheckClean(t *testing.T) {
	if code, out := checkClean(t, "x.go", nil); code != 0 || out != "" {
		t.Errorf("a clean repository: exit code %d, %s", code, out)
	}
	for _, name := range []string{"x.m1", "x.M12", "x.x1", "x.h1", "x.r1", "x.exe", "x.HST", "x.xy", "x.bmp", "x.hlp"} {
		if code, out := checkClean(t, name, nil); code != 1 || !strings.Contains(out, name) {
			t.Errorf("%s: exit code %d, %s", name, code, out)
		}
	}
}

func TestCheckCleanPath(t *testing.T) {
	for _, folder := range []string{"Users", "Volumes"} {
		path := "see /" + folder + "/somebody/notes"
		for _, content := range []string{path, "\x00\x01" + path + "\x00"} {
			if code, out := checkClean(t, "notes.txt", []byte(content)); code != 1 || !strings.Contains(out, "notes.txt") {
				t.Errorf("%q: exit code %d, %s", content, code, out)
			}
		}
	}
}

func TestCheckCleanProgram(t *testing.T) {
	hash := []byte("5770dade2db0e11918631d5c128c0bf7ab48e371f7b2267a4ff02531bb8e198e")
	if code, out := checkClean(t, "hash.go", hash); code != 0 {
		t.Errorf("only the hash: exit code %d, %s", code, out)
	}
	if code, out := checkClean(t, "data.bin", append(hash, bytes.Repeat([]byte{0, 200}, 600_000)...)); code != 1 || !strings.Contains(out, "data.bin") {
		t.Errorf("a big binary file: exit code %d, %s", code, out)
	}
}
