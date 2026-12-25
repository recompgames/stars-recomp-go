//go:build !android

package netplay

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// NewPear makes the transport from a folder that tools/fetch_bare.go filled.
func NewPear(dir string) *Pear {
	return &Pear{launch: func() (*pearProgram, error) { return launchBare(dir) }}
}

// PearDir is the folder "bare" next to the program that runs.
func PearDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "bare"
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Join(filepath.Dir(exe), "bare")
}

// launchBare starts the bare program of a folder.
func launchBare(dir string) (*pearProgram, error) {
	program := filepath.Join(dir, "bare")
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	bundle := filepath.Join(dir, "stars-net.bundle")
	for _, f := range []string{program, bundle} {
		if _, err := os.Stat(f); err != nil {
			return nil, ErrNotInstalled
		}
	}
	cmd := exec.Command(program, bundle)
	hideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &pearProgram{in: in, out: out, kill: func() { cmd.Process.Kill() }, wait: cmd.Wait}, nil
}
